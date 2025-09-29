// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package fetcher

import (
    "context"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
    "github.com/stretchr/testify/require"
)

type robotsStub struct{
    allowed bool
    delay time.Duration
    err error
}

func (r robotsStub) Allowed(context.Context, string, string) (bool, error) { return r.allowed, r.err }
func (r robotsStub) CrawlDelay(context.Context, string, string) (time.Duration, error) { return r.delay, nil }

func TestHTTPFetcherFetch(t *testing.T) {
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "text/html")
        _, _ = w.Write([]byte("<html><body>Hello</body></html>"))
    }))
    t.Cleanup(srv.Close)

    f := &HTTPFetcher{Client: srv.Client(), Robots: robotsStub{allowed: true}, UserAgent: "FluxiBot"}
    body, finalURL, meta, err := f.Fetch(context.Background(), srv.URL,)
    require.NoError(t, err)
    require.Contains(t, string(body), "Hello")
    require.Equal(t, srv.URL+"/", finalURL)
    require.Equal(t, http.StatusOK, meta.StatusCode)
}

func TestHTTPFetcherRobotsDenied(t *testing.T) {
    f := &HTTPFetcher{Robots: robotsStub{allowed: false}}
    _, _, _, err := f.Fetch(context.Background(), "https://example.com",)
    require.Error(t, err)
    require.IsType(t, webresearch.ErrDisallowedByRobots{}, err)
}
