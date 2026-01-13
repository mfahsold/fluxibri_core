// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build integration && latentreasoner

package latentreasoner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type promptCase struct {
	Name    string `json:"name"`
	Prompt  string `json:"prompt"`
	Mode    string `json:"mode"`
	Steps   int32  `json:"steps"`
	Comment string `json:"comment,omitempty"`
}

type evaluationRecord struct {
	Name       string    `json:"name"`
	Prompt     string    `json:"prompt"`
	Mode       string    `json:"mode"`
	Steps      int32     `json:"steps"`
	Answer     string    `json:"answer"`
	Confidence float32   `json:"confidence"`
	TraceLen   int       `json:"trace_len"`
	Evidence   string    `json:"evidence_note"`
	DurationMS int64     `json:"duration_ms"`
	Timestamp  time.Time `json:"timestamp"`
}

func TestLatentReasonerQuality(t *testing.T) {
	server, client := Start(t)
	t.Logf("latent reasoner test server listening on %s", server.Addr())

	prompts := []promptCase{
		{
			Name:   "Atmospheric Scattering",
			Prompt: "Write a detailed explanation of why the sky appears blue during the day but turns red/orange at sunset. Include the scientific principles involved (like Rayleigh scattering) but explain it in a way a 12-year-old could understand. Also mention why this doesn't happen on the Moon.",
			Mode:   "steer",
			Steps:  8,
		},
		{
			Name:   "Migration Project Plan",
			Prompt: "We need a 6-week project plan to migrate a mid-sized company's infrastructure from on-premise VMware hosts to AWS. Include major milestones, risk mitigation notes, and key stakeholders who must stay informed.",
			Mode:   "auto",
			Steps:  6,
		},
		{
			Name:   "Multi-Step Math Challenge",
			Prompt: "Solve this multi-step problem: A factory produces widgets in three stages. Stage A increases quantity by 40%, Stage B removes 15% of defective widgets, and Stage C packages the remaining widgets into boxes of 12 with 8 spare. If the factory starts with 500 raw units, how many full boxes are shipped and how many individual widgets remain?",
			Mode:   "steer",
			Steps:  4,
		},
		{
			Name:   "Golang Concurrency Review",
			Prompt: "Review the following Go function for potential concurrency issues and suggest improvements: func process(items []Task) { for _, item := range items { go item.Run() } }",
			Mode:   "auto",
			Steps:  5,
		},
		{
			Name:   "Startup Strategy Brief",
			Prompt: "You're advising a startup building an AI-assisted note-taking app for remote teams. Provide a strategic brief covering core differentiators, go-to-market plan, and the top three metrics the founding team should track in the first 6 months.",
			Mode:   "coconut",
			Steps:  7,
		},
	}

	records := make([]evaluationRecord, 0, len(prompts))

	for _, tc := range prompts {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			start := time.Now()
			resp, err := client.Reason(ctx, &latentpb.LatentRequest{
				SessionId: "latent-eval",
				TaskId:    tc.Name,
				Text:      tc.Prompt,
				MaxSteps:  tc.Steps,
				Mode:      tc.Mode,
			})
			duration := time.Since(start)
			testutil.AssertNoError(t, err, "call latent reasoner")

			t.Logf("[%s] mode=%s steps=%d took=%s confidence=%.2f trace=%d",
				tc.Name, tc.Mode, tc.Steps, duration, resp.GetConfidence(), len(resp.GetTrace()))
			t.Logf("[%s] evidence=%s", tc.Name, resp.GetEvidenceNote())
			t.Logf("[%s] answer=%s", tc.Name, resp.GetFinalAnswer())

			records = append(records, evaluationRecord{
				Name:       tc.Name,
				Prompt:     tc.Prompt,
				Mode:       tc.Mode,
				Steps:      tc.Steps,
				Answer:     resp.GetFinalAnswer(),
				Confidence: resp.GetConfidence(),
				TraceLen:   len(resp.GetTrace()),
				Evidence:   resp.GetEvidenceNote(),
				DurationMS: duration.Milliseconds(),
				Timestamp:  time.Now().UTC(),
			})
		})
	}

	writeResults(t, records)
}

func writeResults(t *testing.T, records []evaluationRecord) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "latent_reasoner_quality.json")
	f, err := os.Create(path)
	testutil.AssertNoError(t, err, "create results file")
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	testutil.AssertNoError(t, enc.Encode(records), "encode results")

	t.Logf("latent reasoner quality log written to %s", path)
}
