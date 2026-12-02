package ratelimit

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/Planck-code/SupportFlow-AI/internal/config"
	"github.com/redis/go-redis/v9"
)

//go:embed window.lua
var windowScript string

type Limiter struct {
	client *redis.Client
	db     *sql.DB
	config config.Redis
}

func New(c config.Redis, db *sql.DB) *Limiter {
	const timeout = time.Second
	client := redis.NewClient(&redis.Options{
		Addr:                  net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Password:              c.Password,
		MaxRetries:            -1,
		DialerRetries:         1,
		DialTimeout:           timeout,
		ReadTimeout:           timeout,
		WriteTimeout:          timeout,
		PoolTimeout:           timeout,
		ContextTimeoutEnabled: true,
	})
	return &Limiter{client: client, config: c, db: db}
}
func (l *Limiter) Close() error { return l.client.Close() }
func (l *Limiter) Check(ctx context.Context, dimension, identity string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	limit := l.config.IPLimit
	switch dimension {
	case "account":
		limit = l.config.AccountLimit
		// Use the users.email collation for every address, including unknown ones.
		// This scalar expression reads no user rows or credentials.
		var weight []byte
		if l.db == nil {
			return 0, fmt.Errorf("account limiter unavailable")
		}
		err := l.db.QueryRowContext(ctx,
			"SELECT WEIGHT_STRING(CONVERT(? USING utf8mb4) COLLATE utf8mb4_0900_ai_ci)", identity,
		).Scan(&weight)
		if err != nil || len(weight) == 0 {
			return 0, fmt.Errorf("account limiter unavailable")
		}
		identity = string(weight)
	case "ip":
	default:
		return 0, fmt.Errorf("unknown limiter dimension")
	}
	key := counterKey(l.config.Namespace, dimension, identity)
	ms, err := l.client.Eval(ctx, windowScript, []string{key}, limit, l.config.Window.Milliseconds()).Int64()
	if err != nil || ms < 0 || ms > (24*time.Hour).Milliseconds() {
		return 0, fmt.Errorf("login limiter unavailable")
	}
	return time.Duration(ms) * time.Millisecond, nil
}
