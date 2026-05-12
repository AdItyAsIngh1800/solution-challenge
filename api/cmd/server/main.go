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
	"github.com/riandyrn/otelchi"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/async"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/config"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/engine"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/handler"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/middleware"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/notify"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/observability"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/worker"
)

func main() {
	logger := buildLogger()
	defer logger.Sync() //nolint:errcheck

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("failed to load config", zap.Error(err))
	}

	tracerShutdown, err := observability.Setup(context.Background(), "bias-firewall-api", cfg.App.Env)
	if err != nil {
		logger.Warn("otel setup failed; continuing without tracing", zap.Error(err))
	}
	defer func() {
		if tracerShutdown != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = tracerShutdown(ctx)
		}
	}()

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
	r.Use(otelchi.Middleware("bias-firewall-api", otelchi.WithChiRoutes(r)))
	r.Use(zapMiddleware(logger))
	r.Use(chimiddleware.Recoverer)
	// NOTE: the SLA-bound 55ms Timeout middleware is scoped to /v1 below.
	// Applying it globally would preempt the deep /ready probe (which has
	// its own 3s context timeout) under DB stress, driving false-positive
	// pod restarts.

	health := handler.NewHealthHandler(pgPool, redisClient)
	// /health = liveness (shallow, always 200); /ready = readiness (deep, 503 on dep failure).
	// Matches docs/api.md and standard k8s probe conventions.
	r.Get("/health", health.Liveness)
	r.Get("/ready", health.Readiness)

	ruleCache := engine.NewRuleCache(logger, redisClient.Client)
	stopSub, err := ruleCache.SubscribeInvalidations(context.Background())
	if err != nil {
		logger.Fatal("failed to subscribe to rule invalidations", zap.Error(err))
	}
	defer stopSub() //nolint:errcheck

	asyncCtx, asyncCancel := context.WithCancel(context.Background())
	defer asyncCancel()

	notifier := buildNotifier(asyncCtx, logger)

	webhookDeliverer := async.NewWebhookDeliverer(logger, pgPool, async.WebhookOptions{})
	webhookDeliverer.Start(asyncCtx)

	persister := async.NewPersister(logger, pgPool, async.PersisterOptions{
		Webhooks: webhookDeliverer,
		Notifier: notifier,
	})
	persister.Start(asyncCtx)

	reviewProcessor := worker.NewReviewProcessor(logger, pgPool, notifier, worker.ReviewProcessorOptions{
		WorkerID: workerID(cfg.App.Env),
	})
	go reviewProcessor.Run(asyncCtx)

	evaluateHandler := handler.NewEvaluateHandler(logger, pgPool, redisClient, ruleCache, persister)
	
	r.Route("/v1", func(r chi.Router) {
		// PRD §7 SLA budget. Scoped to /v1 (not the global chain) so the
		// readiness probe — which makes its own 3s Postgres/Redis pings —
		// isn't preempted under DB stress.
		r.Use(chimiddleware.Timeout(55 * time.Millisecond))

		r.Get("/ping", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"message":"pong"}`)) //nolint:errcheck
		})

		// Protected routes. Order matters: auth must run first so the rate
		// limiter can key on the Clerk subject.
		r.Group(func(r chi.Router) {
			r.Use(middleware.AuthMiddleware(logger, cfg.Clerk.SecretKey))
			r.Use(middleware.RateLimit(logger, 1000, time.Second, 1))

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

	asyncCancel()
	persister.Stop()
	webhookDeliverer.Stop()
}

func buildNotifier(ctx context.Context, logger *zap.Logger) async.Notifier {
	topicARN := os.Getenv("REVIEW_NOTIFICATION_SNS_TOPIC_ARN")
	if topicARN == "" {
		return notify.NoopNotifier{Logger: logger}
	}
	n, err := notify.NewSNSNotifier(ctx, logger, topicARN)
	if err != nil {
		logger.Warn("failed to init SNS notifier; falling back to noop", zap.Error(err))
		return notify.NoopNotifier{Logger: logger}
	}
	logger.Info("SNS notifier configured", zap.String("topic_arn", topicARN))
	return n
}

func workerID(env string) string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}
	return env + "/" + host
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
