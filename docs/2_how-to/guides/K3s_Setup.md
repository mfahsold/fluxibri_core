---
title: "K3s Integration"
updated: 2026-01-09
---

# K3s Integration

K3s is a small and certified Kubernetes distribution optimised for edge
devices. It bundles containerd and CoreDNS in a single binary and starts
with minimal overhead.

Note: Image builds and startup steps are covered in the [Quickstart
section](../../1_tutorials/quickstart_tldr.md).

# # Installation

``` bash
curl -sfL https://get.k3s.io | sh -
sudo k3s kubectl get nodes
```

Additional machines join with the node token from
`/var/lib/rancher/k3s/server/node-token`:

``` bash
sudo k3s agent --server https://<MASTER_IP>:6443 --token <NODE_TOKEN>
```

`kubectl` is available via `sudo k3s kubectl`. Copy
`/etc/rancher/k3s/k3s.yaml` to `~/.kube/config` for regular usage.

# # Deploying Fluxibri

The directory `deploy/k3s` contains example manifests. Apply them with:

``` bash
kubectl apply -f deploy/k3s/
```

The default setup starts Redis, the orchestrator and the small worker.
Adjust image names and resource limits as needed. The included service
manifests expose gRPC on port 9000.

# # Considerations

-   K3s stores cluster state in SQLite by default. For production
    clusters configure an external datastore like etcd or MySQL.
-   Keep CPU and memory requests low so the Pi 5 can run the control
    plane.
-   Use the local registry from
    [LocalContainerRegistry](LocalContainerRegistry.md) to avoid
    external pulls.

# # Local registry configuration

Point containerd to the registry so K3s can pull images without talking
to the internet. A ready-made file resides in
`deploy/k3s/registries.yaml`. Copy it to
`/etc/rancher/k3s/registries.yaml` with:

``` bash
sudo cp deploy/k3s/registries.yaml /etc/rancher/k3s/registries.yaml
```

The file contains:

``` yaml
mirrors:
  "localhost:5000":
    endpoint:
      - "http://localhost:5000"
```

Set `REGISTRY_HOST` and `REGISTRY_PORT` in your `.env` to the same
values so the build scripts push images to the mirror as well. By
default everything expects `localhost:5000`.

# # Image build workflow

Images are compiled with `docker buildx bake` and tagged according to
`REGISTRY` and `TAG`. Run the helper

``` bash
fluxibri build --push
```

to build all containers and push them to the local registry. The command
wraps registry start and builder setup. See [Fluxi Build
Workflow](Fluxi_Build_Workflow.md) for more details.

Restart K3s afterwards so it picks up the new file.

For the corresponding roadmap tasks see `DEP-02` and `DEP-03` in
[`docs/general/roadmap.md`](../../general/roadmap.md).

# # SMB share volumes

*The hummingbird flits over a shiny network drive, eager to share its
finds.*

Mount the model cache and logs via the `smb.csi.k8s.io` driver so all
pods reuse the same weights. Example manifests live in
`deploy/k3s/storage-smb.yaml` and the deployments reference the
resulting claims `fluxibri-model-cache` and `fluxibri-logs`. Create the
`smb-creds` secret with your username and password as described in
[Samba_Share_Setup.md](Samba_Share_Setup.md) before applying the
volumes.
