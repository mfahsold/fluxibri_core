---
title: "Axera NPU Integration (KubeAI)"
summary: "Plan to extend KubeAI resource profiles so Axera devices and mounts are injected into model pods."
updated: 2025-12-17
---

Great, that’s a good handoff point. Here’s a concise, structured plan you can follow directly on `raspiLlm8850` (or wherever you develop), plus what to test and how to document it.

---

## 1. Goals

You want KubeAI’s **resource profiles** to be able to:

- Declare `volumes`, `volumeMounts`, and `securityContext` (especially `privileged: true`).
- Have the controller **inject those into the model pods** so Axera NPU devices like `/dev/axcl_host` are visible.
- Keep everything driven from `system.yaml` (`kubeai-config` ConfigMap) and the `resourceProfiles` section in `deploy/k3s/kubeai/helm/values-fluxibri.yaml`.

We’ll do this purely in the **KubeAI fork**, and then just consume it from `fluxibri_core`.

---

## 2. Code changes in KubeAI

### 2.1 Extend `ResourceProfile`

**File:** `~/kubeai/internal/config/system.go`

Current `ResourceProfile` (as seen already):

```go
type ResourceProfile struct {
    ImageName        string              `json:"imageName"`
    Requests         corev1.ResourceList `json:"requests,omitempty"`
    Limits           corev1.ResourceList `json:"limits,omitempty"`
    NodeSelector     map[string]string   `json:"nodeSelector,omitempty"`
    Affinity         *corev1.Affinity    `json:"affinity,omitempty"`
    Tolerations      []corev1.Toleration `json:"tolerations,omitempty"`
    SchedulerName    string              `json:"schedulerName,omitempty"`
    RuntimeClassName *string             `json:"runtimeClassName,omitempty"`
}
```

**Change it to:**

```go
type ResourceProfile struct {
    ImageName        string              `json:"imageName"`
    Requests         corev1.ResourceList `json:"requests,omitempty"`
    Limits           corev1.ResourceList `json:"limits,omitempty"`
    NodeSelector     map[string]string   `json:"nodeSelector,omitempty"`
    Affinity         *corev1.Affinity    `json:"affinity,omitempty"`
    Tolerations      []corev1.Toleration `json:"tolerations,omitempty"`
    SchedulerName    string              `json:"schedulerName,omitempty"`
    RuntimeClassName *string             `json:"runtimeClassName,omitempty"`

    // NEW: device + security hooks from resource profiles
    Volumes         []corev1.Volume         `json:"volumes,omitempty"`
    VolumeMounts    []corev1.VolumeMount    `json:"volumeMounts,omitempty"`
    SecurityContext *corev1.SecurityContext `json:"securityContext,omitempty"`
}
```

This makes `system.yaml` accept the keys you already have in `deploy/k3s/kubeai/helm/values-fluxibri.yaml`:

```yaml
axera-npu:
  imageName: axera-npu
  # ...
  volumes:
  - name: axcl-device
    hostPath:
      path: /dev
  - name: proc-ax
    hostPath:
      path: /proc/ax_proc
  volumeMounts:
  - name: axcl-device
    mountPath: /dev
  - name: proc-ax
    mountPath: /proc/ax_proc
    readOnly: true
  securityContext:
    privileged: true
```

### 2.2 Inject profile fields into model pods

You’ll need to wire the new fields into the pod template builder.

**Find the builder:**

In `~/kubeai`, search for where `ResourceProfile` is used in pod creation:

```bash
cd ~/kubeai
grep -R "ResourceProfile" -n internal/modelcontroller internal/modelserverpods internal
```

You’re looking for a function that builds a `corev1.PodTemplateSpec` or `Deployment` for each `Model`. Typical pattern:

```go
podTemplate := corev1.PodTemplateSpec{
    Spec: corev1.PodSpec{
        Containers: []corev1.Container{
            {
                Name:  "model-server",
                Image: imageName,
                Resources: corev1.ResourceRequirements{
                    Requests: profile.Requests,
                    Limits:   profile.Limits,
                },
                // ...
            },
        },
        NodeSelector: profile.NodeSelector,
        Tolerations:  profile.Tolerations,
        // ...
    },
}
```

**Extend it with:**

```go
// Inject volumes from the resource profile.
if len(profile.Volumes) > 0 {
    podTemplate.Spec.Volumes = append(podTemplate.Spec.Volumes, profile.Volumes...)
}

// Inject volume mounts into the main container.
if len(profile.VolumeMounts) > 0 && len(podTemplate.Spec.Containers) > 0 {
    c := &podTemplate.Spec.Containers[0]
    c.VolumeMounts = append(c.VolumeMounts, profile.VolumeMounts...)
}

// Apply container-level security context (e.g., privileged: true).
if profile.SecurityContext != nil && len(podTemplate.Spec.Containers) > 0 {
    c := &podTemplate.Spec.Containers[0]
    c.SecurityContext = profile.SecurityContext
}
```

Keep this near the end of the pod-building function so it augments whatever fields KubeAI already sets.

### 2.3 Minimal test to guard behaviour

Add a test in the same package as the builder, e.g. `internal/modelcontroller/pod_builder_test.go`:

