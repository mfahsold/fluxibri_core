---
title: "KubeAI Troubleshooting Guide"
summary: "A guide to diagnosing and resolving common issues with KubeAI and its components on Kubernetes."
updated: 2025-11-04
---

# KubeAI Troubleshooting Guide

This guide provides solutions to common problems encountered when running the KubeAI stack on Kubernetes.

## Issue: Open WebUI Settings Not Updating

**Symptom:**

You have updated environment variables for Open WebUI via a `helm upgrade`, but the settings (e.g., default model, UI name, web search) are not reflected in the application.

**Cause:**

Open WebUI uses a persistent database (`webui.db`) to store its configuration. If persistence is enabled (which is the default), the application will load its settings from this database on startup, ignoring any subsequent changes to environment variables.

**Solution:**

To force the application to re-initialize with the new environment variables, you must delete the Persistent Volume Claim (PVC) where the database is stored.

1.  **Identify the PVC:**
    ```bash
    kubectl get pvc -n kubeai-system
    ```
    The PVC will typically be named `open-webui`.

2.  **Delete the PVC:**
    ```bash
    kubectl delete pvc -n kubeai-system open-webui
    ```

3.  **Restart the Pod:** The StatefulSet will automatically recreate the pod and a new, empty PVC. The application will then start fresh and load its configuration from the environment variables.

    ```bash
    # (Optional) Force a restart if it doesn't happen automatically
    kubectl delete pod -n kubeai-system -l app.kubernetes.io/name=open-webui
    ```

## Issue: `kubectl delete pvc` Stalls or Hangs

**Symptom:**

The command `kubectl delete pvc <pvc-name>` does not complete and appears to hang indefinitely. Checking the PVC's YAML (`kubectl get pvc <pvc-name> -o yaml`) shows it is stuck in the `Terminating` state and has a `finalizer` called `kubernetes.io/pvc-protection`.

**Cause:**

This is a deadlock situation. The `pvc-protection` finalizer is a safety mechanism that prevents a PVC from being deleted as long as it is being used by a pod. The pod, managed by a StatefulSet, will not terminate until its volume is detached, but the volume cannot be detached until the pod is gone.

**Solution:**

You must manually break the deadlock by terminating the pod first.

1.  **Scale Down the StatefulSet:**
    This gracefully terminates the pod that is using the PVC.
    ```bash
    kubectl scale statefulset open-webui -n kubeai-system --replicas=0
    ```

2.  **Wait for Pod Termination:**
    Confirm that the pod has been completely deleted.
    ```bash
    kubectl wait --for=delete pod/open-webui-0 -n kubeai-system --timeout=120s
    ```

3.  **Verify PVC Deletion:**
    With the pod gone, the `pvc-protection` finalizer will be automatically removed, and the PVC deletion will complete. You can confirm it is gone:
    ```bash
    kubectl get pvc -n kubeai-system open-webui
    # Expected output: Error from server (NotFound): persistentvolumeclaims "open-webui" not found
    ```
    If it is still stuck, you can manually patch it to remove the finalizer, but this is rarely necessary if the pod is terminated first:
    ```bash
    kubectl patch pvc open-webui -n kubeai-system -p '{"metadata":{"finalizers": []}}' --type=merge
    ```

4.  **Scale Up the StatefulSet:**
    Scale the StatefulSet back to its desired size. This will create a new pod with a new, empty PVC.
    ```bash
    kubectl scale statefulset open-webui -n kubeai-system --replicas=1
    ```

5.  **Wait for Pod Readiness:**
    Wait for the new pod to be ready before using the application.
    ```bash
    kubectl wait --for=condition=Ready pod -l app.kubernetes.io/name=open-webui -n kubeai-system --timeout=120s
    ```
