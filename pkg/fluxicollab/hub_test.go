// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package fluxicollab

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestHubBroadcast(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Hub and Subscribers")
	h := NewHub()
	c1, cancel1 := h.Subscribe("a")
	c2, _ := h.Subscribe("b")
	subscribers := h.Subscribers()
	testutil.AssertEqual(t, subscribers, 2, "should have 2 subscribers initially")
	logger.SectionEnd("Create Hub and Subscribers")

	logger.SectionStart("Test Broadcast to All Subscribers")
	h.Broadcast("hi")
	msg1 := <-c1
	testutil.AssertEqual(t, msg1, "hi", "first subscriber should receive broadcast message")
	msg2 := <-c2
	testutil.AssertEqual(t, msg2, "hi", "second subscriber should receive broadcast message")
	logger.SectionEnd("Test Broadcast to All Subscribers")

	logger.SectionStart("Test Subscriber Cancellation")
	cancel1()
	subscribers = h.Subscribers()
	testutil.AssertEqual(t, subscribers, 1, "should have 1 subscriber after cancellation")
	logger.SectionEnd("Test Subscriber Cancellation")

	logger.SectionStart("Test Broadcast After Cancellation")
	h.Broadcast("bye")
	msg2 = <-c2
	testutil.AssertEqual(t, msg2, "bye", "remaining subscriber should receive broadcast message")
	logger.Success("Hub broadcasting and subscription management working correctly")
	logger.SectionEnd("Test Broadcast After Cancellation")
}
