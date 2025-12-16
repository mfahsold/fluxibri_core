package orchestrator

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

func TestShouldFallback(t *testing.T) {
	t.Parallel()

	err429 := MapLLMDError(&llmd.HTTPError{StatusCode: 429, Status: "429 Too Many Requests"})
	err400 := MapLLMDError(&llmd.HTTPError{StatusCode: 400, Status: "400 Bad Request"})
	err503 := MapLLMDError(&llmd.HTTPError{StatusCode: 503, Status: "503 Service Unavailable"})

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "http429 without tokens triggers fallback",
			err: &llmdStreamError{
				tier:   TierMicro,
				tokens: 0,
				inner:  err429,
			},
			want: true,
		},
		{
			name: "http503 with tokens does not fallback",
			err: &llmdStreamError{
				tier:   TierSmall,
				tokens: 5,
				inner:  err503,
			},
			want: false,
		},
		{
			name: "http400 is fatal",
			err: &llmdStreamError{
				tier:   TierMicro,
				tokens: 0,
				inner:  err400,
			},
			want: false,
		},
		{
			name: "network error before tokens falls back",
			err: &llmdStreamError{
				tier:   TierMicro,
				tokens: 0,
				inner: &net.DNSError{
					Err:         "temporary",
					IsTemporary: true,
				},
			},
			want: true,
		},
		{
			name: "context cancelled never falls back",
			err:  context.Canceled,
			want: false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := shouldFallback(tt.err); got != tt.want {
				t.Fatalf("shouldFallback(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestDetermineLLMDTier(t *testing.T) {
	t.Parallel()

	srv := &Server{}

	roleReq := &pb.GenerateRequest{Role: "big"}
	if got := srv.determineLLMDTier(roleReq); got != TierBig {
		t.Fatalf("determineLLMDTier role override = %v, want TierBig", got)
	}

	shortPrompt := &pb.GenerateRequest{Prompt: "hello"}
	if got := srv.determineLLMDTier(shortPrompt); got != TierMicro {
		t.Fatalf("determineLLMDTier short prompt = %v, want TierMicro", got)
	}

	longPrompt := strings.Repeat("complex reasoning ", 40)
	longReq := &pb.GenerateRequest{Prompt: longPrompt}
	if got := srv.determineLLMDTier(longReq); got != TierBig {
		t.Fatalf("determineLLMDTier long prompt = %v, want TierBig", got)
	}
}
