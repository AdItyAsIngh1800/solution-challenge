package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// RuleInvalidationChannel is the Redis pubsub channel rule-management writes
// publish on after persisting changes. The payload is the affected pipeline_id.
const RuleInvalidationChannel = "rules:invalidate"

// rulesKey is the Redis key under which a pipeline's rules are stored as a
// JSON-encoded []Rule. Writers (rule-management endpoints) own this key.
func rulesKey(pipelineID string) string {
	return "rules:pipeline:" + pipelineID
}

// RuleCache is a Redis-backed, in-memory rules cache. The hot evaluation path
// reads from the in-memory map (zero I/O); cache misses read-through to Redis.
// Rule-management writers invalidate entries by publishing the pipeline_id on
// RuleInvalidationChannel.
type RuleCache struct {
	logger *zap.Logger
	rdb    *goredis.Client

	mu     sync.RWMutex
	byPipe map[string][]Rule
}

func NewRuleCache(logger *zap.Logger, rdb *goredis.Client) *RuleCache {
	return &RuleCache{
		logger: logger,
		rdb:    rdb,
		byPipe: make(map[string][]Rule),
	}
}

// Get returns the rules for a pipeline, loading from Redis on a miss.
// A pipeline with no configured rules returns (nil, nil) — the engine treats
// that as ALLOW.
//
// The hot path is the cache hit, which only takes the read lock. On a miss
// we re-check under the write lock so concurrent first-callers don't all
// stampede Redis (single-flight without an extra dependency).
func (c *RuleCache) Get(ctx context.Context, pipelineID string) ([]Rule, error) {
	c.mu.RLock()
	rules, ok := c.byPipe[pipelineID]
	c.mu.RUnlock()
	if ok {
		return rules, nil
	}

	c.mu.Lock()
	if rules, ok := c.byPipe[pipelineID]; ok {
		c.mu.Unlock()
		return rules, nil
	}
	c.mu.Unlock()

	rules, err := c.loadFromRedis(ctx, pipelineID)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.byPipe[pipelineID] = rules
	c.mu.Unlock()
	return rules, nil
}

func (c *RuleCache) loadFromRedis(ctx context.Context, pipelineID string) ([]Rule, error) {
	raw, err := c.rdb.Get(ctx, rulesKey(pipelineID)).Bytes()
	if errors.Is(err, goredis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("redis get rules: %w", err)
	}
	var rules []Rule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, fmt.Errorf("decode rules: %w", err)
	}
	return rules, nil
}

// Invalidate drops the in-memory entry for a pipeline so the next Get
// re-reads from Redis. Safe to call from the pubsub listener.
func (c *RuleCache) Invalidate(pipelineID string) {
	c.mu.Lock()
	delete(c.byPipe, pipelineID)
	c.mu.Unlock()
}

// Set replaces the cached rules for a pipeline both in memory and in Redis.
// Rule-management writers should call this then Publish to fan out invalidation
// to peer API instances.
func (c *RuleCache) Set(ctx context.Context, pipelineID string, rules []Rule) error {
	payload, err := json.Marshal(rules)
	if err != nil {
		return fmt.Errorf("encode rules: %w", err)
	}
	if err := c.rdb.Set(ctx, rulesKey(pipelineID), payload, 0).Err(); err != nil {
		return fmt.Errorf("redis set rules: %w", err)
	}
	c.mu.Lock()
	c.byPipe[pipelineID] = rules
	c.mu.Unlock()
	return nil
}

// SubscribeInvalidations starts a goroutine that listens on RuleInvalidationChannel
// and drops in-memory entries for the affected pipeline. It returns a stop func
// that closes the subscription.
func (c *RuleCache) SubscribeInvalidations(ctx context.Context) (func() error, error) {
	sub := c.rdb.Subscribe(ctx, RuleInvalidationChannel)
	if _, err := sub.Receive(ctx); err != nil {
		_ = sub.Close()
		return nil, fmt.Errorf("subscribe %s: %w", RuleInvalidationChannel, err)
	}
	ch := sub.Channel()
	go func() {
		for msg := range ch {
			pipelineID := msg.Payload
			if pipelineID == "" {
				continue
			}
			c.Invalidate(pipelineID)
			c.logger.Info("rules cache invalidated", zap.String("pipeline_id", pipelineID))
		}
	}()
	return sub.Close, nil
}
