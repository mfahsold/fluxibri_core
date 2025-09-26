// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package redisutil

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/envutil"
	"github.com/redis/go-redis/v9"
)

// EnsureIndex creates the RediSearch schema when it is missing.
// The index stores a TEXT field "text" and a VECTOR field "content" for
// HNSW-based similarity search.
const embedDim = 384

type cmdAble interface {
	Do(context.Context, ...interface{}) *redis.Cmd
}

func EnsureIndex(ctx context.Context, rdb cmdAble, name string) error {
	res := rdb.Do(ctx, "FT._LIST")
	if res.Err() != nil {
		return fmt.Errorf("list indexes: %w", res.Err())
	}
	list, err := res.Slice()
	if err != nil {
		return fmt.Errorf("index slice: %w", err)
	}
	for _, v := range list {
		if name == fmt.Sprint(v) {
			return nil
		}
	}
	dim := strconv.Itoa(embedDim)
	metric := strings.ToUpper(envutil.Get("RS_DISTANCE_METRIC", "COSINE"))
	initial := strconv.Itoa(envutil.Int("RS_INITIAL_CAP", 1000))
	m := strconv.Itoa(envutil.Int("RS_HNSW_M", 16))
	ef := strconv.Itoa(envutil.Int("RS_EF_CONSTRUCTION", 200))
	create := rdb.Do(ctx, "FT.CREATE", name,
		"ON", "HASH", "PREFIX", "1", "doc:",
		"SCHEMA",
		"text", "TEXT",
		"content", "VECTOR", "HNSW", "12",
		"TYPE", "FLOAT32", "DIM", dim,
		"DISTANCE_METRIC", metric,
		"INITIAL_CAP", initial,
		"M", m,
		"EF_CONSTRUCTION", ef)
	if err := create.Err(); err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	return nil
}

// InfoToMap converts the result of `FT.INFO` into a map regardless of whether
// Redis responds with RESP2 (slice) or RESP3 (map) encoding.
func InfoToMap(v any) (map[string]any, error) {
	out, err := toMapVal(v)
	if err != nil {
		return nil, err
	}
	m, ok := out.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("unexpected type %T", v)
	}
	for k, v := range m {
		if strings.Contains(k, " ") {
			nk := strings.ReplaceAll(k, " ", "_")
			if _, exists := m[nk]; !exists {
				m[nk] = v
			}
		}
	}
	return m, nil
}

// toMapVal recursively converts nested RESP structures into Go values.
// Lists of alternating keys and values become maps while all other lists remain
// slices. Maps are converted to map[string]any when possible.
func toMapVal(v any) (any, error) {
	switch val := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(val))
		for k, v := range val {
			conv, err := toMapVal(v)
			if err != nil {
				return nil, err
			}
			m[k] = conv
		}
		return m, nil
	case map[any]any:
		m := make(map[string]any, len(val))
		for k, v := range val {
			ks, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("non-string key %T", k)
			}
			conv, err := toMapVal(v)
			if err != nil {
				return nil, err
			}
			m[ks] = conv
		}
		return m, nil
	case []any:
		if len(val)%2 == 0 {
			asMap := true
			for i := 0; i < len(val); i += 2 {
				if _, ok := val[i].(string); !ok {
					asMap = false
					break
				}
			}
			if asMap {
				m := make(map[string]any, len(val)/2)
				for i := 0; i+1 < len(val); i += 2 {
					conv, err := toMapVal(val[i+1])
					if err != nil {
						return nil, err
					}
					m[val[i].(string)] = conv
				}
				return m, nil
			}
		}
		s := make([]any, len(val))
		for i, e := range val {
			conv, err := toMapVal(e)
			if err != nil {
				return nil, err
			}
			s[i] = conv
		}
		return s, nil
	default:
		return val, nil
	}
}
