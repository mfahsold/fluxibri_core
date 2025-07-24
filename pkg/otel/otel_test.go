package otel

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestStartExportsSpan(t *testing.T) {
	var body strings.Builder
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body.Write(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	if err := os.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", strings.TrimPrefix(srv.URL, "http://")); err != nil {
		t.Fatalf("setenv: %v", err)
	}
	defer func() {
		if err := os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT"); err != nil {
			t.Fatalf("unsetenv: %v", err)
		}
	}()

	shutdown, err := Start(context.Background(), "test")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	tracer := Tracer("test")
	_, span := tracer.Start(context.Background(), "span")
	span.End()
	if err := shutdown(context.Background()); err != nil {
		t.Errorf("shutdown: %v", err)
	}
	if body.Len() == 0 {
		t.Fatal("no data exported")
	}
}
