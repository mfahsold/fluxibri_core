// Package inferencepool provides a client for interacting with llm-d InferencePool CRDspackage inferencepool

// via Kubernetes Gateway API. This enables distributed multi-node inference routing.
package inferencepool

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/viper"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// InferencePool represents an llm-d InferencePool CRD instance
type InferencePool struct {
	Name      string
	Namespace string
	Tier      string // micro, small, big
	Model     string
	Replicas  int32
	Status    PoolStatus
	Endpoint  string // Gateway API endpoint
}

// PoolStatus represents the health status of an InferencePool
type PoolStatus string

const (
	PoolStatusReady    PoolStatus = "Ready"
	PoolStatusNotReady PoolStatus = "NotReady"
	PoolStatusDegraded PoolStatus = "Degraded"
	PoolStatusUnknown  PoolStatus = "Unknown"
)

// Client is a Kubernetes client for managing InferencePool CRDs
type Client struct {
	clientset *kubernetes.Clientset
	namespace string
	config    *rest.Config
}

// NewClient creates a new InferencePool client using the provided kubeconfig
// If kubeConfigPath is empty, uses in-cluster config
func NewClient(kubeConfigPath string) (*Client, error) {
	var config *rest.Config
	var err error

	if kubeConfigPath == "" {
		// Try in-cluster config (for pods running in K8s)
		config, err = rest.InClusterConfig()
		if err != nil {
			return nil, fmt.Errorf("failed to load in-cluster config: %w", err)
		}
	} else {
		// Load from kubeconfig file
		config, err = clientcmd.BuildConfigFromFlags("", kubeConfigPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load kubeconfig from %s: %w", kubeConfigPath, err)
		}
	}

	// Create Kubernetes clientset
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create Kubernetes client: %w", err)
	}

	// Get namespace from config or default
	namespace := viper.GetString("LLMD_NAMESPACE")
	if namespace == "" {
		namespace = "fluxibri"
	}

	return &Client{
		clientset: clientset,
		namespace: namespace,
		config:    config,
	}, nil
}

// Route selects the appropriate InferencePool for a given tier and query
// Returns the Gateway API endpoint to use for inference
func (c *Client) Route(ctx context.Context, tier string, query string) (string, error) {
	// Get all InferencePools for the requested tier
	pools, err := c.ListPools(ctx, tier)
	if err != nil {
		return "", fmt.Errorf("failed to list InferencePools for tier %s: %w", tier, err)
	}

	if len(pools) == 0 {
		return "", fmt.Errorf("no InferencePools found for tier %s", tier)
	}

	// Filter for ready pools
	var readyPools []InferencePool
	for _, pool := range pools {
		if pool.Status == PoolStatusReady {
			readyPools = append(readyPools, pool)
		}
	}

	if len(readyPools) == 0 {
		return "", fmt.Errorf("no ready InferencePools found for tier %s", tier)
	}

	// Select pool using round-robin (TODO: implement load-aware selection)
	// For now, use the first ready pool
	selectedPool := readyPools[0]

	return selectedPool.Endpoint, nil
}

// ListPools returns all InferencePools for a given tier
// If tier is empty, returns all pools in the namespace
func (c *Client) ListPools(ctx context.Context, tier string) ([]InferencePool, error) {
	// TODO: Replace with actual CRD client when llm-d CRDs are installed
	// For now, return mock data based on configuration

	// Get InferencePool definitions from config
	poolConfigs := c.getPoolConfigsFromViper(tier)

	var pools []InferencePool
	for _, config := range poolConfigs {
		// In production, this would query the K8s API for actual CRD status
		pool := InferencePool{
			Name:      config["name"].(string),
			Namespace: c.namespace,
			Tier:      config["tier"].(string),
			Model:     config["model"].(string),
			Replicas:  int32(config["replicas"].(int)),
			Status:    PoolStatusReady, // TODO: Get actual status from CRD
			Endpoint:  config["endpoint"].(string),
		}
		pools = append(pools, pool)
	}

	return pools, nil
}

// HealthCheck verifies if a specific InferencePool is healthy
func (c *Client) HealthCheck(ctx context.Context, poolName string) (PoolStatus, error) {
	// TODO: Implement actual health check via Gateway API
	// For now, return mock status

	pools, err := c.ListPools(ctx, "")
	if err != nil {
		return PoolStatusUnknown, fmt.Errorf("failed to list pools: %w", err)
	}

	for _, pool := range pools {
		if pool.Name == poolName {
			return pool.Status, nil
		}
	}

	return PoolStatusUnknown, fmt.Errorf("pool %s not found", poolName)
}

// getPoolConfigsFromViper reads InferencePool configurations from Viper
// This is a temporary solution until actual CRD client is implemented
func (c *Client) getPoolConfigsFromViper(tier string) []map[string]interface{} {
	// Default InferencePool configurations
	defaultPools := []map[string]interface{}{
		{
			"name":     "fluxibri-micro-pool",
			"tier":     "micro",
			"model":    "qwen2.5:0.5b",
			"replicas": 3,
			"endpoint": "http://fluxibri-micro-pool.fluxibri.svc.cluster.local:8080/v1",
		},
		{
			"name":     "fluxibri-small-pool",
			"tier":     "small",
			"model":    "tinyllama:latest",
			"replicas": 3,
			"endpoint": "http://fluxibri-small-pool.fluxibri.svc.cluster.local:8080/v1",
		},
		{
			"name":     "fluxibri-big-pool",
			"tier":     "big",
			"model":    "mistral-7b",
			"replicas": 2,
			"endpoint": "http://fluxibri-big-pool.fluxibri.svc.cluster.local:8080/v1",
		},
	}

	// Filter by tier if specified
	if tier == "" {
		return defaultPools
	}

	var filtered []map[string]interface{}
	for _, pool := range defaultPools {
		if pool["tier"].(string) == tier {
			filtered = append(filtered, pool)
		}
	}

	return filtered
}

// WaitForReady blocks until the specified InferencePool is ready or timeout occurs
func (c *Client) WaitForReady(ctx context.Context, poolName string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for pool %s to be ready: %w", poolName, ctx.Err())
		case <-ticker.C:
			status, err := c.HealthCheck(ctx, poolName)
			if err != nil {
				// Continue polling on error
				continue
			}
			if status == PoolStatusReady {
				return nil
			}
		}
	}
}

// Close cleans up the client resources
func (c *Client) Close() error {
	// No cleanup needed for now
	return nil
}
