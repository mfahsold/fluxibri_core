// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
)

var (
	listenAddr string
	embedDim   int
)

type embedRequest struct {
	Text string `json:"text"`
}

type embedResponse struct {
	Vector []float32 `json:"vector"`
}

func init() {
	flag.StringVar(&listenAddr, "addr", envOr("PHI_MINI_LISTEN_ADDR", ":8123"), "listen address, e.g. :8123")
	defaultDim := 512
	if v := envOr("PHI_MINI_EMBED_DIM", ""); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			defaultDim = parsed
		}
	}
	flag.IntVar(&embedDim, "dim", defaultDim, "embedding dimension")
}

func main() {
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("/embed", handleEmbed)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	server := &http.Server{
		Addr:    listenAddr,
		Handler: mux,
	}
	log.Printf("phi-mini embedding stub listening on %s (dim=%d)", listenAddr, embedDim)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("listen: %v", err)
	}
}

func handleEmbed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req embedRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid payload: %v", err), http.StatusBadRequest)
		return
	}
	vec := make([]float32, embedDim)
	tokens := tokenize(req.Text)
	for i, tok := range tokens {
		h := fnv.New64a()
		_, _ = h.Write([]byte(tok))
		hash := h.Sum64()
		idx := int(hash % uint64(embedDim))
		sign := float32(1)
		if hash&1 == 0 {
			sign = -1
		}
		weight := 1 + math.Log1p(float64(len(tok)))
		vec[idx] += sign * float32(weight)

		// smear across neighbours based on token position for extra variance
		idx2 := int((hash >> 7) % uint64(embedDim))
		if idx2 != idx {
			vec[idx2] += sign * float32(weight) * 0.5
		}
		// incorporate position to diversify repeated tokens
		mix := hash ^ uint64(i+1)
		idx3 := int(mix % uint64(embedDim))
		if idx3 != idx && idx3 != idx2 {
			vec[idx3] += float32((int(mix>>10)&0xff)+1) * 0.01
		}
	}
	normalize(vec)
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(embedResponse{Vector: vec}); err != nil {
		http.Error(w, fmt.Sprintf("encode response: %v", err), http.StatusInternalServerError)
		return
	}
}

func tokenize(s string) []string {
	fields := strings.Fields(strings.ToLower(s))
	if len(fields) > 0 {
		return fields
	}
	return []string{""}
}

func normalize(vec []float32) {
	var sum float64
	for _, v := range vec {
		sum += float64(v * v)
	}
	if sum == 0 {
		vec[0] = 1
		return
	}
	inv := float32(1 / math.Sqrt(sum))
	for i := range vec {
		vec[i] *= inv
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
