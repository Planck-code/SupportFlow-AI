package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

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
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	secret, err := config.LoadJWT()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	tokens, err := auth.NewJWT(secret)
	if err != nil {
		logger.Error("cannot initialize JWT signing")
		os.Exit(1)
	}
	gin.SetMode(gin.ReleaseMode)
	dbCfg, err := config.LoadDatabase()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	db, err := database.Open(dbCfg)
	if err != nil {
		logger.Error("cannot initialize database pool")
		os.Exit(1)
	}
	pool, err := db.DB()
	if err != nil {
		logger.Error("cannot access database pool")
		os.Exit(1)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	err = pool.PingContext(ctx)
	cancel()
	if err != nil {
		logger.Warn("database unavailable; readiness will return 503")
	}
	users := repository.NewUsers(db)
	registration := service.NewRegistration(users)
	login, err := service.NewLogin(users, tokens)
	if err != nil {
		logger.Error("cannot initialize login service")
		os.Exit(1)
	}
	ticketRepo := repository.NewTickets(db)
	var aiClient ai.Client
	aiCfg, err := config.LoadAI()
	if err == nil {
		aiClient, err = ai.NewClient(aiCfg)
	}
	if err != nil {
		logger.Info("AI analysis unavailable")
	}
	tickets := handler.Tickets{Service: service.NewTicketService(ticketRepo), AI: service.NewAIRuns(ticketRepo, aiClient, aiCfg.Model)}
	redisCfg, err := config.LoadRedis()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	limiter := ratelimit.New(redisCfg, pool)
	defer limiter.Close()
	routes := router.New(logger, pool, registration, login, middleware.Authenticate(tokens, users), users, tickets, limiter)
	if err := routes.SetTrustedProxies(redisCfg.TrustedProxies); err != nil {
		logger.Error("invalid trusted proxies")
		os.Exit(1)
	}
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           routes,
		ReadHeaderTimeout: 5 * time.Second,
	}
	logger.Info("starting HTTP server", "addr", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		logger.Error("HTTP server stopped", "error", err)
		os.Exit(1)
	}
}
