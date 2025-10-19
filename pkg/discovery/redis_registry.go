// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package discovery provides a lightweight service registry backed by Redis.
// The implementation keeps things intentionally small and composable so that
// services can register themselves and discover peers without introducing
// additional infrastructure dependencies.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	defaultTTL           = 30 * time.Second
	defaultScanBatch     = 128
	serviceKeyPrefix     = "services:"
	serviceAddrField     = "addr"
	serviceMetadataField = "metadata"
	serviceLastSeenField = "lastSeen"
	redisCallTimeout     = 2 * time.Second
)

// Well-known service identifiers.
const (
	ServiceOrchestrator = "orchestrator"
	ServiceRetriever    = "retriever"
	ServiceAPI          = "api_server"
)

// Instance represents a single service instance registration.
type Instance struct {
	Service  string
	ID       string
	Addr     string
	Metadata map[string]string
	LastSeen time.Time
}

// RedisRegistry stores service registrations in Redis using hash keys with TTL.
type RedisRegistry struct {
	client *redis.Client
	ttl    time.Duration
	prefix string
}

// NewRedisRegistry returns a Redis-backed registry. TTL defaults to 30s when zero.
func NewRedisRegistry(client *redis.Client, ttl time.Duration) *RedisRegistry {
	if client == nil {
		panic("discovery: redis client is nil")
	}
	if ttl <= 0 {
		ttl = defaultTTL
	}
	return &RedisRegistry{
		client: client,
		ttl:    ttl,
		prefix: serviceKeyPrefix,
	}
}

// Register inserts or updates a service instance entry with the configured TTL.
func (r *RedisRegistry) Register(ctx context.Context, inst Instance) error {
	if err := validateInstance(inst); err != nil {
		return err
	}
	fields := map[string]any{
		serviceAddrField:     inst.Addr,
		serviceLastSeenField: time.Now().Unix(),
	}
	if len(inst.Metadata) > 0 {
		if data, err := json.Marshal(inst.Metadata); err == nil {
			fields[serviceMetadataField] = string(data)
		} else {
			return fmt.Errorf("marshal metadata: %w", err)
		}
	}
	callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	key := r.key(inst.Service, inst.ID)
	if err := r.client.HSet(callCtx, key, fields).Err(); err != nil {
		return fmt.Errorf("failed to register service instance %s/%s with Redis: %w", inst.Service, inst.ID, err)
	}
	if r.ttl > 0 {
		if err := r.client.Expire(callCtx, key, r.ttl).Err(); err != nil {
			return fmt.Errorf("failed to set TTL for service instance %s/%s: %w", inst.Service, inst.ID, err)
		}
	}
	return nil
}

// Heartbeat refreshes the TTL for an existing registration.
func (r *RedisRegistry) Heartbeat(ctx context.Context, service, id string) error {
	service = sanitizeName(service)
	if service == "" || strings.TrimSpace(id) == "" {
		return errors.New("service and id must be set")
	}
	callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	key := r.key(service, id)
	pipe := r.client.Pipeline()
	pipe.HSet(callCtx, key, serviceLastSeenField, time.Now().Unix())
	if r.ttl > 0 {
		pipe.Expire(callCtx, key, r.ttl)
	}
	_, err := pipe.Exec(callCtx)
	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to send heartbeat for service instance %s/%s: %w", service, id, err)
	}
	return nil
}

// Deregister removes a service instance entry.
func (r *RedisRegistry) Deregister(ctx context.Context, service, id string) error {
	service = sanitizeName(service)
	if service == "" || strings.TrimSpace(id) == "" {
		return errors.New("service and id must be set")
	}
	callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
	defer cancel()
	if err := r.client.Del(callCtx, r.key(service, id)).Err(); err != nil {
		return fmt.Errorf("failed to deregister service instance %s/%s from Redis: %w", service, id, err)
	}
	return nil
}

// Instances returns all active registrations for a service.
func (r *RedisRegistry) Instances(ctx context.Context, service string) ([]Instance, error) {
	service = sanitizeName(service)
	if service == "" {
		return nil, errors.New("service name must be set")
	}
	iter := r.client.Scan(ctx, 0, r.prefix+service+":*", defaultScanBatch).Iterator()
	var out []Instance
	for iter.Next(ctx) {
		key := iter.Val()
		instanceID := strings.TrimPrefix(key, r.prefix+service+":")
		if instanceID == "" {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
		vals, err := r.client.HGetAll(callCtx, key).Result()
		cancel()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				continue
			}
			return nil, err
		}
		addr := strings.TrimSpace(vals[serviceAddrField])
		if addr == "" {
			continue
		}
		inst := Instance{
			Service: service,
			ID:      instanceID,
			Addr:    addr,
		}
		if raw := vals[serviceMetadataField]; raw != "" {
			var meta map[string]string
			if err := json.Unmarshal([]byte(raw), &meta); err == nil {
				inst.Metadata = meta
			}
		}
		if ts := vals[serviceLastSeenField]; ts != "" {
			if unix, err := parseUnix(ts); err == nil {
				inst.LastSeen = unix
			}
		}
		if inst.LastSeen.IsZero() {
			inst.LastSeen = time.Now()
		}
		out = append(out, inst)
	}
	if err := iter.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastSeen.After(out[j].LastSeen)
	})
	return out, nil
}

// ResolveAddr returns the freshest instance address for the given service.
func (r *RedisRegistry) ResolveAddr(ctx context.Context, service string) (string, error) {
	insts, err := r.Instances(ctx, service)
	if err != nil {
		return "", err
	}
	if len(insts) == 0 {
		return "", redis.Nil
	}
	return insts[0].Addr, nil
}

func (r *RedisRegistry) key(service, id string) string {
	return fmt.Sprintf("%s%s:%s", r.prefix, sanitizeName(service), strings.TrimSpace(id))
}

func sanitizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func validateInstance(inst Instance) error {
	if sanitizeName(inst.Service) == "" {
		return errors.New("service name must not be empty")
	}
	if strings.TrimSpace(inst.ID) == "" {
		return errors.New("instance id must not be empty")
	}
	if strings.TrimSpace(inst.Addr) == "" {
		return errors.New("instance addr must not be empty")
	}
	return nil
}

func parseUnix(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errors.New("empty timestamp")
	}
	sec, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(sec, 0), nil
}
