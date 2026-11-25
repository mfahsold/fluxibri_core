// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package metrics

import "github.com/prometheus/client_golang/prometheus"

// LatentSteeringBatch caches metric handles for latent steering observations.
// The zero value is safe and performs no-ops.
type LatentSteeringBatch struct {
	applied    prometheus.Counter
	gain       prometheus.Observer
	confidence map[string]prometheus.Observer
}

// PrepareLatentSteeringBatch prefetches metric handles for the given tier and optional confidence labels.
// It avoids repeated WithLabelValues() lookups in hot paths.
func PrepareLatentSteeringBatch(tier string, confidenceLabels ...string) LatentSteeringBatch {
	var batch LatentSteeringBatch

	if LatentSteeringApplied != nil {
		if counter, err := LatentSteeringApplied.GetMetricWithLabelValues(tier); err == nil {
			batch.applied = counter
		}
	}
	if LatentSteeringGain != nil {
		if observer, err := LatentSteeringGain.GetMetricWithLabelValues(tier); err == nil {
			batch.gain = observer
		}
	}

	if len(confidenceLabels) > 0 && CascadeLatentConfidence != nil {
		batch.confidence = make(map[string]prometheus.Observer, len(confidenceLabels))
		for _, label := range confidenceLabels {
			if label == "" {
				continue
			}
			if observer, err := CascadeLatentConfidence.GetMetricWithLabelValues(label); err == nil {
				batch.confidence[label] = observer
			}
		}
	}

	return batch
}

// IncApplied increments the cached latent steering application counter when available.
func (b LatentSteeringBatch) IncApplied() {
	if b.applied != nil {
		b.applied.Inc()
	}
}

// ObserveGain records the steering gain using the cached histogram when available.
func (b LatentSteeringBatch) ObserveGain(gain float64) {
	if b.gain != nil {
		b.gain.Observe(gain)
	}
}

// ObserveConfidence records confidence or efficiency metrics using the cached observers when available.
func (b LatentSteeringBatch) ObserveConfidence(label string, value float64) {
	if b.confidence == nil {
		return
	}
	if observer, ok := b.confidence[label]; ok {
		observer.Observe(value)
	}
}
