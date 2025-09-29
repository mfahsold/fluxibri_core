// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package robots

import (
    "context"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/stretchr/testify/require"
)

func TestCheckerAllowed(t *testing.T) {
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        _, _ = w.Write([]byte("User-agent: *\nDisallow: /blocked\nCrawl-delay: 2"))
    }))
    t.Cleanup(srv.Close)

    checker := &Checker{Client: srv.Client(), TTL: time.Minute}
    allowed, err := checker.Allowed(context.Background(), srv.URL+"/path", "mybot")
    require.NoError(t, err)
    require.True(t, allowed)

    allowed, err = checker.Allowed(context.Background(), srv.URL+"/blocked/page", "mybot")
    require.NoError(t, err)
    require.False(t, allowed)

    delay, err := checker.CrawlDelay(context.Background(), srv.URL+"/blocked/page", "mybot")
    require.NoError(t, err)
    require.Equal(t, 2*time.Second, delay)
}
