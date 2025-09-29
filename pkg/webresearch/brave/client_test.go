// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package brave

import (
    "context"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
    "github.com/stretchr/testify/require"
)

func TestClientSearch(t *testing.T) {
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        require.Equal(t, "BearerKey", r.Header.Get("X-Subscription-Token"))
        require.Equal(t, "de", r.URL.Query().Get("search_lang"))
        w.Header().Set("Content-Type", "application/json")
        _, _ = w.Write([]byte(`{"web":{"results":[{"url":"https://example.com","title":"Example","description":"demo","source":"example","page_age":{"published":"2025-01-02T03:04:05Z"}}]}}`))
    }))
    t.Cleanup(srv.Close)

    client := &Client{
        APIKey:     "BearerKey",
        BaseURL:    srv.URL,
        HTTPClient: srv.Client(),
    }
    res, err := client.Search(context.Background(), "fluxibri", webresearch.SearchOpts{Lang: "de"})
    require.NoError(t, err)
    require.Len(t, res, 1)
    require.Equal(t, "https://example.com", res[0].URL)
    require.NotNil(t, res[0].PublishedAt)
    require.True(t, res[0].PublishedAt.Equal(time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)))
}

func TestClientSearchMissingKey(t *testing.T) {
    client := &Client{}
    _, err := client.Search(context.Background(), "fluxibri", webresearch.SearchOpts{})
    require.Error(t, err)
}
