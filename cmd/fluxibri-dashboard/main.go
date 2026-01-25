package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
)

//go:embed static/*
var staticFiles embed.FS

type ServiceStatus struct {
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
	Deployment string `json:"deployment"`
	URL        string `json:"url"`
	Replicas   int32  `json:"replicas"`
	Ready      int32  `json:"ready"`
	Status     string `json:"status"` // "Running", "Stopped", "Starting", "Error"
}

var services = []ServiceStatus{
	{Name: "Open WebUI", Namespace: "kubeai-system", Deployment: "open-webui", URL: "http://openwebui.fluxibri.lan"},
	{Name: "ComfyUI", Namespace: "kubeai-system", Deployment: "comfyui", URL: "http://comfyui.fluxibri.lan"},
	{Name: "n8n", Namespace: "kubeai-system", Deployment: "n8n", URL: "http://n8n.fluxibri.lan"},
}

func main() {
	config, err := rest.InClusterConfig()
	if err != nil {
		log.Printf("Failed to get in-cluster config: %v", err)
		// For local testing, you might want to use kubeconfig, but for now we assume in-cluster
	}

	var clientset *kubernetes.Clientset
	if config != nil {
		clientset, err = kubernetes.NewForConfig(config)
		if err != nil {
			log.Fatalf("Failed to create clientset: %v", err)
		}
	}

	http.HandleFunc("/api/services", func(w http.ResponseWriter, r *http.Request) {
		var statuses []ServiceStatus

		// Fetch dynamic URLs from ConfigMap
		var urlMap map[string]string
		if clientset != nil {
			cm, err := clientset.CoreV1().ConfigMaps("kubeai-system").Get(context.TODO(), "dashboard-urls", metav1.GetOptions{})
			if err == nil {
				urlMap = cm.Data
			}
		}

		if clientset == nil {
			// Mock data if no k8s connection
			statuses = services
			for i := range statuses {
				statuses[i].Status = "Unknown (No K8s Access)"
			}
		} else {
			for _, svc := range services {
				// Update URL if available in ConfigMap
				if url, ok := urlMap[svc.Deployment]; ok {
					svc.URL = url
				}

				dep, err := clientset.AppsV1().Deployments(svc.Namespace).Get(context.TODO(), svc.Deployment, metav1.GetOptions{})
				if err != nil {
					log.Printf("Error getting deployment %s: %v", svc.Deployment, err)
					svc.Status = "Error"
					statuses = append(statuses, svc)
					continue
				}
				svc.Replicas = *dep.Spec.Replicas
				svc.Ready = dep.Status.ReadyReplicas

				if svc.Replicas == 0 {
					svc.Status = "Stopped"
				} else if svc.Ready == svc.Replicas {
					svc.Status = "Running"
				} else {
					svc.Status = "Starting"
				}
				statuses = append(statuses, svc)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(statuses)
	})

	http.HandleFunc("/api/scale", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if clientset == nil {
			http.Error(w, "No K8s connection", http.StatusInternalServerError)
			return
		}

		var req struct {
			Deployment string `json:"deployment"`
			Namespace  string `json:"namespace"`
			Replicas   int32  `json:"replicas"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		deploymentsClient := clientset.AppsV1().Deployments(req.Namespace)
		retryErr := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			result, getErr := deploymentsClient.Get(context.TODO(), req.Deployment, metav1.GetOptions{})
			if getErr != nil {
				return getErr
			}
			result.Spec.Replicas = &req.Replicas
			_, updateErr := deploymentsClient.Update(context.TODO(), result, metav1.UpdateOptions{})
			return updateErr
		})

		if retryErr != nil {
			http.Error(w, fmt.Sprintf("Update failed: %v", retryErr), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	// Serve static files
	fsys, _ := fs.Sub(staticFiles, "static")
	http.Handle("/", http.FileServer(http.FS(fsys)))

	port := os.Getenv("DASHBOARD_PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Starting server on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
