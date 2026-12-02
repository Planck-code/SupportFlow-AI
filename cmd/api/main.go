package main

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	drivermysql "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"

	"github.com/Planck-code/SupportFlow-AI/internal/ai"
	"github.com/Planck-code/SupportFlow-AI/internal/auth"
	"github.com/Planck-code/SupportFlow-AI/internal/config"
	"github.com/Planck-code/SupportFlow-AI/internal/database"
	"github.com/Planck-code/SupportFlow-AI/internal/handler"
	"github.com/Planck-code/SupportFlow-AI/internal/middleware"
	"github.com/Planck-code/SupportFlow-AI/internal/ratelimit"
	"github.com/Planck-code/SupportFlow-AI/internal/repository"
	"github.com/Planck-code/SupportFlow-AI/internal/router"
	"github.com/Planck-code/SupportFlow-AI/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	stop, restore := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(stop, logger)
	restore()
	if err != nil {
		logger.Error("API exited", "reason", err)
		os.Exit(1)
	}
}

type quietRedisLog struct{}

func (quietRedisLog) Printf(context.Context, string, ...interface{}) {}

func run(stop context.Context, logger *slog.Logger) error {
	redis.SetLogger(quietRedisLog{})
	if err := drivermysql.SetLogger(log.New(io.Discard, "", 0)); err != nil {
		return errors.New("cannot configure database logging")
	}
	settings, err := config.LoadHTTP()
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	redisCfg, err := config.LoadRedis()
	if err != nil {
		return err
	}
	secret, err := config.LoadJWT()
	if err != nil {
		return err
	}
	tokens, err := auth.NewJWT(secret)
	if err != nil {
		return errors.New("cannot initialize JWT signing")
	}
	gin.SetMode(gin.ReleaseMode)
	dbCfg, err := config.LoadDatabase()
	if err != nil {
		return err
	}
	db, err := database.Open(dbCfg)
	if err != nil {
		return errors.New("cannot initialize database pool")
	}
	pool, err := db.DB()
	if err != nil {
		return errors.New("cannot access database pool")
	}

	ctx, cancel := context.WithTimeout(stop, 2*time.Second)
	err = pool.PingContext(ctx)
	cancel()
	if err != nil {
		logger.Warn("database unavailable; readiness will return 503")
	}
	users := repository.NewUsersWithTimeout(db, settings.Query)
	registration := service.NewRegistration(users)
	login, err := service.NewLogin(users, tokens)
	if err != nil {
		pool.Close()
		return errors.New("cannot initialize login service")
	}
	ticketRepo := repository.NewTicketsWithTimeout(db, settings.Query)
	var aiClient ai.Client
	closeAI := func() {}
	aiCfg, err := config.LoadAI()
	if err == nil {
		client, createErr := ai.NewClient(aiCfg)
		err = createErr
		if err == nil {
			aiClient = client
			closeAI = client.CloseIdleConnections
		}
	}
	if err != nil {
		logger.Info("AI analysis unavailable")
	}
	tickets := handler.Tickets{Service: service.NewTicketService(ticketRepo), AI: service.NewAIRuns(ticketRepo, aiClient, aiCfg.Model)}
	limiter := ratelimit.New(redisCfg, pool)
	drain := new(drainState)
	routes := router.New(logger, pool, registration, login, middleware.Authenticate(tokens, users), users, tickets, limiter, drain.admit)
	cleanup := func() error { return closeDependencies(closeAI, limiter, pool) }
	if err := routes.SetTrustedProxies(redisCfg.TrustedProxies); err != nil {
		cleanup()
		return errors.New("invalid trusted proxies")
	}
	server := httpServer(routes, settings)
	server.Addr = ":" + strconv.Itoa(cfg.Port)
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		cleanup()
		return errors.New("HTTP listen failed")
	}
	return serve(stop, server, listener, drain, settings.Shutdown, cleanup, logger)
}

func httpServer(routes http.Handler, settings config.HTTP) *http.Server {
	return &http.Server{
		Handler:           routes,
		ReadHeaderTimeout: settings.ReadHeader,
		ReadTimeout:       settings.Read,
		WriteTimeout:      settings.Write,
		IdleTimeout:       settings.Idle,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
}

func closeDependencies(closeAI func(), limiter, pool io.Closer) error {
	closeAI()
	return errors.Join(limiter.Close(), pool.Close())
}
