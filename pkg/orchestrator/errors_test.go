package orchestrator

import (
	"errors"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/llmd"
)

func TestMapLLMDError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		input         error
		wantSubstring string
		wantStatus    int
	}{
		{
			name:          "rate limited maps with guidance",
			input:         &llmd.HTTPError{StatusCode: 429, Status: "429 Too Many Requests"},
			wantSubstring: "rate limited",
			wantStatus:    429,
		},
		{
			name:          "bad request remains fatal",
			input:         &llmd.HTTPError{StatusCode: 400, Status: "400 Bad Request"},
			wantSubstring: "invalid request",
			wantStatus:    400,
		},
		{
			name:          "non HTTP error wrapped generically",
			input:         errors.New("io timeout"),
			wantSubstring: "llm-d error",
			wantStatus:    0,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mapped := MapLLMDError(tt.input)
			if mapped == nil {
				t.Fatalf("MapLLMDError returned nil")
			}
			if !strings.Contains(strings.ToLower(mapped.Error()), tt.wantSubstring) {
				t.Fatalf("expected error to contain %q, got %q", tt.wantSubstring, mapped.Error())
			}

			if tt.wantStatus != 0 {
				var httpErr *llmd.HTTPError
				if !errors.As(mapped, &httpErr) {
					t.Fatalf("expected mapped error to wrap llmd.HTTPError")
				}
				if httpErr.StatusCode != tt.wantStatus {
					t.Fatalf("expected status %d, got %d", tt.wantStatus, httpErr.StatusCode)
				}
			}
		})
	}
}
