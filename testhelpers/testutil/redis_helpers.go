package testutil

import (
	"fmt"
	"net"
	"os"
	"testing"
)

// SetupRedisEnvWithAddr sets up Redis-related environment variables with the given address.
// This is a helper function for integration tests that need to configure Redis connectivity.
func SetupRedisEnvWithAddr(t *testing.T, addr string) {
	t.Helper()
	
	if addr == "" {
		// Default to localhost Redis if no address provided
		addr = "localhost:6379"
	}
	
	// Parse host and port
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		// If no port specified, use default
		host = addr
		port = "6379"
	}
	
	// Set environment variables for Redis
	t.Setenv("REDIS_URL", fmt.Sprintf("redis://%s:%s/0", host, port))
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	t.Setenv("REDIS_ADDR", addr)
}

// RedisAddrFromEnv retrieves the Redis address from environment variables.
// Returns the address in "host:port" format.
// Defaults to "localhost:6379" if not configured.
func RedisAddrFromEnv() string {
	// Check for explicit REDIS_ADDR first
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		return addr
	}
	
	// Fall back to REDIS_HOST:REDIS_PORT
	host := os.Getenv("REDIS_HOST")
	port := os.Getenv("REDIS_PORT")
	
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "6379"
	}
	
	return fmt.Sprintf("%s:%s", host, port)
}
