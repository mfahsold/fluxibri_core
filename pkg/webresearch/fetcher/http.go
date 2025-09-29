// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package fetcher

import (
    "context"
    "errors"
    "fmt"
    "io"
    "net/http"
    "strings"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// HTTPClient captures the subset of http.Client used by HTTPFetcher.
type HTTPClient interface {
    Do(req *http.Request) (*http.Response, error)
}

// HTTPFetcher fetches HTML documents while honouring robots.txt directives.
type HTTPFetcher struct {
    Client           HTTPClient
    Robots           webresearch.RobotsChecker
    UserAgent        string
    AllowRobotsBypass bool
    MaxSize          int64
}

// Fetch implements webresearch.Fetcher.
func (f *HTTPFetcher) Fetch(ctx context.Context, url string) ([]byte, string, webresearch.HTTPMeta, error) {
    if strings.TrimSpace(url) == "" {
        return nil, "", webresearch.HTTPMeta{}, errors.New("httpfetcher: empty url")
    }
    if f.Robots != nil && !f.AllowRobotsBypass {
        allowed, err := f.Robots.Allowed(ctx, url, f.UserAgent)
        if err != nil {
            return nil, "", webresearch.HTTPMeta{}, err
        }
        if !allowed {
            return nil, "", webresearch.HTTPMeta{}, webresearch.ErrDisallowedByRobots{URL: url, UserAgent: f.UserAgent}
        }
        if delay, err := f.Robots.CrawlDelay(ctx, url, f.UserAgent); err == nil && delay > 0 {
            timer := time.NewTimer(delay)
            select {
            case <-ctx.Done():
                timer.Stop()
                return nil, "", webresearch.HTTPMeta{}, ctx.Err()
            case <-timer.C:
            }
        }
    }

    req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
    if err != nil {
        return nil, "", webresearch.HTTPMeta{}, err
    }
    ua := f.UserAgent
    if ua == "" {
        ua = "FluxibriWebResearch/1.0"
    }
    req.Header.Set("User-Agent", ua)
    req.Header.Set("Accept", "text/html,application/xhtml+xml")

    client := f.Client
    if client == nil {
        client = http.DefaultClient
    }
    started := time.Now()
    resp, err := client.Do(req)
    if err != nil {
        return nil, "", webresearch.HTTPMeta{}, err
    }
    defer resp.Body.Close()
    duration := time.Since(started)

    meta := webresearch.HTTPMeta{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Duration: duration}
    if resp.StatusCode >= http.StatusBadRequest {
        return nil, "", meta, fmt.Errorf("httpfetcher: status %d", resp.StatusCode)
    }
    if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "text/html") {
        return nil, "", meta, fmt.Errorf("httpfetcher: unsupported content-type %s", ct)
    }

    maxSize := f.MaxSize
    if maxSize <= 0 {
        maxSize = 2 << 20 // 2 MiB
    }
    body, err := io.ReadAll(io.LimitReader(resp.Body, maxSize))
    if err != nil {
        return nil, "", meta, err
    }
    finalURL := resp.Request.URL.String()
    return body, finalURL, meta, nil
}

var _ webresearch.Fetcher = (*HTTPFetcher)(nil)
