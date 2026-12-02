//go:build integration

package ratelimit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/Planck-code/SupportFlow-AI/internal/config"
)

func TestRedisWindow(t *testing.T) {
	cfg, err := config.LoadRedis()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Namespace = "test-" + rand.Text()
	cfg.IPLimit = 3
	cfg.Window = 3 * time.Second
	l := New(cfg, nil)
	defer l.Close()
	ctx := context.Background()
	const address = "192.0.2.8"
	key := fmt.Sprintf("supportflow:login:%s:ip:%x", cfg.Namespace, sha256.Sum256([]byte(address)))
	for range 3 {
		wait, err := l.Check(ctx, "ip", address)
		if err != nil || wait != 0 {
			t.Fatal("budget not admitted")
		}
	}
	ttl, err := l.client.PTTL(ctx, key).Result()
	if err != nil || ttl <= 0 || ttl > cfg.Window {
		t.Fatal("missing expiry")
	}
	time.Sleep(200 * time.Millisecond)
	for range 10 {
		wait, err := l.Check(ctx, "ip", address)
		if err != nil || wait <= 0 || wait >= ttl {
			t.Fatal("window extended or limit not enforced")
		}
	}
	n, err := l.client.Get(ctx, key).Int()
	if err != nil || n != 3 {
		t.Fatal("counter did not saturate")
	}
	// Simulate legacy damage on this owned key. Restore an expiry even on test failure.
	defer l.client.PExpire(ctx, key, cfg.Window)
	if err := l.client.Set(ctx, key, 3, 0).Err(); err != nil {
		t.Fatal("cannot prepare TTL repair fixture")
	}
	wait, err := l.Check(ctx, "ip", address)
	if err != nil || wait <= 0 || wait > cfg.Window {
		t.Fatal("permanent key did not regain expiry")
	}
}
