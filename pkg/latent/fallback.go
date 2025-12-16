package latent

import (
	"fmt"
	"strings"

	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// FallbackSummary captures fallback telemetry for retrieval results that flow
// into latent panels.
type FallbackSummary struct {
	Used   bool
	Detail string
}

// FallbackSummaryFromEnergy derives fallback metadata from a retrieval energy
// hint. When no fallback was triggered the zero-value summary is returned.
func FallbackSummaryFromEnergy(energy *orchestratorpb.EnergyHint) FallbackSummary {
	if energy == nil || !energy.GetFallbackUsed() {
		return FallbackSummary{}
	}

	if traces := energy.GetFallbacks(); len(traces) > 0 {
		parts := make([]string, 0, len(traces))
		for _, trace := range traces {
			if trace == nil {
				continue
			}
			from := strings.TrimSpace(trace.GetFromBackend())
			to := strings.TrimSpace(trace.GetToBackend())
			reason := strings.TrimSpace(trace.GetReason())
			if reason == "" {
				reason = "unspecified"
			}
			parts = append(parts, fmt.Sprintf("%s->%s:%s", from, to, reason))
		}
		return FallbackSummary{Used: true, Detail: strings.Join(parts, "; ")}
	}

	return FallbackSummary{Used: true, Detail: strings.TrimSpace(energy.GetDetail())}
}
