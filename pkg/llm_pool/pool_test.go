// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_pool

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestRoundRobin(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Round Robin Pool")
	p := New([]llm_service.Service{NewDummy(), NewDummy()})
	logger.Metric("pool_size", 2, "services")
	logger.SectionEnd("Create Round Robin Pool")

	logger.SectionStart("Test Round Robin Rotation")
	first := p.Next()
	second := p.Next()
	testutil.AssertTrue(t, first != second, "services should rotate in round robin fashion")
	logger.Success("Round robin rotation working correctly")
	logger.SectionEnd("Test Round Robin Rotation")
}

func TestSkipUnhealthyService(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Pool with Health Check")
	a := NewDummy()
	b := NewDummy()
	c := NewDummy()
	unhealthy := map[llm_service.Service]bool{b: true}
	p := New([]llm_service.Service{a, b, c}, WithHealthCheck(func(s llm_service.Service) bool {
		return !unhealthy[s]
	}))
	logger.Metric("total_services", 3, "services")
	logger.Metric("unhealthy_services", 1, "services")
	logger.SectionEnd("Create Pool with Health Check")

	logger.SectionStart("Test First Service Selection")
	first := p.Next()
	testutil.AssertEqual(t, first, a, "first service should be healthy service a")
	logger.SectionEnd("Test First Service Selection")

	logger.SectionStart("Test Second Service Selection")
	second := p.Next()
	testutil.AssertEqual(t, second, c, "second service should skip unhealthy b and select c")
	logger.SectionEnd("Test Second Service Selection")

	logger.SectionStart("Test Rotation Back to First")
	third := p.Next()
	testutil.AssertEqual(t, third, a, "third service should rotate back to a")
	logger.Success("Pool correctly skips unhealthy services")
	logger.SectionEnd("Test Rotation Back to First")
}

func TestAllUnhealthy(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Pool with All Unhealthy Services")
	a := NewDummy()
	b := NewDummy()
	unhealthy := map[llm_service.Service]bool{a: true, b: true}
	p := New([]llm_service.Service{a, b}, WithHealthCheck(func(s llm_service.Service) bool {
		return !unhealthy[s]
	}))
	logger.Metric("total_services", 2, "services")
	logger.Metric("unhealthy_services", 2, "services")
	logger.SectionEnd("Create Pool with All Unhealthy Services")

	logger.SectionStart("Test Next Returns Nil for All Unhealthy")
	svc := p.Next()
	testutil.AssertEqual(t, svc, nil, "next should return nil when all services are unhealthy")
	logger.Success("Pool correctly returns nil for all unhealthy services")
	logger.SectionEnd("Test Next Returns Nil for All Unhealthy")
}
