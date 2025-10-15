// Package tests provides simple, reusable test helpers for common operations.
// This file follows KISS principles - simple, focused functions for common patterns.
package tests

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// RedisHelper provides simple Redis setup for tests
type RedisHelper struct {
	Client *redis.Client
}

// NewRedisHelper creates a new Redis client for testing
func NewRedisHelper(t *testing.T) *RedisHelper {
	t.Helper()

	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}

	client := redis.NewClient(&redis.Options{
		Addr: addr,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available at %s: %v", addr, err)
	}

	return &RedisHelper{Client: client}
}

// Close cleans up the Redis connection
func (r *RedisHelper) Close() error {
	return r.Client.Close()
}

// GrpcHelper provides simple gRPC client setup for tests
type GrpcHelper struct {
	Conn   *grpc.ClientConn
	Client interface{}
}

// NewGrpcHelper creates a new gRPC client connection
func NewGrpcHelper(t *testing.T, addr string, clientFactory func(*grpc.ClientConn) interface{}) *GrpcHelper {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		t.Fatalf("Failed to connect to gRPC server at %s: %v", addr, err)
	}

	return &GrpcHelper{
		Conn:   conn,
		Client: clientFactory(conn),
	}
}

// Close closes the gRPC connection
func (g *GrpcHelper) Close() error {
	return g.Conn.Close()
}

// TestServiceManager manages lifecycle callbacks for services spun up during tests.
type TestServiceManager struct {
	mu       sync.Mutex
	cleanups []func() error
}

// NewTestServiceManager constructs a manager with an empty cleanup stack.
func NewTestServiceManager() *TestServiceManager {
	return &TestServiceManager{cleanups: make([]func() error, 0)}
}

// AddService registers a cleanup function to run during teardown.
func (m *TestServiceManager) AddService(cleanup func() error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanups = append(m.cleanups, cleanup)
}

// Teardown executes registered cleanups in reverse order, returning the last error encountered.
func (m *TestServiceManager) Teardown() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var lastErr error
	for i := len(m.cleanups) - 1; i >= 0; i-- {
		if err := m.cleanups[i](); err != nil {
			lastErr = err
		}
	}
	m.cleanups = nil
	return lastErr
}

// EnvironmentHelper tracks environment variable overrides for tests.
type envValue struct {
	value   string
	present bool
}

// EnvironmentHelper tracks environment variable overrides for tests.
type EnvironmentHelper struct {
	t         *testing.T
	originals map[string]envValue
}

// NewEnvironmentHelper wires environment management into t.Cleanup scope.
func NewEnvironmentHelper(t *testing.T) *EnvironmentHelper {
	t.Helper()
	return &EnvironmentHelper{
		t:         t,
		originals: make(map[string]envValue),
	}
}

// Setenv assigns key to value for the duration of the test.
func (e *EnvironmentHelper) Setenv(key, value string) {
	e.t.Helper()
	if _, tracked := e.originals[key]; !tracked {
		if orig, ok := os.LookupEnv(key); ok {
			e.originals[key] = envValue{value: orig, present: true}
		} else {
			e.originals[key] = envValue{present: false}
		}
	}
	e.t.Setenv(key, value)
}

// Restore reverts modified variables to their original values. Usually unnecessary when using t.Setenv.
func (e *EnvironmentHelper) Restore() {
	e.t.Helper()
	for key, original := range e.originals {
		if !original.present {
			_ = os.Unsetenv(key)
			continue
		}
		_ = os.Setenv(key, original.value)
	}
}

// TempDir creates a temporary directory and returns cleanup function
func TempDir(t *testing.T, prefix string) (string, func()) {
	t.Helper()

	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}

	cleanup := func() {
		os.RemoveAll(dir)
	}

	return dir, cleanup
}

// FileHelper provides simple file operations for tests
type FileHelper struct{}

// WriteTempFile creates a temporary file with content
func (f *FileHelper) WriteTempFile(t *testing.T, content, pattern string) (string, func()) {
	t.Helper()

	dir, cleanup := TempDir(t, "testfile")

	filePath := filepath.Join(dir, pattern)
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		cleanup()
		t.Fatalf("Failed to write temp file: %v", err)
	}

	return filePath, cleanup
}

// SkipIfNoDocker skips test if Docker is not available
func SkipIfNoDocker(t *testing.T) {
	t.Helper()

	if _, err := os.Stat("/usr/bin/docker"); os.IsNotExist(err) {
		t.Skip("Docker not available")
	}
}

// SkipIfNoCommand skips test if command is not available
func SkipIfNoCommand(t *testing.T, command string) {
	t.Helper()

	if _, err := os.Stat(fmt.Sprintf("/usr/bin/%s", command)); os.IsNotExist(err) {
		if _, err := os.Stat(fmt.Sprintf("/bin/%s", command)); os.IsNotExist(err) {
			t.Skipf("Command %s not available", command)
		}
	}
}

// WaitForPort waits for a port to be available (simple retry logic)
func WaitForPort(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	if err := waitForPort(addr, timeout); err != nil {
		t.Fatalf("Port %s not available within %v: %v", addr, timeout, err)
	}
}

// waitForPort polls until addr accepts TCP or HTTP connections.
func waitForPort(addr string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		dialer := net.Dialer{Timeout: 200 * time.Millisecond}
		if conn, err := dialer.DialContext(ctx, "tcp", addr); err == nil {
			conn.Close()
			return nil
		}
		reqCtx, reqCancel := context.WithTimeout(ctx, 200*time.Millisecond)
		req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://"+addr, nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
			reqCancel()
			return nil
		}
		reqCancel()
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for %s: %w", addr, ctx.Err())
		case <-ticker.C:
		}
	}
}
