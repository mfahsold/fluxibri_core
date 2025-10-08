// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package guestbook

import (
	"testing"

	"github.com/valyala/fasthttp"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestAddEntryRejectsDuplicate(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	store := NewMemoryStore()
	handler := AddEntryHandler(store)

	body := []byte(`{"x":1,"y":2,"content":"hi"}`)

	req := fasthttp.AcquireRequest()
	req.Header.SetMethod("POST")
	req.SetRequestURI("/api/test/entry")
	req.Header.SetContentType("application/json")
	req.SetBody(body)
	var ctx fasthttp.RequestCtx
	ctx.Init(req, nil, nil)
	handler(&ctx)
	testutil.AssertEqual(t, ctx.Response.StatusCode(), fasthttp.StatusCreated, "expected 201 status")

	req2 := fasthttp.AcquireRequest()
	req2.Header.SetMethod("POST")
	req2.SetRequestURI("/api/test/entry")
	req2.Header.SetContentType("application/json")
	req2.SetBody(body)
	var ctx2 fasthttp.RequestCtx
	ctx2.Init(req2, nil, nil)
	handler(&ctx2)
	testutil.AssertEqual(t, ctx2.Response.StatusCode(), fasthttp.StatusConflict, "expected 409 status")
}
