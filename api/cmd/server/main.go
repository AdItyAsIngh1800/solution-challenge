package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/config"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/engine"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/handler"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/middleware"
)

func main() {
	logger := buildLogger()
	defer logger.Sync() //nolint:errcheck

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("failed to load config", zap.Error(err))
	}

	pgPool, err := db.NewPostgresPool(context.Background(), cfg.Database)
	if err != nil {
		logger.Fatal("failed to connect to postgres", zap.Error(err))
	}
	defer pgPool.Close()

	redisClient, err := db.NewRedisClient(cfg.Redis)
	if err != nil {
		logger.Fatal("failed to connect to redis", zap.Error(err))
	}
	defer redisClient.Close()

	r := chi.NewRouter()

	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(zapMiddleware(logger))
	r.Use(chimiddleware.Recoverer)
	r.Use(chimiddleware.Timeout(55 * time.Millisecond))

	health := handler.NewHealthHandler(pgPool, redisClient)
	r.Get("/health", health.Health)
	r.Get("/ready", health.Ready)

	ruleCache := engine.NewRuleCache(logger, redisClient.Client)
	stopSub, err := ruleCache.SubscribeInvalidations(context.Background())
	if err != nil {
		logger.Fatal("failed to subscribe to rule invalidations", zap.Error(err))
	}
	defer stopSub() //nolint:errcheck

	evaluateHandler := handler.NewEvaluateHandler(logger, pgPool, redisClient, ruleCache)
	
	r.Route("/v1", func(r chi.Router) {
		r.Get("/ping", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"message":"pong"}`)) //nolint:errcheck
		})

		// Protected routes
		r.Group(func(r chi.Router) {
			// Require authentication
			r.Use(middleware.AuthMiddleware(logger, cfg.Clerk.SecretKey))
			
			r.Post("/evaluate", evaluateHandler.Evaluate)
		})
	})

	srv := &http.Server{
		Addr:         ":" + cfg.App.Port,
		Handler:      r,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		logger.Info("server starting", zap.String("addr", srv.Addr), zap.String("env", cfg.App.Env))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down gracefully")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("shutdown error", zap.Error(err))
	}
}

func buildLogger() *zap.Logger {
	if os.Getenv("APP_ENV") == "production" || os.Getenv("APP_ENV") == "production-us" || os.Getenv("APP_ENV") == "production-eu" {
		l, _ := zap.NewProduction()
		return l
	}
	l, _ := zap.NewDevelopment()
	return l
}

func zapMiddleware(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			logger.Info("request",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Int("status", ww.Status()),
				zap.Duration("latency", time.Since(start)),
				zap.String("request_id", chimiddleware.GetReqID(r.Context())),
			)
		})
	}
}
