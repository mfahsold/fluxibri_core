package orchestrator

import (
	"testing"

	"github.com/spf13/viper"
)

func TestSelectLatentReasoningMode(t *testing.T) {
	s := &Server{}

	t.Run("default auto", func(t *testing.T) {
		prev := viper.GetString("LATENT_REASONING_MODE")
		t.Cleanup(func() { viper.Set("LATENT_REASONING_MODE", prev) })
		viper.Set("LATENT_REASONING_MODE", "")
		if got := s.selectLatentReasoningMode(QueryTypeFactual); got != "auto" {
			t.Fatalf("expected auto mode, got %s", got)
		}
	})

	t.Run("explicit steer", func(t *testing.T) {
		prev := viper.GetString("LATENT_REASONING_MODE")
		t.Cleanup(func() { viper.Set("LATENT_REASONING_MODE", prev) })
		viper.Set("LATENT_REASONING_MODE", "Steer")
		if got := s.selectLatentReasoningMode(QueryTypeMath); got != "steer" {
			t.Fatalf("expected steer mode, got %s", got)
		}
	})

	t.Run("hybrid strategy", func(t *testing.T) {
		prev := viper.GetString("LATENT_REASONING_MODE")
		t.Cleanup(func() { viper.Set("LATENT_REASONING_MODE", prev) })
		viper.Set("LATENT_REASONING_MODE", "hybrid")
		if got := s.selectLatentReasoningMode(QueryTypeMath); got != "steer" {
			t.Fatalf("expected hybrid math to steer, got %s", got)
		}
		if got := s.selectLatentReasoningMode(QueryTypeReasoning); got != "ccot" {
			t.Fatalf("expected hybrid reasoning to ccot, got %s", got)
		}
		if got := s.selectLatentReasoningMode(QueryTypeFactual); got != "coconut" {
			t.Fatalf("expected hybrid factual to coconut, got %s", got)
		}
	})

	t.Run("invalid falls back to auto", func(t *testing.T) {
		prev := viper.GetString("LATENT_REASONING_MODE")
		t.Cleanup(func() { viper.Set("LATENT_REASONING_MODE", prev) })
		viper.Set("LATENT_REASONING_MODE", "unsupported-mode")
		if got := s.selectLatentReasoningMode(QueryTypeCreative); got != "auto" {
			t.Fatalf("expected fallback to auto, got %s", got)
		}
	})
}
