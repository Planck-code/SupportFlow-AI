package repository

import (
	"context"
	"database/sql"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Planck-code/SupportFlow-AI/internal/config"
	"github.com/Planck-code/SupportFlow-AI/internal/dto"
	"github.com/Planck-code/SupportFlow-AI/internal/model"
)

type Tickets struct {
	db      *gorm.DB
	timeout time.Duration
}

func NewTickets(db *gorm.DB) *Tickets { return NewTicketsWithTimeout(db, config.DefaultQueryTimeout) }
func NewTicketsWithTimeout(db *gorm.DB, timeout time.Duration) *Tickets {
	return &Tickets{db: db, timeout: timeout}
}

func (r *Tickets) Transaction(ctx context.Context, work func(context.Context, *Tickets) error) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return work(ctx, &Tickets{db: tx, timeout: r.timeout})
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (r *Tickets) Lock(ctx context.Context, id uint64) (model.Ticket, error) {
	var ticket model.Ticket
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&ticket, id).Error
	return ticket, err
}

// A consistent read pins the claimant's queue view before a locking read can
// wait. The snapshot is used only to distinguish a lost race from a hidden ID.
func (r *Tickets) ClaimantSnapshot(ctx context.Context, id uint64) (string, error) {
	var u model.User
	err := r.db.WithContext(ctx).Select("role").Take(&u, id).Error
	return u.Role, err
}

func (r *Tickets) WasInQueue(ctx context.Context, id uint64) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.Ticket{}).Where("id = ? AND status = 'open' AND assignee_id IS NULL", id).Count(&n).Error
	return n != 0, err
}

func (r *Tickets) LockUserRole(ctx context.Context, id uint64) (string, error) {
	var u model.User
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Select("role").Take(&u, id).Error
	return u.Role, err
}

func (r *Tickets) SetAssignment(ctx context.Context, id, agent uint64) error {
	return r.db.WithContext(ctx).Model(&model.Ticket{}).Where("id = ?", id).Updates(map[string]any{"assignee_id": agent, "status": "in_progress"}).Error
}

func (r *Tickets) SetStatus(ctx context.Context, id uint64, status string) error {
	return r.db.WithContext(ctx).Model(&model.Ticket{}).Where("id = ?", id).Update("status", status).Error
}

func (r *Tickets) SetPriority(ctx context.Context, id uint64, priority string) error {
	return r.db.WithContext(ctx).Model(&model.Ticket{}).Where("id = ?", id).Update("priority", priority).Error
}

func (r *Tickets) Insert(ctx context.Context, t *model.Ticket) error {
	return r.db.WithContext(ctx).Create(t).Error
}

func (r *Tickets) InsertEvent(ctx context.Context, e *model.TicketEvent) error {
	return r.db.WithContext(ctx).Create(e).Error
}

// Scope is determined by the service from the authenticated identity.
type TicketScope struct{ RequesterID, AssigneeID uint64 }

func (r *Tickets) visible(ctx context.Context, s TicketScope) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&model.Ticket{})
	if s.RequesterID != 0 {
		q = q.Where("requester_id = ?", s.RequesterID)
	}
	if s.AssigneeID != 0 {
		q = q.Where("assignee_id = ?", s.AssigneeID)
	}
	return q
}

func (r *Tickets) Find(ctx context.Context, s TicketScope, id uint64) (model.Ticket, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	var t model.Ticket
	err := r.visible(ctx, s).Where("id = ?", id).Take(&t).Error
	return t, err
}

func pageRows[T any](q *gorm.DB, columns, order string, p dto.Page) ([]T, int64, error) {
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]T, 0)
	err := q.Select(columns).Order(order).Offset((p.Number - 1) * p.Size).Limit(p.Size).Find(&items).Error
	return items, total, err
}

func (r *Tickets) filtered(ctx context.Context, s TicketScope, f dto.TicketFilter) *gorm.DB {
	q := r.visible(ctx, s)
	if f.Category != "" {
		q = q.Where("category = ?", f.Category)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.AssigneeID != 0 {
		q = q.Where("assignee_id = ?", f.AssigneeID)
	}
	if f.Unassigned {
		q = q.Where("assignee_id IS NULL")
	}
	return q
}

func (r *Tickets) Stats(ctx context.Context, f dto.TicketFilter) (dto.TicketStats, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	var rows []struct {
		Status string
		N      int64
	}
	err := r.filtered(ctx, TicketScope{}, f).Select("status, COUNT(*) AS n").Group("status").Scan(&rows).Error
	var stats dto.TicketStats
	for _, row := range rows {
		switch row.Status {
		case "open":
			stats.Open = row.N
		case "in_progress":
			stats.InProgress = row.N
		case "resolved":
			stats.Resolved = row.N
		case "closed":
			stats.Closed = row.N
		}
	}
	stats.Total = stats.Open + stats.InProgress + stats.Resolved + stats.Closed
	return stats, err
}

func (r *Tickets) List(ctx context.Context, s TicketScope, f dto.TicketFilter, p dto.Page) ([]dto.TicketSummary, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	q := r.filtered(ctx, s, f)
	return pageRows[dto.TicketSummary](q, "id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at", "created_at DESC, id DESC", p)
}

func (r *Tickets) Queue(ctx context.Context, category string, p dto.Page) ([]dto.QueueItem, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	q := r.db.WithContext(ctx).Model(&model.Ticket{}).Where("status = 'open' AND assignee_id IS NULL")
	if category != "" {
		q = q.Where("category = ?", category)
	}
	return pageRows[dto.QueueItem](q, "id, title, category, priority, created_at", "created_at DESC, id DESC", p)
}

func (r *Tickets) Events(ctx context.Context, s TicketScope, id uint64, p dto.Page) ([]dto.Event, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	parent, err := r.visibleTicketID(ctx, s, id)
	if err != nil {
		return nil, 0, err
	}
	q := r.db.WithContext(ctx).Model(&model.TicketEvent{}).Where("ticket_id IN (?)", parent)
	return pageRows[dto.Event](q, "id, ticket_id, actor_id, event_type, metadata, created_at", "id ASC", p)
}

func (r *Tickets) visibleTicketID(ctx context.Context, s TicketScope, id uint64) (*gorm.DB, error) {
	parent := r.visible(ctx, s).Where("id = ?", id)
	var count int64
	if err := parent.Count(&count).Error; err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return parent.Select("id"), nil
}

func (r *Tickets) InsertMessage(ctx context.Context, msg *model.TicketMessage) error {
	// Return the same UTC timestamp as the DATETIME(6) row read by GET.
	msg.CreatedAt = r.db.NowFunc().UTC().Truncate(time.Microsecond)
	return r.db.WithContext(ctx).Create(msg).Error
}

func (r *Tickets) Messages(ctx context.Context, s TicketScope, id uint64, p dto.Page) ([]dto.Message, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	parent, err := r.visibleTicketID(ctx, s, id)
	if err != nil {
		return nil, 0, err
	}
	q := r.db.WithContext(ctx).Model(&model.TicketMessage{}).Where("ticket_id IN (?)", parent)
	return pageRows[dto.Message](q, "id, ticket_id, author_id, content, created_at", "id ASC", p)
}
