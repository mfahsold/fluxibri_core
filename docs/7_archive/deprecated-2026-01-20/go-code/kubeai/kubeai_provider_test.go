// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelcatalog

import (
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestEntryFromUnstructured(t *testing.T) {
	provider := &KubeAIProvider{}
	u := &unstructured.Unstructured{}
	u.SetName("llmd-micro")
	u.SetNamespace("kubeai-system")
	u.SetCreationTimestamp(metav1.NewTime(time.Unix(1700000000, 0)))
	u.SetLabels(map[string]string{
		"tier":   "micro",
		"device": "cpu",
	})
	u.SetAnnotations(map[string]string{
		"fluxibri.dev/idle-timeout-seconds": "0",
	})
	u.Object = map[string]any{
		"spec": map[string]any{
			"engine": "ollama",
			"url":    "ollama://[Model]:0.5b",
			"features": []any{
				"TextGeneration",
			},
			"minReplicas": int64(1),
		},
		"status": map[string]any{
			"replicas": map[string]any{
				"ready": int64(1),
				"all":   int64(1),
			},
		},
	}

	entry, err := provider.entryFromUnstructured(u)
	if err != nil {
		t.Fatalf("entryFromUnstructured: %v", err)
	}
	if entry.Metadata.PowerMode != "active" {
		t.Fatalf("expected power mode active, got %s", entry.Metadata.PowerMode)
	}
	if entry.Backend != "ollama" {
		t.Fatalf("backend mismatch: %s", entry.Backend)
	}
	if entry.Metadata.ReadyReplicas != 1 {
		t.Fatalf("ready replicas mismatch: %d", entry.Metadata.ReadyReplicas)
	}
}
