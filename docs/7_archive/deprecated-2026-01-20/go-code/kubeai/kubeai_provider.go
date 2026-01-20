// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelcatalog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// KubeAIProviderConfig holds the parameters for talking to the Kubernetes API.
type KubeAIProviderConfig struct {
	KubeconfigPath string
	Namespaces     []string
	GVRs           []schema.GroupVersionResource
	Clock          func() time.Time
}

// KubeAIProvider lists Model CRDs managed by the KubeAI operator.
type KubeAIProvider struct {
	client     dynamic.Interface
	namespaces []string
	gvrs       []schema.GroupVersionResource
	now        func() time.Time
}

// DefaultKubeAIGVRs are queried (in order) when no explicit list is supplied.
var DefaultKubeAIGVRs = []schema.GroupVersionResource{
	{Group: "kubeai.fluxibri.dev", Version: "v1alpha1", Resource: "models"},
	{Group: "kubeai.org", Version: "v1", Resource: "models"},
}

// NewKubeAIProvider builds a provider that reads Model CRDs from Kubernetes.
func NewKubeAIProvider(cfg KubeAIProviderConfig) (*KubeAIProvider, error) {
	restConfig, err := buildRestConfig(cfg.KubeconfigPath)
	if err != nil {
		return nil, err
	}
	dyn, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create dynamic client: %w", err)
	}

	namespaces := sanitizeNamespaces(cfg.Namespaces)
	gvrs := cfg.GVRs
	if len(gvrs) == 0 {
		gvrs = DefaultKubeAIGVRs
	}

	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}

	return &KubeAIProvider{
		client:     dyn,
		namespaces: namespaces,
		gvrs:       gvrs,
		now:        clock,
	}, nil
}

// Name implements Provider.
func (p *KubeAIProvider) Name() string { return "kubeai" }

// List implements Provider.
func (p *KubeAIProvider) List(ctx context.Context) ([]Entry, error) {
	var entries []Entry
	var errs []error

	nsTargets := p.namespaces
	if len(nsTargets) == 0 {
		nsTargets = []string{""}
	}

	for _, gvr := range p.gvrs {
		resource := p.client.Resource(gvr)
		for _, ns := range nsTargets {
			var list *unstructured.UnstructuredList
			var err error
			namespace := ns
			if namespace == "" {
				namespace = metav1.NamespaceAll
			}
			if namespace == metav1.NamespaceAll {
				list, err = resource.List(ctx, metav1.ListOptions{})
			} else {
				list, err = resource.Namespace(namespace).List(ctx, metav1.ListOptions{})
			}
			if err != nil {
				if apierrors.IsNotFound(err) {
					continue
				}
				errs = append(errs, fmt.Errorf("%s: namespace %s: %w", gvr.String(), nsOrAll(namespace), err))
				continue
			}
			for i := range list.Items {
				entry, convErr := p.entryFromUnstructured(&list.Items[i])
				if convErr != nil {
					errs = append(errs, fmt.Errorf("%s/%s: %w", list.Items[i].GetNamespace(), list.Items[i].GetName(), convErr))
					continue
				}
				entries = append(entries, entry)
			}
		}
	}

	if len(entries) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return entries, errors.Join(errs...)
}

