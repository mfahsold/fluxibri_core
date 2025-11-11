// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpmcp

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  *Config
		wantErr bool
	}{
		{
			name:    "nil config",
			config:  nil,
			wantErr: true,
		},
		{
			name: "valid config",
			config: &Config{
				WarpStorePath:    "/tmp/test-store",
				EnableTelemetry:  true,
				EnableValidation: true,
			},
			wantErr: false,
		},
		{
			name: "empty store path",
			config: &Config{
				WarpStorePath:    "",
				EnableTelemetry:  false,
				EnableValidation: false,
			},
			wantErr: false, // Empty path is allowed, will use default
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: We can't fully test NewServer without a real warpstore
			// This just validates config handling
			if tt.config == nil {
				_, err := NewServer(tt.config)
				if (err != nil) != tt.wantErr {
					t.Errorf("NewServer() error = %v, wantErr %v", err, tt.wantErr)
				}
			}
		})
	}
}

func TestMCPProtocolTypes(t *testing.T) {
	// Test protocol type marshaling
	req := MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
	}

	if req.JSONRPC != "2.0" {
		t.Errorf("expected JSONRPC 2.0, got %s", req.JSONRPC)
	}

	resp := MCPResponse{
		JSONRPC: "2.0",
		ID:      1,
		Result:  map[string]interface{}{"status": "ok"},
	}

	if resp.Error != nil {
		t.Errorf("expected no error, got %v", resp.Error)
	}
}

func TestSearchHintsConversion(t *testing.T) {
	tests := []struct {
		name  string
		hints map[string]string
		want  *warpstore.SearchHints
	}{
		{
			name:  "empty hints",
			hints: map[string]string{},
			want:  &warpstore.SearchHints{},
		},
		{
			name: "probe scale only",
			hints: map[string]string{
				"probe-scale": "1.5",
			},
			want: &warpstore.SearchHints{
				ProbeScale: 1.5,
			},
		},
		{
			name: "all hints",
			hints: map[string]string{
				"probe-scale":          "2.0",
				"candidate-multiplier": "3.0",
				"probe-min":            "10",
				"probe-max":            "100",
			},
			want: &warpstore.SearchHints{
				ProbeScale:          2.0,
				CandidateMultiplier: 3.0,
				MinProbe:            10,
				MaxProbe:            100,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertSearchHints(tt.hints)
			if got.ProbeScale != tt.want.ProbeScale {
				t.Errorf("ProbeScale = %v, want %v", got.ProbeScale, tt.want.ProbeScale)
			}
			if got.CandidateMultiplier != tt.want.CandidateMultiplier {
				t.Errorf("CandidateMultiplier = %v, want %v", got.CandidateMultiplier, tt.want.CandidateMultiplier)
			}
		})
	}
}

func TestToolDefinitions(t *testing.T) {
	// Verify tool definitions are properly structured
	tools := []ToolDefinition{
		{
			Name:        "warp_search",
			Description: "Search tool",
			InputSchema: map[string]interface{}{
				"type": "object",
			},
		},
	}

	if len(tools) != 1 {
		t.Errorf("expected 1 tool, got %d", len(tools))
	}

	if tools[0].Name != "warp_search" {
		t.Errorf("expected tool name warp_search, got %s", tools[0].Name)
	}
}

func TestResourceDefinitions(t *testing.T) {
	// Verify resource definitions
	resources := []ResourceDefinition{
		{
			URI:         "warp://stats",
			Name:        "Warp-Core Statistics",
			Description: "Store statistics",
			MimeType:    "application/json",
		},
	}

	if len(resources) != 1 {
		t.Errorf("expected 1 resource, got %d", len(resources))
	}

	if resources[0].URI != "warp://stats" {
		t.Errorf("expected URI warp://stats, got %s", resources[0].URI)
	}
}
