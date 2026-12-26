//go:build integration

package integration

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source"
	"gorm.io/gorm"

	"github.com/Planck-code/SupportFlow-AI/internal/config"
	"github.com/Planck-code/SupportFlow-AI/internal/database"
)

const migrationDir = "../../migrations"

// Derive the expected versions from the checkout, independently of schema_migrations.
func migrationVersions(t *testing.T) []uint {
	t.Helper()
	files, err := os.ReadDir(migrationDir)
	if err != nil {
		t.Fatal(err)
	}
	var versions []uint
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".up.sql") {
			continue
		}
		m, err := source.Parse(file.Name())
		if err != nil || m.Identifier == "" {
			t.Fatalf("invalid migration name: %s", file.Name())
		}
		versions = append(versions, m.Version)
	}
	if len(versions) == 0 {
		t.Fatal("no numbered up migrations found")
	}
	slices.Sort(versions)
	return versions
}

func migratedDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	db, runner := testDatabase(t)
	latest := slices.Max(migrationVersions(t))
	if err := runner.Up(); err != nil {
		t.Fatal("test migrations failed")
	}
	assertVersion(t, runner, latest)
	// Application and CLI operations must leave the migration version unchanged.
	t.Cleanup(func() { assertVersion(t, runner, latest) })
	return db
}

// Each test owns an initially empty dedicated schema. Never run these tests in parallel.
func testDatabase(t *testing.T) (*gorm.DB, *migrate.Migrate) {
	t.Helper()
	name := os.Getenv("TEST_DATABASE_NAME")
	if !regexp.MustCompile(`^[A-Za-z0-9_]+_test$`).MatchString(name) {
		t.Fatal("set TEST_DATABASE_NAME to an EMPTY dedicated database ending in _test; integration validation was not performed")
	}
	cfg, err := config.LoadDatabase()
	if err != nil {
		t.Fatal(err)
	}
	if strings.EqualFold(name, cfg.Name) {
		t.Fatal("test database must differ from application database")
	}
	cfg.Name = name
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatal("cannot initialize GORM test pool")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pool.PingContext(ctx); err != nil {
		t.Fatal("real MySQL connection failed")
	}
	var actual string
	if err := db.WithContext(ctx).Raw("SELECT DATABASE()").Scan(&actual).Error; err != nil || actual != name {
		t.Fatal("unexpected selected database")
	}
	var count int
	if err := db.WithContext(ctx).Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&count).Error; err != nil {
		t.Fatal("cannot inspect test schema")
	}
	if count != 0 {
		t.Fatal("test database must be empty; refusing to change existing tables")
	}
	// Only this verified empty schema may be rolled back. Never force a dirty version.
	runner, err := database.NewMigrator(cfg, migrationDir)
	if err != nil {
		t.Fatal("cannot initialize real MySQL migrations")
	}
	t.Cleanup(func() {
		sourceErr, dbErr := runner.Close()
		if sourceErr != nil || dbErr != nil {
			t.Error("cannot close migrator")
		}
	})
	// Cleanup runs in reverse registration order: stop test clients first, then undo
	// applied migrations (children before parents), then close the migrator and pool.
	t.Cleanup(func() {
		if err := runner.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Error("cannot roll back test migrations; inspect the dedicated schema")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.WithContext(ctx).Exec("DROP TABLE schema_migrations").Error; err != nil {
			t.Error("cannot remove migration metadata")
		}
		var remaining int
		if err := db.WithContext(ctx).Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&remaining).Error; err != nil || remaining != 0 {
			t.Error("test schema is not empty after rollback; inspect down migrations")
		}
	})
	return db, runner
}

func assertVersion(t *testing.T, runner *migrate.Migrate, want uint) {
	t.Helper()
	version, dirty, err := runner.Version()
	if err != nil || dirty || version != want {
		t.Fatalf("migration version=%d dirty=%v err=%v, want clean %d", version, dirty, err, want)
	}
	t.Logf("migration v%d clean", version)
}