func (p *KubeAIProvider) entryFromUnstructured(obj *unstructured.Unstructured) (Entry, error) {
	metadata := Metadata{
		Namespace:          obj.GetNamespace(),
		Labels:             copyStringMap(obj.GetLabels()),
		Source:             obj.GetAPIVersion(),
		IdleTimeoutSeconds: -1,
		ReadyReplicas:      -1,
		TotalReplicas:      -1,
		MinReplicas:        -1,
		MaxReplicas:        -1,
	}

	annotations := obj.GetAnnotations()
	metadata.PowerMode = strings.ToLower(annotations["fluxibri.dev/power-mode"])
	if v := annotations["fluxibri.dev/idle-timeout-seconds"]; v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			metadata.IdleTimeoutSeconds = parsed
		}
	}
	metadata.Device = metadata.Labels["device"]
	metadata.Phase, _, _ = unstructured.NestedString(obj.Object, "status", "phase")

	ready, found, _ := unstructured.NestedInt64(obj.Object, "status", "replicas", "ready")
	if !found {
		ready, found, _ = unstructured.NestedInt64(obj.Object, "status", "readyReplicas")
	}
	if found {
		metadata.ReadyReplicas = ready
	}

	total, found, _ := unstructured.NestedInt64(obj.Object, "status", "replicas", "all")
	if !found {
		total, found, _ = unstructured.NestedInt64(obj.Object, "status", "replicas", "available")
	}
	if found {
		metadata.TotalReplicas = total
	}

	minRep, found, _ := unstructured.NestedInt64(obj.Object, "spec", "autoscaling", "minReplicas")
	if !found {
		minRep, found, _ = unstructured.NestedInt64(obj.Object, "spec", "minReplicas")
	}
	if found {
		metadata.MinReplicas = minRep
	}

	maxRep, found, _ := unstructured.NestedInt64(obj.Object, "spec", "autoscaling", "maxReplicas")
	if !found {
		maxRep, found, _ = unstructured.NestedInt64(obj.Object, "spec", "maxReplicas")
	}
	if found {
		metadata.MaxReplicas = maxRep
	}

	if metadata.PowerMode == "" {
		metadata.PowerMode = inferPowerMode(metadata.IdleTimeoutSeconds, metadata.MinReplicas)
	}

	backend, _, _ := unstructured.NestedString(obj.Object, "spec", "backend", "type")
	if backend == "" {
		backend, _, _ = unstructured.NestedString(obj.Object, "spec", "engine")
	}

	backendModel, _, _ := unstructured.NestedString(obj.Object, "spec", "model", "huggingface", "repository")
	if backendModel == "" {
		backendModel, _, _ = unstructured.NestedString(obj.Object, "spec", "url")
	}
	if backendModel == "" {
		backendModel, _, _ = unstructured.NestedString(obj.Object, "spec", "model", "name")
	}

	owner := annotations["fluxibri.dev/owner"]
	if owner == "" {
		owner, _, _ = unstructured.NestedString(obj.Object, "spec", "owner")
	}

	features, _, _ := unstructured.NestedStringSlice(obj.Object, "spec", "features")

	entry := Entry{
		ID:           obj.GetName(),
		Tier:         metadata.Labels["tier"],
		Type:         detectType(features),
		Backend:      backend,
		BackendModel: backendModel,
		OwnedBy:      owner,
		Capabilities: features,
		Created:      obj.GetCreationTimestamp().Time,
		Metadata:     metadata,
	}

	if entry.Tier == "" {
		if tier, _, _ := unstructured.NestedString(obj.Object, "spec", "tier"); tier != "" {
			entry.Tier = tier
		}
	}
	if entry.OwnedBy == "" {
		entry.OwnedBy = "fluxibri"
	}
	return entry, nil
}

func sanitizeNamespaces(namespaces []string) []string {
	var sanitized []string
	for _, ns := range namespaces {
		ns = strings.TrimSpace(ns)
		if ns == "" || strings.EqualFold(ns, "all") {
			continue
		}
		sanitized = append(sanitized, ns)
	}
	return sanitized
}

func detectType(features []string) string {
	for _, feature := range features {
		switch strings.ToLower(feature) {
		case "imagegeneration", "imagetext":
			return "image"
		case "document-ocr", "ocr", "vision":
			return "multimodal"
		}
	}
	return "chat"
}

func inferPowerMode(idle int, minReplicas int64) string {
	switch {
	case idle == 0 && minReplicas > 0:
		return "active"
	case idle > 0:
		return "on-request"
	case minReplicas == 0:
		return "on-request"
	case minReplicas > 0:
		return "active"
	default:
		return "unknown"
	}
}

func buildRestConfig(path string) (*rest.Config, error) {
	if path != "" {
		cfg, err := clientcmd.BuildConfigFromFlags("", path)
		if err != nil {
			return nil, fmt.Errorf("load kubeconfig %s: %w", path, err)
		}
		return cfg, nil
	}

	if envPath := os.Getenv("KUBECONFIG"); envPath != "" {
		if cfg, err := clientcmd.BuildConfigFromFlags("", envPath); err == nil {
			return cfg, nil
		}
	}

	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}

	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	clientConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, &clientcmd.ConfigOverrides{})
	cfg, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("load default kubeconfig: %w", err)
	}
	return cfg, nil
}

func nsOrAll(ns string) string {
	if ns == metav1.NamespaceAll || ns == "" {
		return "all"
	}
	return ns
}

func copyStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
