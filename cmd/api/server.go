package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type drainState struct {
	mu       sync.Mutex
	stopping bool
	active   sync.WaitGroup
}

func (d *drainState) admit(c *gin.Context) {
	d.mu.Lock()
	if d.stopping {
		d.mu.Unlock()
		if c.FullPath() == "/healthz" {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(503, gin.H{"code": "draining", "message": "server stopping", "request_id": c.GetString("request_id")})
		return
	}
	d.active.Add(1)
	d.mu.Unlock()
	defer d.active.Done()
	c.Next()
}

func serve(stop context.Context, s *http.Server, l net.Listener, d *drainState, total time.Duration, cleanup func() error, logger *slog.Logger) error {
	requests, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.BaseContext = func(net.Listener) context.Context { return requests }
	served := make(chan error, 1)
	go func() { served <- s.Serve(l) }()
	logger.Info("HTTP server started", "addr", l.Addr().String())
	var failure error
	select {
	case <-stop.Done():
		logger.Info("stop signal received")
	case err := <-served:
		if !errors.Is(err, http.ErrServerClosed) {
			failure = errors.New("HTTP serve failed")
		}
	}

	end := time.Now().Add(total)
	d.mu.Lock()
	d.stopping = true
	d.mu.Unlock()
	grace, release := context.WithDeadline(context.Background(), end.Add(-5*time.Second))
	err := s.Shutdown(grace)
	release()
	if err != nil {
		logger.Warn("shutdown grace expired")
		cancel()
		// Shutdown already waited for handlers on the normal path. On the forced
		// path allow four seconds for interrupted SQL and detached AI finalization.
		drained := make(chan struct{})
		go func() {
			_ = s.Close()
			d.active.Wait()
			close(drained)
		}()
		flush := time.NewTimer(time.Until(end.Add(-time.Second)))
		select {
		case <-drained:
		case <-flush.C:
			failure = errors.New("request cleanup deadline exceeded")
		}
		flush.Stop()
	}
	done := make(chan error, 1)
	go func() { done <- cleanup() }()
	timer := time.NewTimer(time.Until(end))
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return errors.New("dependency cleanup failed")
		}
		if failure == nil {
			logger.Info("shutdown complete")
		}
		return failure
	case <-timer.C:
		return errors.New("shutdown deadline exceeded")
	}
}
