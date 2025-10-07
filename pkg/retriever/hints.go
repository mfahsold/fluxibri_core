// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"context"
	"strings"

	"google.golang.org/grpc/metadata"
)

type warpHintKey struct{}

func contextWithWarpHints(ctx context.Context, hints map[string]string) context.Context {
	if len(hints) == 0 {
		return ctx
	}
	copied := make(map[string]string, len(hints))
	for k, v := range hints {
		copied[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return context.WithValue(ctx, warpHintKey{}, copied)
}

func warpHintsFromContext(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	if hints, ok := ctx.Value(warpHintKey{}).(map[string]string); ok {
		return hints
	}
	return nil
}

var supportedWarpHintKeys = map[string]struct{}{
	"warp-probe-scale":          {},
	"warp-candidate-multiplier": {},
	"warp-probe-min":            {},
	"warp-probe-max":            {},
}

func extractWarpHintMetadata(md metadata.MD) map[string]string {
	if md == nil {
		return nil
	}
	out := make(map[string]string)
	for key := range supportedWarpHintKeys {
		if values := md.Get(key); len(values) > 0 {
			out[key] = values[0]
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
