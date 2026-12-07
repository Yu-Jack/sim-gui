# Kubernetes deployment

Run the commands below from the repository root. Replace the registry, image
tag, namespace, node address, and hostname in the examples with values for
your environment.

## Prerequisites

- Docker with Buildx and access to a registry that the cluster can pull from.
- `kubectl` configured for the target cluster and Helm 3.
- A Longhorn storage class (`harvester-longhorn` by default) that supports
  `ReadWriteOnce` volumes, with enough space for bundles and extraction.
- Traefik with its Kubernetes CRD provider, Middleware CRD, and a TLS-enabled
  `websecure` entrypoint if using the default Ingress. The Ingress hostname
  must resolve to Traefik and its certificate must match the hostname.
- A node IP or DNS name reachable from user computers for simulator NodePorts.
  This address is still required when using Ingress: exported kubeconfigs
  connect to `<nodeHost>:<NodePort>`.
- Permission for the server service account to manage the chart's resources,
  including Pods. The namespace must allow the root init and cleanup Pods
  used to handle simulator state ownership.

The chart uses one server replica and a shared RWO PVC. Server, simulator,
and editor Pods are scheduled on the same node. The server and simulator
images use UID/GID 1000 and the PVC must be writable by that UID/GID.

## One-time setup

1. Select the intended cluster and sign in to your registry:

   ```bash
   kubectl config current-context
   docker login
   ```

   Configure registry pull credentials on the cluster separately if the images
   are private; `docker login` only authenticates the local build/push.

2. Create the namespace and code-server password Secret. Store a non-empty
   password in a private file **without a trailing newline**, outside the
   repository, then create the Secret:

   ```bash
   kubectl create namespace sim-gui
   kubectl -n sim-gui create secret generic sim-gui-editor \
     --from-file=password=/path/to/password-file
   ```

   The file contains just the password, not `password=...`. Use a different
   Secret name with `--set-string codeServer.existingSecret=NAME` if needed.
   The Secret must already exist in the release namespace before the editor
   starts. If changing the password later, update the Secret and restart the
   editor Pod so it receives the new value.

3. Configure DNS for `sim-gui.internal` to resolve to the Traefik entrypoint,
   or set `ingress.host` to your own hostname. The defaults in
   [values.yaml](sim-gui/values.yaml) enable Traefik Ingress at:

   - sim-gui: `https://sim-gui.internal/`
   - code-server: `https://sim-gui.internal/editor/`

   Traefik strips `/editor` before forwarding to code-server. Use a trusted
   certificate matching the hostname; browsers warn when Traefik's default
   certificate is untrusted or does not match. Set `ingress.className` and
   `ingress.annotations` if your controller uses different settings.

## Build, push, and deploy

After the one-time setup, build and push both images, then install or upgrade
the release. For example, with tag `v4`:

```bash
make docker-build REGISTRY=docker.io/jk82421 TAG=v4 PUSH=true

helm upgrade --install sim-gui ./deploy/sim-gui \
  --namespace sim-gui --create-namespace \
  --set-string nodeHost=192.168.122.61 \
  --set-string image.repository=jk82421/sim-gui \
  --set-string image.tag=v4 \
  --set-string simulatorImage.repository=jk82421/sim-gui-simulator \
  --set-string simulatorImage.tag=v4
```

The node IP and registry above are examples: use your own reachable node
address and registry. Both image tags must match the images you pushed.
For each later release, choose a **new tag** and update it in both commands;
the chart defaults to `image.pullPolicy: IfNotPresent`, so reusing a tag can
leave cached images running. Updating the configured simulator image does not
by itself guarantee that existing simulator Pods are recreated with it.

Check the rollout and resources:

```bash
kubectl -n sim-gui rollout status deployment/sim-gui
kubectl -n sim-gui get pods,pvc,svc,ingress
```

`REGISTRY` prefixes both image names and `TAG` defaults to `dev`. With
`PUSH=true`, Buildx pushes images rather than loading them locally; omit it
to use `--load`. `IMAGE_PLATFORM` defaults to `linux/amd64`. Use
`docker-build-server` or `docker-build-simulator` to build one image, and
override `SERVER_IMAGE` or `SIMULATOR_IMAGE` when needed. Both Dockerfiles
define a `KUBECTL_VERSION` build argument.
The simulator image extends `rancher/support-bundle-kit:master-head`; pin and
maintain image versions appropriate for your environment.

## Access and operation

- To use port-forwarding instead of Ingress, disable it with
  `--set ingress.enabled=false`, then run
  `kubectl -n sim-gui port-forward service/sim-gui 8080:8080` and open
  `http://localhost:8080`. Without Ingress, the editor uses a separate
  password-protected HTTP NodePort.
- For remote MCP imports from a client computer, use the local
  `sim-cli mcp-bridge` as described in the [MCP guide](../README.md#import-local-bundles-into-a-remote-server).
  Direct HTTP MCP import paths are on the server, not the client.
- Download kubeconfig through the UI or REST API for use on your computer.
  `sim_get_kubeconfig` writes its file inside the server Pod.
- The PVC is retained when the chart is uninstalled. Delete it manually only
  when the stored workspace data is no longer needed.

Simulator startup reloads the bundle and regenerates credentials; download a
fresh kubeconfig after a stop/start or Pod recreation. Changes made directly
to the simulator API are not guaranteed to survive. Stopping a simulator retains
its NodePort; cleaning it removes its Deployment, Service, and simulator state
but preserves the bundle. Cleaning older root-owned state may create a
temporary root cleanup Pod scoped to that version.

The Kubernetes runtime has been smoke-tested with a synthetic bundle on one
Harvester/Longhorn cluster; other configurations and real bundles need further
validation. Recovery after node failure is not guaranteed because the RWO
volume may remain attached to the old node.

**Security:** sim-gui has no built-in authentication. Expose it only on a
trusted network; OAuth is not included. Do not disable TLS verification except
for trusted internal testing.
