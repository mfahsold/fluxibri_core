# Sand3D renderer

The optional renderer runs Sand3D 1.7.0 with Blender 5.2.3 in Linux Docker. The
Dockerfile pins the Debian base image digest and Blender package version and
checks the SHA-256 of the Sand3D wheel. The Debian Blender executable provides
the native Linux ARM64 runtime. Building the image downloads packages. Rendering
loads the installed image and runs offline.

## Run as an HTTP worker (recommended)

After building the image on a Linux Docker host, expose the single-purpose HTTP
render worker (`workers/sand3d/server.py`, stdlib-only):

```sh
docker build --tag fluxibri-sand3d:blender5.2.3-sand3d1.7.0 workers/sand3d
python3 -B workers/sand3d/server.py --host 127.0.0.1 --port 8097
```

Endpoints:
- `GET /healthz` — readiness (`renderer_ready`), pipeline steps, and sandbox limits.
- `GET /v1/models` — advertised render model (`sand3d-blender`), `capability: "render3d"`,
  pipeline description, and byte limits.
- `POST /v1/renders` — accepts `{"source": "..."}` (or `{"source_b64": "..."}`) up to
  256 KiB and returns verified `artifacts.glb_b64` and `artifacts.png_b64`. Returns
  `429` with `Retry-After` when all render slots (`--max-inflight`, default `1`) are
  busy.

Point `model3d.renderer_url` in `~/.fluxibri/config.json` at the private worker URL
(for example `http://127.0.0.1:8097` or a LAN/SSH-forwarded private address). The
worker still executes every render inside the exact same locked-down Docker container.

## Build and run locally (CLI adapter)

From the repository on a trusted Linux Docker host:

```sh
docker build --tag fluxibri-sand3d:blender5.2.3-sand3d1.7.0 workers/sand3d
mkdir -m 700 render-output
workers/sand3d/render.sh design.py render-output
```

The input must be a regular Sand3D Python file. Use an empty, private output
directory. Success writes `model.glb` in glTF metres and `preview.png` with a
512 × 512 mesh preview. The launcher resolves the local image to its ID before
starting the job.

## Set up an SSH renderer (legacy adapter)

Run this from the repository with `renderer-host` replaced by the operator's
configured SSH target. The target needs Python 3 and access to its local Docker
engine. Add and verify its SSH host key through the operator's usual setup.

```sh
renderer_target=renderer-host
tar -C workers/sand3d -cf - Dockerfile entry.py blender_job.py protocol.py \
    render_local.py render-stdio.py |
  ssh "$renderer_target" 'umask 077 &&
    mkdir -p "$HOME/.local/share/fluxibri/sand3d" &&
    cd "$HOME/.local/share/fluxibri/sand3d" && tar -xf - &&
    docker build --tag fluxibri-sand3d:blender5.2.3-sand3d1.7.0 .'
```

The workstation uses the same output contract through its SSH helper:

```sh
python3 -B workers/sand3d/ssh-render.py renderer-host design.py render-output
```

Add `--key PATH` before the target when the worker uses a dedicated identity.
The helper sends only the bounded source and reads the two verified artifacts.
The SSH account runs a fixed, local renderer command. Each SSH render job ends
with its connection.

## Limits

The container runs as UID and GID 65532 with all capabilities dropped and a
read-only root filesystem. It has no network and uses bounded temporary memory
for job files. The renderer sets limits of two CPU cores, 1.5 GiB RAM, 96 PIDs,
and 130 seconds of Blender execution. The worker accepts at most 256 KiB of
source. It validates GLB and PNG framing, rejects GLB resource URIs, and limits
artifacts to 4 MiB for GLB and 2 MiB for PNG. Cancelling a job removes its
container. The Docker host and the operator account remain trusted components.
