package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"
)

type Config struct {
	App      AppConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Clerk    ClerkConfig
	Firewall FirewallConfig
}

type AppConfig struct {
	Env  string
	Port string
}

type DatabaseConfig struct {
	URL             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

type RedisConfig struct {
	URL string
}

type ClerkConfig struct {
	SecretKey    string
	PublicKeyPEM string
}

type FirewallConfig struct {
	IdempotencyTTL    time.Duration
	RuleCacheTTL      time.Duration
	LatencyBudget     time.Duration
	ReviewQueueSLAHrs int
}

func Load() (*Config, error) {
	cfg := &Config{
		App: AppConfig{
			Env:  getEnv("APP_ENV", "development"),
			Port: getEnv("APP_PORT", "8080"),
		},
		Database: DatabaseConfig{
			URL:             requireEnv("DATABASE_URL"),
			MaxConns:        int32(getEnvInt("DB_MAX_CONNS", 20)),
			MinConns:        int32(getEnvInt("DB_MIN_CONNS", 2)),
			MaxConnLifetime: getEnvDuration("DB_MAX_CONN_LIFETIME", 30*time.Minute),
			MaxConnIdleTime: getEnvDuration("DB_MAX_CONN_IDLE_TIME", 5*time.Minute),
		},
		Redis: RedisConfig{
			URL: requireEnv("REDIS_URL"),
		},
		Clerk: ClerkConfig{
			// CLERK_SECRET_KEY is the canonical name (matches Clerk's own SDK
			// convention and the dashboard env). CLERK_SECRET is honoured
			// during the migration window with a deprecation warning.
			SecretKey:    requireEither("CLERK_SECRET_KEY", "CLERK_SECRET"),
			PublicKeyPEM: getEnv("CLERK_PUBLIC_KEY", ""),
		},
		Firewall: FirewallConfig{
			IdempotencyTTL:    getEnvDuration("IDEMPOTENCY_TTL", 60*time.Second),
			RuleCacheTTL:      getEnvDuration("RULE_CACHE_TTL", 60*time.Second),
			LatencyBudget:     getEnvDuration("LATENCY_BUDGET", 50*time.Millisecond),
			ReviewQueueSLAHrs: getEnvInt("REVIEW_QUEUE_SLA_HOURS", 4),
		},
	}
	return cfg, nil
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("required environment variable %q is not set", key))
	}
	return v
}

// requireEither returns the value of primary if set, otherwise legacy with a
// deprecation warning, otherwise panics naming primary. Used for env-var
// renames so an in-flight deploy can roll over without a hard cutover.
func requireEither(primary, legacy string) string {
	if v := os.Getenv(primary); v != "" {
		return v
	}
	if v := os.Getenv(legacy); v != "" {
		log.Printf("WARN: env var %q is deprecated; use %q instead", legacy, primary)
		return v
	}
	panic(fmt.Sprintf("required environment variable %q is not set", primary))
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
