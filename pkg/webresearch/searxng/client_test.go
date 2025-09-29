// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package searxng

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
        require.Equal(t, "1", r.URL.Query().Get("safesearch"))
        _, _ = w.Write([]byte(`{"results":[{"url":"https://example.org","title":"Foo","content":"Bar","engine":"searx","published":"2025-02-03T04:05:06Z"}]}`))
    }))
    t.Cleanup(srv.Close)

    client := &Client{Endpoint: srv.URL, HTTP: srv.Client()}
    res, err := client.Search(context.Background(), "fluxibri", webresearch.SearchOpts{})
    require.NoError(t, err)
    require.Len(t, res, 1)
    require.Equal(t, "https://example.org", res[0].URL)
    require.NotNil(t, res[0].PublishedAt)
    require.True(t, res[0].PublishedAt.Equal(time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)))
}

func TestClientSearchMissingEndpoint(t *testing.T) {
    client := &Client{}
    _, err := client.Search(context.Background(), "q", webresearch.SearchOpts{})
    require.Error(t, err)
}
