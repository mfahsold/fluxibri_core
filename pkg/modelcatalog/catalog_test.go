// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelcatalog
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelcatalog

import (
    "context"
    "testing"
    "time"
)

type fakeProvider struct {
    name    string
    entries []Entry
    err     error
    calls   int
}

func (f *fakeProvider) Name() string { return f.name }

func (f *fakeProvider) List(context.Context) ([]Entry, error) {
    f.calls++
    return append([]Entry(nil), f.entries...), f.err
}

func TestCatalogCachesByTTL(t *testing.T) {
    prov := &fakeProvider{name: "one", entries: []Entry{{ID: "llmd-micro"}}}
    catalog := New([]Provider{prov}, 2*time.Second)

    ctx := context.Background()
    if _, err := catalog.List(ctx); err != nil {
        t.Fatalf("first list: %v", err)
    }
    if prov.calls != 1 {
        t.Fatalf("expected 1 call, got %d", prov.calls)
    }
    if _, err := catalog.List(ctx); err != nil {
        t.Fatalf("second list: %v", err)
    }
    if prov.calls != 1 {
        t.Fatalf("cache miss unexpectedly triggered provider (calls=%d)", prov.calls)
    }

    time.Sleep(2100 * time.Millisecond)
    if _, err := catalog.List(ctx); err != nil {
        t.Fatalf("third list: %v", err)
    }
    if prov.calls != 2 {
        t.Fatalf("expected refresh call, got %d", prov.calls)
    }
}

func TestCatalogPrefersFirstProvider(t *testing.T) {
    prov1 := &fakeProvider{name: "kubeai", entries: []Entry{{ID: "llmd-small", Backend: "kubeai"}}}
    prov2 := &fakeProvider{name: "static", entries: []Entry{{ID: "llmd-small", Backend: "static"}}}
    catalog := New([]Provider{prov1, prov2}, time.Second)

    entries, err := catalog.List(context.Background())
    if err != nil {
        t.Fatalf("list: %v", err)
    }
    if len(entries) != 1 {
        t.Fatalf("expected 1 entry, got %d", len(entries))
    }
    if entries[0].Backend != "kubeai" {
        t.Fatalf("expected first provider to win, got backend=%s", entries[0].Backend)
    }
}

func TestEntryAsOpenAIModel(t *testing.T) {
    entry := Entry{
        ID:           "llmd-test",
        Tier:         "micro",
        Type:         "chat",
        Backend:      "ollama",
        BackendModel: "qwen2.5:0.5b",
        OwnedBy:      "fluxibri",
        Capabilities: []string{"chat"},
        EnergyCost:   "low",
        Metadata: Metadata{
            PowerMode:          "active",
            IdleTimeoutSeconds: 0,
            ReadyReplicas:      1,
            TotalReplicas:      1,
            Namespace:          "kubeai-system",
            Source:             "unit-test",
        },
    }

    model := entry.AsOpenAIModel(time.Unix(1700000000, 0))
    if got := model["backend"].(string); got != "ollama" {
        t.Fatalf("backend mismatch: %s", got)
    }
    metadata := model["metadata"].(map[string]any)
    if metadata["power_mode"] != "active" {
        t.Fatalf("power mode mismatch: %v", metadata["power_mode"])
    }
    if metadata["ready_replicas"].(int64) != 1 {
        t.Fatalf("ready replicas mismatch: %v", metadata["ready_replicas"])
    }
}
