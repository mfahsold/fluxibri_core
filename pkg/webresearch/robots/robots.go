// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package robots

import (
    "context"
    "fmt"
    "io"
    "net/http"
    urlpkg "net/url"
    "strings"
    "sync"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
    "github.com/temoto/robotstxt"
)

// HTTPClient captures the subset of http.Client needed for robots fetching.
type HTTPClient interface {
    Do(req *http.Request) (*http.Response, error)
}

// Checker fetches and caches robots.txt files with a simple TTL-based strategy.
type Checker struct {
    Client HTTPClient
    TTL    time.Duration

    mu    sync.Mutex
    cache map[string]cacheEntry
}

type cacheEntry struct {
    data    *robotstxt.RobotsData
    expires time.Time
}

// Allowed implements webresearch.RobotsChecker.
func (c *Checker) Allowed(ctx context.Context, rawURL, userAgent string) (bool, error) {
    data, err := c.get(ctx, rawURL)
    if err != nil || data == nil {
        // Fail open on fetch errors to avoid blocking the pipeline.
        return true, err
    }
    agent := userAgent
    if strings.TrimSpace(agent) == "" {
        agent = "*"
    }
    group := data.FindGroup(agent)
    if group == nil {
        group = data.FindGroup("*")
    }
    if group == nil {
        return true, nil
    }
    return group.Test(rawURL), nil
}

// CrawlDelay implements webresearch.RobotsChecker.
func (c *Checker) CrawlDelay(ctx context.Context, rawURL, userAgent string) (time.Duration, error) {
    data, err := c.get(ctx, rawURL)
    if err != nil || data == nil {
        return 0, err
    }
    agent := userAgent
    if strings.TrimSpace(agent) == "" {
        agent = "*"
    }
    group := data.FindGroup(agent)
    if group == nil {
        group = data.FindGroup("*")
    }
    if group == nil || group.CrawlDelay == nil {
        return 0, nil
    }
    return time.Duration(*group.CrawlDelay) * time.Second, nil
}

func (c *Checker) get(ctx context.Context, rawURL string) (*robotstxt.RobotsData, error) {
    host, scheme, err := hostAndScheme(rawURL)
    if err != nil {
        return nil, err
    }
    c.mu.Lock()
    if c.cache == nil {
        c.cache = map[string]cacheEntry{}
    }
    entry, ok := c.cache[host]
    if ok && entry.expires.After(time.Now()) {
        data := entry.data
        c.mu.Unlock()
        return data, nil
    }
    c.mu.Unlock()

    robotsURL := fmt.Sprintf("%s://%s/robots.txt", scheme, host)
    req, err := http.NewRequestWithContext(ctx, http.MethodGet, robotsURL, nil)
    if err != nil {
        return nil, err
    }
    client := c.Client
    if client == nil {
        client = http.DefaultClient
    }
    resp, err := client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // cap at 1 MiB
    if err != nil {
        return nil, err
    }
    data, err := robotstxt.FromStatusAndBytes(resp.StatusCode, body)
    if err != nil {
        return nil, err
    }
    ttl := c.TTL
    if ttl <= 0 {
        ttl = 10 * time.Minute
    }
    c.mu.Lock()
    c.cache[host] = cacheEntry{data: data, expires: time.Now().Add(ttl)}
    c.mu.Unlock()
    return data, nil
}

func hostAndScheme(rawURL string) (host, scheme string, err error) {
    parsed, err := urlpkg.Parse(rawURL)
    if err != nil {
        return "", "", err
    }
    if parsed.Host == "" {
        return "", "", fmt.Errorf("robots: missing host in %q", rawURL)
    }
    scheme = parsed.Scheme
    if scheme == "" {
        scheme = "https"
    }
    return parsed.Host, scheme, nil
}

var _ webresearch.RobotsChecker = (*Checker)(nil)
