// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package noderegistry

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisRegistry stores node entries in Redis.
type RedisRegistry struct {
	rdb *redis.Client
	// ttl defines how long heartbeats remain valid.
	ttl time.Duration
}

// NewRedisRegistry creates a registry using the given Redis client.
func NewRedisRegistry(rdb *redis.Client, ttl time.Duration) *RedisRegistry {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &RedisRegistry{rdb: rdb, ttl: ttl}
}

func nodeKey(name string) string { return "node:" + name }
func hwKey(name string) string   { return "hardware:" + name }
func hbKey(name string) string   { return "node:" + name + ":hb" }

const ipMapKey = "node:ips"
const macMapKey = "node:macs"

// Register adds or updates a node entry.
func (r *RedisRegistry) Register(name, ip, mac string, opts NodeOptions) error {
	if err := validateIP(ip); err != nil {
		return fmt.Errorf("invalid IP address %s for node %s: %w", ip, name, err)
	}
	if err := validateMAC(mac); err != nil {
		return fmt.Errorf("invalid MAC address %s for node %s: %w", mac, name, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	upperMAC := strings.ToUpper(mac)
	opts = sanitizeOptions(opts)

	// check for duplicate IP/MAC
	if other, err := r.rdb.HGet(ctx, ipMapKey, ip).Result(); err == nil && other != "" && other != name {
		return errors.New("duplicate IP")
	}
	if other, err := r.rdb.HGet(ctx, macMapKey, upperMAC).Result(); err == nil && other != "" && other != name {
		return errors.New("duplicate MAC")
	}

	// fetch previous values to clean maps
	prev, _ := r.rdb.HGetAll(ctx, nodeKey(name)).Result()
	pipe := r.rdb.TxPipeline()
	if pIP, ok := prev["ip"]; ok && pIP != ip {
		pipe.HDel(ctx, ipMapKey, pIP)
	}
	if pMAC, ok := prev["mac"]; ok && !strings.EqualFold(pMAC, mac) {
		pipe.HDel(ctx, macMapKey, strings.ToUpper(pMAC))
	}

	now := fmt.Sprint(time.Now().UnixMilli())
	modelsJoined := strings.Join(opts.Models, ",")
	backendsJoined := strings.Join(opts.Backends, ",")
	zone := strings.TrimSpace(opts.Zone)
	if zone == "" {
		zone = "default" // Default zone for nodes without explicit zone
	}
	fields := map[string]string{
		"ip":         ip,
		"mac":        upperMAC,
		"last_seen":  now,
		"tier":       opts.Tier,
		"models":     modelsJoined,
		"backends":   backendsJoined,
		"warm_cache": strconv.FormatBool(opts.WarmCache),
		"zone":       zone,
	}
	pipe.HSet(ctx, nodeKey(name), fields)
	pipe.Expire(ctx, nodeKey(name), r.ttl)
	pipe.HSet(ctx, ipMapKey, ip, name)
	pipe.HSet(ctx, macMapKey, upperMAC, name)
	pipe.Set(ctx, hbKey(name), "1", r.ttl)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to register node %s (ip=%s, mac=%s) in Redis: %w", name, ip, mac, err)
	}
	return nil
}

// List returns all registered nodes.
func (r *RedisRegistry) List() []NodeEntry {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var res []NodeEntry
	var cursor uint64
	for {
		keys, next, err := r.rdb.Scan(ctx, cursor, "node:*", 256).Result()
		if err != nil {
			return res
		}
		filtered := make([]string, 0, len(keys))
		for _, k := range keys {
			if strings.HasSuffix(k, ":hb") || k == ipMapKey || k == macMapKey {
				continue
			}
			filtered = append(filtered, k)
		}
		if len(filtered) > 0 {
			pipe := r.rdb.Pipeline()
			cmds := make([]*redis.MapStringStringCmd, len(filtered))
			for i, k := range filtered {
				cmds[i] = pipe.HGetAll(ctx, k)
			}
			if _, err := pipe.Exec(ctx); err != nil {
				cursor = next
				if cursor == 0 {
					break
				}
				continue
			}
			for i, k := range filtered {
				fields, err := cmds[i].Result()
				if err != nil || len(fields) == 0 {
					continue
				}
				var last int64
				if ts, err := strconv.ParseInt(fields["last_seen"], 10, 64); err == nil {
					last = ts
				}
				warm, _ := strconv.ParseBool(fields["warm_cache"])
				zone := fields["zone"]
				if zone == "" {
					zone = "default" // Backward compatibility for nodes without zone
				}
				res = append(res, NodeEntry{
					Name:      strings.TrimPrefix(k, "node:"),
					IP:        fields["ip"],
					MAC:       fields["mac"],
					Tier:      fields["tier"],
					Models:    parseList(fields["models"]),
					Backends:  parseList(fields["backends"]),
					WarmCache: warm,
					Zone:      zone,
					LastSeen:  last,
				})
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return res
}

// Delete removes a node entry.
func (r *RedisRegistry) Delete(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	fields, err := r.rdb.HGetAll(ctx, nodeKey(name)).Result()
	if err != nil || len(fields) == 0 {
		return errors.New("not found")
	}
	r.rdb.HDel(ctx, ipMapKey, fields["ip"])
	r.rdb.HDel(ctx, macMapKey, fields["mac"])
	r.rdb.Del(ctx, nodeKey(name), hbKey(name), hwKey(name))
	return nil
}

// UpdateHeartbeat refreshes the TTL for the node heartbeat and extends instance TTL.
func (r *RedisRegistry) UpdateHeartbeat(name string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if ok, _ := r.rdb.Exists(ctx, nodeKey(name)).Result(); ok == 0 {
		return false
	}
	r.rdb.Set(ctx, hbKey(name), "1", r.ttl)
	r.rdb.Expire(ctx, nodeKey(name), r.ttl) // Extend instance key TTL
	now := fmt.Sprint(time.Now().UnixMilli())
	r.rdb.HSet(ctx, nodeKey(name), "last_seen", now)
	return true
}

// ActiveSince returns nodes with a heartbeat not older than d.
func (r *RedisRegistry) ActiveSince(d time.Duration) []NodeEntry {
	cutoff := time.Now().Add(-d).UnixMilli()
	nodes := r.List()
	var out []NodeEntry
	for _, n := range nodes {
		if n.LastSeen >= cutoff {
			out = append(out, n)
		}
	}
	return out
}

// SetHardwareInfo stores hardware details for a node.
func (r *RedisRegistry) SetHardwareInfo(name string, data []byte) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if ok, _ := r.rdb.Exists(ctx, nodeKey(name)).Result(); ok == 0 {
		return false
	}
	buf := make([]byte, len(data))
	copy(buf, data)
	return r.rdb.Set(ctx, hwKey(name), buf, 0).Err() == nil
}

// GetHardwareInfo retrieves stored hardware details.
func (r *RedisRegistry) GetHardwareInfo(name string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	val, err := r.rdb.Get(ctx, hwKey(name)).Bytes()
	if err != nil {
		return nil, false
	}
	return val, true
}

// ListHardwareInfo returns all stored hardware details keyed by node name.
func (r *RedisRegistry) ListHardwareInfo() map[string][]byte {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out := make(map[string][]byte)
	var cursor uint64
	for {
		// Iterate keys in pages to avoid blocking Redis with KEYS
		keys, next, err := r.rdb.Scan(ctx, cursor, "hardware:*", 256).Result()
		if err != nil {
			// return what we have so far; callers can handle partials
			return out
		}
		if len(keys) > 0 {
			// Pipeline GETs for the page to cut round trips
			pipe := r.rdb.Pipeline()
			cmds := make([]*redis.StringCmd, len(keys))
			for i, k := range keys {
				cmds[i] = pipe.Get(ctx, k)
			}
			if _, err := pipe.Exec(ctx); err == nil {
				for i, k := range keys {
					if val, err := cmds[i].Bytes(); err == nil {
						out[strings.TrimPrefix(k, "hardware:")] = val
					}
				}
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return out
}

// HealthCheck verifies that the Redis connection backing the registry is
// responsive. Any ping error is surfaced so callers can mark the registry
// service as degraded.
func (r *RedisRegistry) HealthCheck(ctx context.Context) error {
	if r == nil || r.rdb == nil {
		return errors.New("redis client not initialised")
	}
	c, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := r.rdb.Ping(c).Err(); err != nil {
		return fmt.Errorf("Redis health check failed: %w", err)
	}
	return nil
}

// Close closes the underlying Redis connection.
func (r *RedisRegistry) Close() error { return r.rdb.Close() }

func parseList(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			key := strings.ToLower(v)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