```go
func TestBuildModelPodTemplate_AppliesResourceProfileDevices(t *testing.T) {
    profile := config.ResourceProfile{
        Volumes: []corev1.Volume{
            {
                Name: "axcl-device",
                VolumeSource: corev1.VolumeSource{
                    HostPath: &corev1.HostPathVolumeSource{Path: "/dev"},
                },
            },
        },
        VolumeMounts: []corev1.VolumeMount{
            {Name: "axcl-device", MountPath: "/dev"},
        },
        SecurityContext: &corev1.SecurityContext{
            Privileged: ptrBool(true),
        },
    }

    model := &v1.Model{} // Fill required fields as needed.

    tmpl := buildModelPodTemplate(model, profile /* + other args */)

    // Volumes
    require.Len(t, tmpl.Spec.Volumes, 1)
    require.Equal(t, "axcl-device", tmpl.Spec.Volumes[0].Name)

    // Volume mounts
    c := tmpl.Spec.Containers[0]
    require.Len(t, c.VolumeMounts, 1)
    require.Equal(t, "/dev", c.VolumeMounts[0].MountPath)

    // Security context
    require.NotNil(t, c.SecurityContext)
    require.True(t, *c.SecurityContext.Privileged)
}

func ptrBool(b bool) *bool { return &b }
```

Adjust imports and function names to match the actual code; the core idea is: **profile → podTemplate**.

---

## 3. Build and deploy custom KubeAI controller

### 3.1 Run tests

From `~/kubeai`:

```bash
cd ~/kubeai
go test ./internal/config ./internal/modelcontroller
# or ./... if you want the full suite
```

### 3.2 Build and push an image

Pick a registry your k3s cluster can pull from (local registry or GHCR). Example with a local registry on the Pi:

```bash
cd ~/kubeai
docker build -t localhost:5000/kubeai:v0.22.1-axera .
docker push localhost:5000/kubeai:v0.22.1-axera
```

### 3.3 Patch the running deployment

From `~/fluxibri_core` on the Pi (or wherever you run `kubectl`):

```bash
cd ~/fluxibri_core
kubectl -n kubeai-system set image deploy/kubeai \
  kubeai=localhost:5000/kubeai:v0.22.1-axera
kubectl -n kubeai-system rollout status deploy/kubeai
```

This replaces `ghcr.io/kubeai-project/kubeai:v0.22.1` with your custom image.

---

## 4. First test pass: Axera pods & devices

### 4.1 Ensure Axera pods restart

```bash
cd ~/fluxibri_core
kubectl -n kubeai-system delete pod -l model=axera-npu --ignore-not-found
kubectl -n kubeai-system get pods -n kubeai-system -l model=axera-npu -w
```

Wait for the new Axera pod(s) to be Running.

### 4.2 Check mounts and security context

```bash
AX_POD=$(kubectl -n kubeai-system get pods -l model=axera-npu -o jsonpath='{.items[0].metadata.name}')
echo "Axera pod: $AX_POD"
kubectl -n kubeai-system describe pod "$AX_POD" | sed -n '/Containers:/,/Conditions:/p'
```

You want to see:

- Volumes that match `axera-npu` profile:
  - `axcl-device` and `proc-ax`.
- Volume mounts:
  - `axcl-device` → dev.
  - `proc-ax` → `/proc/ax_proc` (read-only).
- Container `SecurityContext` with `privileged: true` (or whatever you set).

### 4.3 Confirm dev and proc inside the pod

If the Axera image has a shell (or you attach a debug container):

```bash
AX_POD=$(kubectl -n kubeai-system get pods -l model=axera-npu -o jsonpath='{.items[0].metadata.name}')
kubectl -n kubeai-system exec "$AX_POD" -- ls /dev | grep axcl || echo "no axcl device"
kubectl -n kubeai-system exec "$AX_POD" -- ls /proc/ax_proc || echo "no ax_proc dir"
```

**First-test PASS criteria:**

- Extra volumes and mounts are present in `describe pod`.
- Axera device shows up under dev inside the container.
- `/proc/ax_proc` exists inside the container.

Once that’s in place, you can run your actual Axera inference test and check that it uses the NPU as expected.

---

## 5. Documentation to add in `fluxibri_core`

When you’re happy with the first tests, I’d capture this as a tech note in this repo so infra + KubeAI are tied together:

**File suggestion:** `docs/2_how-to/guides/KubeAI_Axera_ResourceProfiles.md`

Content outline:

- **Front matter** (required by your repo):

  ```yaml
  ---
  title: "KubeAI Axera Resource Profiles"
  summary: "How we extended KubeAI v0.22.1 so resource profiles can mount Axera NPU devices into model pods."
  updated: 2025-11-17
  ---
  ```

- **Sections:**
  - **Context:** KubeAI CRD doesn’t expose `podTemplate`; we use resource profiles instead.
  - **KubeAI fork changes:**
    - Show the `ResourceProfile` struct before/after.
    - Mention the pod-builder extension and your KubeAI commit SHA.
  - **Config:** reference `deploy/k3s/kubeai/helm/values-fluxibri.yaml` and show the `axera-npu` profile snippet.
  - **Runtime behaviour (tested):**
    - Axera pods have dev and `/proc/ax_proc` mounted from the profile.
    - Container `securityContext.privileged` set via profile.
    - Axera inference request succeeds using the NPU.
  - **Upgrade notes:** when upgrading KubeAI, re-apply the patch or open an upstream issue/PR.

That doc will make it easy for future-you (or others) to remember **why** KubeAI is custom and what to check after upgrades.

---

## 6. Handoff summary

You’ll handle on your side:

- Applying the Go changes and tests in `~/kubeai`.
- Building/pushing the controller image.
- Patching the `kubeai` deployment.
- Running the first test pass (pods, mounts, devices, optional inference).
- Adding the doc in `fluxibri_core` once validated.

If you want, once you’ve run the tests and have either success or specific errors, you can paste the `describe pod` and test output and I can help interpret/iterate on the next round.
