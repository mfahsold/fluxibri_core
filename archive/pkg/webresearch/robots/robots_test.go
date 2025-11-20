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

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/stretchr/testify/require"
)

func TestCheckerAllowed(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test HTTP Server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /blocked\nCrawl-delay: 2"))
	}))
	t.Cleanup(srv.Close)
	logger.SectionEnd("Setup Test HTTP Server")

	logger.SectionStart("Create Robots Checker")
	checker := &Checker{Client: srv.Client(), TTL: time.Minute}
	logger.SectionEnd("Create Robots Checker")

	logger.SectionStart("Test Allowed Path")
	allowed, err := checker.Allowed(context.Background(), srv.URL+"/path", "mybot")
	require.NoError(t, err)
	require.True(t, allowed)
	logger.Success("Path correctly allowed by robots.txt")
	logger.SectionEnd("Test Allowed Path")

	logger.SectionStart("Test Blocked Path")
	allowed, err = checker.Allowed(context.Background(), srv.URL+"/blocked/page", "mybot")
	require.NoError(t, err)
	require.False(t, allowed)
	logger.Success("Path correctly blocked by robots.txt")
	logger.SectionEnd("Test Blocked Path")

	logger.SectionStart("Test Crawl Delay")
	delay, err := checker.CrawlDelay(context.Background(), srv.URL+"/blocked/page", "mybot")
	require.NoError(t, err)
	require.Equal(t, 2*time.Second, delay)
	logger.Metric("crawl_delay", delay, "duration")
	logger.Success("Crawl delay correctly parsed from robots.txt")
	logger.SectionEnd("Test Crawl Delay")
}
