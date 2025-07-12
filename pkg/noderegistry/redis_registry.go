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
func (r *RedisRegistry) Register(name, ip, mac string) error {
	if err := validateIP(ip); err != nil {
		return err
	}
	if err := validateMAC(mac); err != nil {
		return err
	}

	ctx := context.Background()

	// check for duplicate IP/MAC
	if other, err := r.rdb.HGet(ctx, ipMapKey, ip).Result(); err == nil && other != "" && other != name {
		return errors.New("duplicate IP")
	}
	if other, err := r.rdb.HGet(ctx, macMapKey, strings.ToUpper(mac)).Result(); err == nil && other != "" && other != name {
		return errors.New("duplicate MAC")
	}

	// fetch previous values to clean maps
	prev, _ := r.rdb.HGetAll(ctx, nodeKey(name)).Result()
	if pIP, ok := prev["ip"]; ok && pIP != ip {
		r.rdb.HDel(ctx, ipMapKey, pIP)
	}
	if pMAC, ok := prev["mac"]; ok && !strings.EqualFold(pMAC, mac) {
		r.rdb.HDel(ctx, macMapKey, strings.ToUpper(pMAC))
	}

	now := fmt.Sprint(time.Now().UnixMilli())
	if err := r.rdb.HSet(ctx, nodeKey(name), map[string]string{"ip": ip, "mac": strings.ToUpper(mac), "last_seen": now}).Err(); err != nil {
		return err
	}
	r.rdb.HSet(ctx, ipMapKey, ip, name)
	r.rdb.HSet(ctx, macMapKey, strings.ToUpper(mac), name)
	r.rdb.Set(ctx, hbKey(name), "1", r.ttl)
	return nil
}

// List returns all registered nodes.
func (r *RedisRegistry) List() []NodeEntry {
	ctx := context.Background()
	keys, err := r.rdb.Keys(ctx, "node:*").Result()
	if err != nil {
		return nil
	}
	var res []NodeEntry
	for _, k := range keys {
		if strings.HasSuffix(k, ":hb") || k == ipMapKey || k == macMapKey {
			continue
		}
		fields, err := r.rdb.HGetAll(ctx, k).Result()
		if err != nil || len(fields) == 0 {
			continue
		}
		var last int64
		if ts, err := strconv.ParseInt(fields["last_seen"], 10, 64); err == nil {
			last = ts
		}
		res = append(res, NodeEntry{
			Name:     strings.TrimPrefix(k, "node:"),
			IP:       fields["ip"],
			MAC:      fields["mac"],
			LastSeen: last,
		})
	}
	return res
}

func timeFromMap(m map[string]string, key string) (int64, error) {
	if v, ok := m[key]; ok {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return 0, err
		}
		return n, nil
	}
	return 0, errors.New("missing")
}

// Delete removes a node entry.
func (r *RedisRegistry) Delete(name string) error {
	ctx := context.Background()
	fields, err := r.rdb.HGetAll(ctx, nodeKey(name)).Result()
	if err != nil || len(fields) == 0 {
		return errors.New("not found")
	}
	r.rdb.HDel(ctx, ipMapKey, fields["ip"])
	r.rdb.HDel(ctx, macMapKey, fields["mac"])
	r.rdb.Del(ctx, nodeKey(name), hbKey(name), hwKey(name))
	return nil
}

// UpdateHeartbeat refreshes the TTL for the node heartbeat.
func (r *RedisRegistry) UpdateHeartbeat(name string) bool {
	ctx := context.Background()
	if ok, _ := r.rdb.Exists(ctx, nodeKey(name)).Result(); ok == 0 {
		return false
	}
	r.rdb.Set(ctx, hbKey(name), "1", r.ttl)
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
	ctx := context.Background()
	if ok, _ := r.rdb.Exists(ctx, nodeKey(name)).Result(); ok == 0 {
		return false
	}
	buf := make([]byte, len(data))
	copy(buf, data)
	return r.rdb.Set(ctx, hwKey(name), buf, 0).Err() == nil
}

// GetHardwareInfo retrieves stored hardware details.
func (r *RedisRegistry) GetHardwareInfo(name string) ([]byte, bool) {
	ctx := context.Background()
	val, err := r.rdb.Get(ctx, hwKey(name)).Bytes()
	if err != nil {
		return nil, false
	}
	return val, true
}

// ListHardwareInfo returns all stored hardware details keyed by node name.
func (r *RedisRegistry) ListHardwareInfo() map[string][]byte {
	ctx := context.Background()
	keys, err := r.rdb.Keys(ctx, "hardware:*").Result()
	if err != nil {
		return nil
	}
	out := make(map[string][]byte, len(keys))
	for _, k := range keys {
		val, err := r.rdb.Get(ctx, k).Bytes()
		if err == nil {
			out[strings.TrimPrefix(k, "hardware:")] = val
		}
	}
	return out
}

// Close closes the underlying Redis connection.
func (r *RedisRegistry) Close() error { return r.rdb.Close() }
