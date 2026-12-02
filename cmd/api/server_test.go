package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Planck-code/SupportFlow-AI/internal/config"
	"github.com/Planck-code/SupportFlow-AI/internal/database"
	"github.com/Planck-code/SupportFlow-AI/internal/middleware"
	"github.com/Planck-code/SupportFlow-AI/internal/ratelimit"
	"github.com/gin-gonic/gin"
)

func TestSlowReads(t *testing.T) {
	engine := gin.New()
	engine.Use(middleware.RequestLimits)
	engine.POST("/", func(c *gin.Context) { c.Status(201) })
	s := httpServer(engine, config.HTTP{ReadHeader: 100 * time.Millisecond, Read: 200 * time.Millisecond, Write: time.Second})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve(l)
	defer s.Close()
	for _, body := range []bool{false, true} {
		conn, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		payload := "POST / HTTP/1.1\r\nHost: localhost\r\n"
		if body {
			payload += "Content-Length: 2\r\n\r\nx"
		}
		if _, err := io.WriteString(conn, payload); err != nil {
			t.Fatal(err)
		}
		line, err := bufio.NewReader(conn).ReadString('\n')
		if body {
			if !strings.Contains(line, " 408 ") {
				t.Fatalf("slow body: %q %v", line, err)
			}
		} else if !errors.Is(err, io.EOF) {
			t.Fatalf("slow header: %q %v", line, err)
		}
	}
}
func TestDraining(t *testing.T) {
	d := drainState{stopping: true}
	e := gin.New()
	e.Use(d.admit)
	for _, path := range []string{"/healthz", "/readyz", "/tickets"} {
		e.GET(path, func(c *gin.Context) { c.Status(200) })
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if (path == "/healthz" && w.Code != 200) || (path != "/healthz" && w.Code != 503) {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}
func TestListenFailure(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t.Setenv("PORT", strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_PORT", "1")
	t.Setenv("DB_PASSWORD", rand.Text())
	t.Setenv("JWT_SECRET", rand.Text()+rand.Text())
	t.Setenv("AI_API_KEY", "")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if err := run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil || err.Error() != "HTTP listen failed" {
		t.Fatalf("unexpected startup result: %v", err)
	}
}
func TestCloseDependencies(t *testing.T) {
	cfg := config.Database{Host: "127.0.0.1", Port: 1, User: "fixture", Name: "fixture", Password: rand.Text(), Timeout: time.Second}
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	limiter := ratelimit.New(config.Redis{Host: "127.0.0.1", Port: 1}, pool)
	closed := false
	if err := closeDependencies(func() { closed = true }, limiter, pool); err != nil {
		t.Fatal(err)
	}
	if !closed || limiter.Close() == nil || !strings.Contains(fmt.Sprint(pool.Ping()), "database is closed") {
		t.Fatal("dependency still open")
	}
}

// A closer that ignores cancellation cannot extend the process exit budget.
func TestCleanupDeadline(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stop, cancel := context.WithCancel(context.Background())
	cancel()
	release := make(chan struct{})
	defer close(release)
	start := time.Now()
	err = serve(stop, &http.Server{}, l, new(drainState), 100*time.Millisecond, func() error { <-release; return nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil || err.Error() != "shutdown deadline exceeded" || time.Since(start) > time.Second {
		t.Fatal("unbounded cleanup or unexpected exit")
	}
}
