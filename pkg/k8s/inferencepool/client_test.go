package inferencepool

import (
	"context"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		kubeConfigPath string
		setupViper     func()
		expectError    bool
	}{
		{
			name:           "default namespace when not configured",
			kubeConfigPath: "", // Will fail without actual cluster, but tests struct creation
			setupViper:     func() { viper.Reset() },
			expectError:    true, // Expected without K8s cluster
		},
		{
			name:           "custom namespace from viper",
			kubeConfigPath: "",
			setupViper: func() {
				viper.Reset()
				viper.Set("LLMD_NAMESPACE", "custom-namespace")
			},
			expectError: true, // Expected without K8s cluster
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setupViper()
			defer viper.Reset()

			client, err := NewClient(tt.kubeConfigPath)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, client)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, client)
			}
		})
	}
}

func TestClient_ListPools(t *testing.T) {
	t.Parallel()

	// Create a mock client (without actual K8s connection)
	client := &Client{
		namespace: "fluxibri",
	}

	tests := []struct {
		name          string
		tier          string
		expectedPools int
	}{
		{
			name:          "list all pools",
			tier:          "",
			expectedPools: 3, // micro, small, big
		},
		{
			name:          "list micro tier only",
			tier:          "micro",
			expectedPools: 1,
		},
		{
			name:          "list small tier only",
			tier:          "small",
			expectedPools: 1,
		},
		{
			name:          "list big tier only",
			tier:          "big",
			expectedPools: 1,
		},
		{
			name:          "list nonexistent tier",
			tier:          "invalid",
			expectedPools: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			pools, err := client.ListPools(ctx, tt.tier)

			require.NoError(t, err)
			assert.Len(t, pools, tt.expectedPools)

			// Verify pool structure
			for _, pool := range pools {
				assert.NotEmpty(t, pool.Name)
				assert.NotEmpty(t, pool.Tier)
				assert.NotEmpty(t, pool.Model)
				assert.NotEmpty(t, pool.Endpoint)
				assert.Greater(t, pool.Replicas, int32(0))
				assert.Equal(t, PoolStatusReady, pool.Status)
			}
		})
	}
}

func TestClient_Route(t *testing.T) {
	t.Parallel()

	client := &Client{
		namespace: "fluxibri",
	}

	tests := []struct {
		name             string
		tier             string
		query            string
		expectError      bool
		expectedEndpoint string
	}{
		{
			name:             "route to micro tier",
			tier:             "micro",
			query:            "What is 2+2?",
			expectError:      false,
			expectedEndpoint: "http://fluxibri-micro-pool.fluxibri.svc.cluster.local:8080/v1",
		},
		{
			name:             "route to small tier",
			tier:             "small",
			query:            "Explain machine learning",
			expectError:      false,
			expectedEndpoint: "http://fluxibri-small-pool.fluxibri.svc.cluster.local:8080/v1",
		},
		{
			name:             "route to big tier",
			tier:             "big",
			query:            "Write a detailed essay...",
			expectError:      false,
			expectedEndpoint: "http://fluxibri-big-pool.fluxibri.svc.cluster.local:8080/v1",
		},
		{
			name:        "route to invalid tier",
			tier:        "invalid",
			query:       "test",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			endpoint, err := client.Route(ctx, tt.tier, tt.query)

			if tt.expectError {
				assert.Error(t, err)
				assert.Empty(t, endpoint)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expectedEndpoint, endpoint)
			}
		})
	}
}

func TestClient_HealthCheck(t *testing.T) {
	t.Parallel()

	client := &Client{
		namespace: "fluxibri",
	}

	tests := []struct {
		name           string
		poolName       string
		expectedStatus PoolStatus
		expectError    bool
	}{
		{
			name:           "check micro pool health",
			poolName:       "fluxibri-micro-pool",
			expectedStatus: PoolStatusReady,
			expectError:    false,
		},
		{
			name:           "check small pool health",
			poolName:       "fluxibri-small-pool",
			expectedStatus: PoolStatusReady,
			expectError:    false,
		},
		{
			name:           "check big pool health",
			poolName:       "fluxibri-big-pool",
			expectedStatus: PoolStatusReady,
			expectError:    false,
		},
		{
			name:           "check nonexistent pool",
			poolName:       "invalid-pool",
			expectedStatus: PoolStatusUnknown,
			expectError:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			status, err := client.HealthCheck(ctx, tt.poolName)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.expectedStatus, status)
		})
	}
}

func TestClient_WaitForReady(t *testing.T) {
	t.Parallel()

	client := &Client{
		namespace: "fluxibri",
	}

	tests := []struct {
		name        string
		poolName    string
		timeout     time.Duration
		expectError bool
	}{
		{
			name:        "wait for ready pool (already ready)",
			poolName:    "fluxibri-micro-pool",
			timeout:     5 * time.Second,
			expectError: false,
		},
		{
			name:        "wait for nonexistent pool (timeout)",
			poolName:    "invalid-pool",
			timeout:     3 * time.Second,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			err := client.WaitForReady(ctx, tt.poolName, tt.timeout)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestPoolStatus_Constants(t *testing.T) {
	t.Parallel()

	assert.Equal(t, PoolStatus("Ready"), PoolStatusReady)
	assert.Equal(t, PoolStatus("NotReady"), PoolStatusNotReady)
	assert.Equal(t, PoolStatus("Degraded"), PoolStatusDegraded)
	assert.Equal(t, PoolStatus("Unknown"), PoolStatusUnknown)
}

func TestInferencePool_Structure(t *testing.T) {
	t.Parallel()

	pool := InferencePool{
		Name:      "test-pool",
		Namespace: "fluxibri",
		Tier:      "micro",
		Model:     "qwen2.5:0.5b",
		Replicas:  3,
		Status:    PoolStatusReady,
		Endpoint:  "http://test-pool.fluxibri.svc.cluster.local:8080/v1",
	}

	assert.Equal(t, "test-pool", pool.Name)
	assert.Equal(t, "fluxibri", pool.Namespace)
	assert.Equal(t, "micro", pool.Tier)
	assert.Equal(t, "qwen2.5:0.5b", pool.Model)
	assert.Equal(t, int32(3), pool.Replicas)
	assert.Equal(t, PoolStatusReady, pool.Status)
	assert.Equal(t, "http://test-pool.fluxibri.svc.cluster.local:8080/v1", pool.Endpoint)
}