func TestDatabaseAndMigrations(t *testing.T) {
	db, runner := testDatabase(t)
	var charset, timezone string
	if err := db.Raw("SELECT @@character_set_connection").Scan(&charset).Error; err != nil {
		t.Fatal("cannot inspect charset")
	}
	if err := db.Raw("SELECT @@session.time_zone").Scan(&timezone).Error; err != nil {
		t.Fatal("cannot inspect timezone")
	}
	if charset != "utf8mb4" || timezone != "+00:00" {
		t.Fatal("unexpected session settings")
	}
	versions := migrationVersions(t)
	if len(versions) < 6 || !slices.Equal(versions[:6], []uint{1, 2, 3, 4, 5, 6}) {
		t.Fatal("missing historical migration")
	}
	for _, version := range versions {
		if err := runner.Steps(1); err != nil {
			t.Fatalf("up to v%d: %v", version, err)
		}
		assertVersion(t, runner, version)
		switch version {
		case 1:
			if db.Migrator().HasTable("users") {
				t.Fatal("baseline unexpectedly created users")
			}
		case 2:
			if !db.Migrator().HasTable("users") {
				t.Fatal("users table missing")
			}
		case 3:
			if !db.Migrator().HasTable("tickets") || !db.Migrator().HasTable("ticket_events") {
				t.Fatal("missing ticket tables")
			}
		case 4:
			if !db.Migrator().HasTable("ticket_messages") || !db.Migrator().HasIndex("ticket_messages", "idx_messages_ticket") {
				t.Fatal("missing messages table or pagination index")
			}
			var foreignKeys int
			if err := db.Raw(`SELECT COUNT(*) FROM information_schema.key_column_usage
				WHERE table_schema = DATABASE() AND table_name = 'ticket_messages'
				  AND referenced_table_schema = DATABASE() AND referenced_column_name = 'id'
				  AND (column_name, referenced_table_name) IN (('ticket_id','tickets'), ('author_id','users'))`).Scan(&foreignKeys).Error; err != nil || foreignKeys != 2 {
				t.Fatal("missing message foreign keys")
			}
		case 5:
			if !db.Migrator().HasTable("ai_runs") || !db.Migrator().HasIndex("ai_runs", "idx_ai_runs_ticket") {
				t.Fatal("missing AI schema")
			}
			if db.Migrator().HasIndex("tickets", "idx_ticket_created") {
				t.Fatal("v6 index already exists at v5")
			}
			seedV5(t, db)
		case 6:
			if !db.Migrator().HasIndex("tickets", "idx_ticket_created") {
				t.Fatal("missing created_at index")
			}
			assertV5Data(t, db)
		}
	}

	latest := versions[len(versions)-1]
	if err := runner.Up(); !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("expected no change at v%d, got %v", latest, err)
	}
	assertVersion(t, runner, latest)
	for i := len(versions) - 1; i > 0; i-- {
		if err := runner.Steps(-1); err != nil {
			t.Fatalf("down from v%d: %v", versions[i], err)
		}
		assertVersion(t, runner, versions[i-1])
		switch versions[i-1] {
		case 5:
			if db.Migrator().HasIndex("tickets", "idx_ticket_created") {
				t.Fatal("index rollback failed")
			}
			assertV5Data(t, db)
		case 4:
			if db.Migrator().HasTable("ai_runs") || !db.Migrator().HasTable("ticket_messages") {
				t.Fatal("AI down did not preserve v4 schema")
			}
		case 3:
			if db.Migrator().HasTable("ticket_messages") || !db.Migrator().HasTable("tickets") {
				t.Fatal("message down did not preserve ticket schema")
			}
		case 2:
			if db.Migrator().HasTable("tickets") || db.Migrator().HasTable("ticket_events") {
				t.Fatal("ticket down left tables")
			}
		case 1:
			if db.Migrator().HasTable("users") {
				t.Fatal("users down left a table behind")
			}
		}
	}
	if err := runner.Up(); err != nil {
		t.Fatal("re-up from baseline failed")
	}
	assertVersion(t, runner, latest)
	if err := runner.Down(); err != nil {
		t.Fatal("full down failed")
	}
	if _, _, err := runner.Version(); !errors.Is(err, migrate.ErrNilVersion) {
		t.Fatal("expected no applied version after down")
	}
	if err := runner.Up(); err != nil {
		t.Fatal("full re-up failed")
	}
	assertVersion(t, runner, latest)
}

func seedV5(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, query := range []string{
		`INSERT INTO users(id,email,password_hash,display_name) VALUES (1,'v5@example.test','unused','Sample')`,
		`INSERT INTO tickets(id,requester_id,title,description) VALUES (2,1,'v5 title','v5 description')`,
		`INSERT INTO ticket_messages(id,ticket_id,author_id,content) VALUES (3,2,1,'v5 message')`,
	} {
		if err := db.Exec(query).Error; err != nil {
			t.Fatal("cannot seed v5 data")
		}
	}
}

func assertV5Data(t *testing.T, db *gorm.DB) {
	t.Helper()
	var count int
	err := db.Raw(`SELECT COUNT(*) FROM tickets t
		JOIN users u ON u.id=t.requester_id
		JOIN ticket_messages m ON m.ticket_id=t.id AND m.author_id=u.id
		WHERE u.id=1 AND u.email='v5@example.test' AND t.id=2 AND t.title='v5 title'
		  AND t.description='v5 description' AND t.status='open' AND m.id=3 AND m.content='v5 message'`).Scan(&count).Error
	if err != nil || count != 1 {
		t.Fatal("v5 data or relationships changed")
	}
}
