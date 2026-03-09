package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveBuildContextPrefersExplicitSource(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sourceDir := filepath.Join(tmpDir, "external-app")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatalf("mkdir source dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "Dockerfile"), []byte("FROM scratch\n"), 0o644); err != nil {
		t.Fatalf("write dockerfile: %v", err)
	}

	contextPath, dockerfilePath, err := resolveBuildContext("montage-ai", sourceDir, "Dockerfile")
	if err != nil {
		t.Fatalf("resolveBuildContext returned error: %v", err)
	}
	if contextPath != sourceDir {
		t.Fatalf("expected context path %q, got %q", sourceDir, contextPath)
	}
	if dockerfilePath != filepath.Join(sourceDir, "Dockerfile") {
		t.Fatalf("unexpected dockerfile path: %q", dockerfilePath)
	}
}

func TestResolveImageTagUsesEnvironment(t *testing.T) {
	t.Setenv("IMAGE_TAG", "Main_ABC123")

	got := resolveImageTag("")
	if got != "main_abc123" {
		t.Fatalf("expected sanitized env tag, got %q", got)
	}
}

func TestSanitizeTag(t *testing.T) {
	t.Parallel()

	got := sanitizeTag(" Release/2026-03-09 ")
	if got != "release-2026-03-09" {
		t.Fatalf("unexpected sanitized tag: %q", got)
	}
}

func TestCreateImageOverrideOverlayWritesExpectedKustomization(t *testing.T) {
	t.Parallel()

	manifestDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(manifestDir, "kustomization.yaml"), []byte("apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\n"), 0o644); err != nil {
		t.Fatalf("write base kustomization: %v", err)
	}

	overlayDir, err := createImageOverrideOverlay(manifestDir, "montage-ai", "registry.registry.svc.cluster.local:5000", "git-deadbee")
	if err != nil {
		t.Fatalf("createImageOverrideOverlay returned error: %v", err)
	}
	defer os.RemoveAll(overlayDir)

	content, err := os.ReadFile(filepath.Join(overlayDir, "kustomization.yaml"))
	if err != nil {
		t.Fatalf("read overlay kustomization: %v", err)
	}

	text := string(content)
	for _, expected := range []string{
		"name: montage-ai",
		"newName: registry.registry.svc.cluster.local:5000/montage-ai",
		"newTag: git-deadbee",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("expected %q in overlay kustomization:\n%s", expected, text)
		}
	}
}
