// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package apifetcher

import (
	"context"
	"io"
	"net/http"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/mfahsold/fluxibri_core/pkg/apifetcher/cache"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// Service implements the APIFetcher gRPC interface. It performs simple
// HTTP requests on behalf of workers so outbound traffic is centralized.
type Service struct {
	pb.UnimplementedAPIFetcherServer
	client *http.Client
	cache  cache.Store
	ttl    time.Duration
}

// NewService creates an APIFetcher with a shared HTTP client.
func NewService() *Service { return NewServiceWithCache(nil, 0) }

// NewServiceWithCache creates an APIFetcher that optionally caches responses.
func NewServiceWithCache(c cache.Store, ttl time.Duration) *Service {
	return &Service{client: &http.Client{Timeout: 15 * time.Second}, cache: c, ttl: ttl}
}

// Fetch performs an HTTP request and returns the response body and status code.
func (s *Service) Fetch(ctx context.Context, req *pb.APICallRequest) (*pb.APICallResponse, error) {
	method := req.GetMethod()
	if method == "" {
		method = http.MethodGet
	}
	key := method + ":" + req.GetUrl()
	if s.cache != nil && s.ttl > 0 {
		if data, err := s.cache.Get(ctx, key); err == nil {
			var cached pb.APICallResponse
			if err := proto.Unmarshal(data, &cached); err == nil {
				return &cached, nil
			}
		}
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, req.GetUrl(), nil)
	if err != nil {
		return nil, err
	}
	for k, v := range req.GetHeaders() {
		httpReq.Header.Set(k, v)
	}
	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	res := &pb.APICallResponse{Status: int32(resp.StatusCode), Body: data}
	if s.cache != nil && s.ttl > 0 {
		if enc, err := proto.Marshal(res); err == nil {
			_ = s.cache.Set(ctx, key, enc, s.ttl)
		}
	}
	return res, nil
}
