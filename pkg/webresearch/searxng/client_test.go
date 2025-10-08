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
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestClientSearch(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testutil.AssertEqual(t, "1", r.URL.Query().Get("safesearch"), "safesearch parameter")
		_, _ = w.Write([]byte(`{"results":[{"url":"https://example.org","title":"Foo","content":"Bar","engine":"searx","published":"2025-02-03T04:05:06Z"}]}`))
	}))
	t.Cleanup(srv.Close)
	logger.Success("Test server configured")
	logger.SectionEnd("Setup test server")

	logger.SectionStart("Execute search request")
	client := &Client{Endpoint: srv.URL, HTTP: srv.Client()}
	res, err := client.Search(context.Background(), "fluxibri", webresearch.SearchOpts{})
	testutil.AssertNoError(t, err, "search request")
	testutil.AssertEqual(t, 1, len(res), "result count")
	testutil.AssertEqual(t, "https://example.org", res[0].URL, "result URL")
	testutil.AssertNotNil(t, res[0].PublishedAt, "published timestamp")
	testutil.AssertTrue(t, res[0].PublishedAt.Equal(time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)), "published date matches")
	logger.Metric("results_returned", len(res), "count")
	logger.Success("Search results validated")
	logger.SectionEnd("Execute search request")
}

func TestClientSearchMissingEndpoint(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test missing endpoint error")
	client := &Client{}
	_, err := client.Search(context.Background(), "q", webresearch.SearchOpts{})
	testutil.AssertError(t, err, "missing endpoint should cause error")
	logger.Success("Error handling validated")
	logger.SectionEnd("Test missing endpoint error")
}
