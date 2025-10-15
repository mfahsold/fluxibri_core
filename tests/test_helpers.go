// Package tests provides simple, reusable test helpers for common operations.
// This file follows KISS principles - simple, focused functions for common patterns.
package tests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := grpc.Dial(addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithBlock(),
			grpc.WithTimeout(time.Second),
		)
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("Port %s not available within %v", addr, timeout)
}
