# Kubernetes deployment

Run the commands below from the repository root. Replace the registry, image
tag, namespace, node address, and hostname in the examples with values for
your environment.

## Prerequisites

- Docker with Buildx and access to a registry that the cluster can pull from.
- `kubectl` configured for the target cluster and Helm 3.
- Longhorn CSI (`driver.longhorn.io`) for the chart-managed StorageClass, or an
  existing StorageClass supporting `ReadWriteMany` volumes, with enough space
  for bundles and extraction. In a Harvester guest cluster using Harvester CSI,
  configure the Harvester RWX network and a guest StorageClass backed by a host
  RWX StorageClass; disable `persistence.createLonghornStorageClass` and set
  `persistence.storageClass` to the guest StorageClass name. Follow the
  Harvester version's CSI documentation and confirm the NFS client and network
  are available on every node.
- Traefik with its Kubernetes CRD provider, Middleware and IngressRouteTCP
  CRDs, and a TLS-enabled `websecure` entrypoint. The web Ingress hostname
  must resolve to Traefik and its certificate must match the hostname.
- A `domain` with wildcard DNS resolving `sim-gui.<domain>` and simulator
  hostnames to Traefik. Simulator connections use port 443 and TLS passthrough;
  `simulatorIngress.entryPoint` defaults to `websecure` and
  `simulatorIngress.ingressClass` defaults to `traefik`. Match the class to
  the Traefik Kubernetes CRD provider's configured ingress class.
- Permission for the server service account to manage the chart's resources,
  including Pods.

The chart uses one server replica and a shared RWX PVC. The scheduler may place
server, simulator, and editor Pods on different nodes. The server and simulator
images use UID/GID 1000 and the PVC must be writable by that UID/GID.
Set `persistence.accessMode=ReadWriteOnce` to use an RWO PVC instead; simulator
and editor Pods are then pinned to the server's node.

The existing PVC's access mode cannot be changed in place by a Helm upgrade.
For RWX testing, use a new release or namespace and an RWX-capable StorageClass.
Do not delete the existing PVC or PV without first deciding how to retain its data.
RWX alone does not make the server safe for multiple replicas: the JSON store
uses process-local metadata snapshots. The chart keeps one desired replica,
but its RollingUpdate strategy temporarily runs old and new Pods together.
Avoid writes and uploads during updates until the complete multi-Pod flow is verified.
The HTTP readiness probe checks `/api/healthz` after server initialization, but does
not check external dependencies. During termination the server continues
serving for 10 seconds before shutdown to allow endpoint updates to propagate;
the Pod has a 45-second termination grace period, including that wait and the
server's 10-second graceful shutdown. These measures reduce disruption but do
not guarantee uninterrupted service or preserve all long-running connections.
Deploy a server image that includes this endpoint with the updated chart;
older images cannot pass the readiness probe.
With RWO storage, rollout can stall if the replacement Pod is scheduled on a
different node and the volume cannot be attached there.

### Redis integration

The Kubernetes server requires the state Redis instance for workspace and
resumable-upload coordination. The chart provisions separate state and cache
Redis instances. OAuth identity, admin storage snapshots, executor outputs and
upload verification fingerprints use the cache instance, and fall back to
their sources if it is unavailable. Executor invalidation generations and
completed AI chat history use the state instance. Redis evicts cache entries
globally using `redis.cacheMaxMemoryMB`; `cache.maxMemoryMB` limits each executor
result rather than a user's total cache usage in Kubernetes (`0` disables
executor caching). Executor invalidation clears the owner's entire executor
cache. Workspace operations also bypass that owner's executor cache until they
finish. If a Pod crashes or Redis is unavailable during cleanup, the bypass
persists until the next successful operation on the affected workspace.
If `redis.enabled` is disabled, the
chart does not configure the required Redis addresses and the Kubernetes server
will fail to start.
The cache instance evicts entries when full; the state instance does not evict
keys. Both are single-replica and in-memory: restarting Redis loses its data,
including active locks and AI conversations. A process that loses its lock may continue filesystem
writes. They have no authentication or transport encryption; the chart adds an
ingress NetworkPolicy that requires an enforcing network plugin. Do not use
these instances where untrusted workloads can reach them.

### Workspace metadata backend (`state.backend`)

By default the server keeps workspace metadata in per-user `data.json` files on
the data volume (`state.backend: json`). Setting `state.backend: crd` stores it
in Kubernetes custom resources instead, so the metadata no longer depends on one
Pod's files:

| Resource | Content |
| --- | --- |
| `Workspace` | one per user workspace, including its versions |
| `WorkspaceShare` | one per owner, workspace and recipient |
| `UserProfile` | one per GitHub user: public numeric ID and login |
| `UploadSession` | full resumable-upload metadata, chunk digests, status, expiry and import result |

Bundle contents, extracted data, editor files and upload chunk contents stay on
the RWX volume.
Credentials, kubeconfig contents and bundle data are never written to a custom
resource. Updates use `resourceVersion` conflict detection with bounded retries,
and authorization is decided from the resource's `spec` rather than labels.

Before enabling it:

- With `state.installCRDs: true` the server creates or updates
  the four CRDs every time it starts, so a new server version brings its
  schema with it and a failure stops startup. This adds a ClusterRole with
  `create` on CustomResourceDefinitions and `get`/`update` on only the four
  sim-gui CRDs. Only schema and annotations are reconciled; stored objects are
  never touched.
- To manage CRDs with Helm instead, set `state.installCRDs: false` and install
  the separate `sim-gui-crd` chart first
  (`helm upgrade --install sim-gui-crd ./deploy/sim-gui-crd --namespace sim-gui`).
  Do not use both on the same cluster: Helm refuses to adopt CRDs the server
  created.
- The CRD manifests are generated from the Go types in
  `pkg/apis/simgui/v1alpha1` by `make generate` (embedded in the server and
  copied to `deploy/sim-gui-crd`); do not edit them by hand. They carry
  `helm.sh/resource-policy: keep` and are never deleted automatically, so
  workspace metadata survives an uninstall. Delete them manually only when the
  data is no longer needed.
- The server's Role gains `get/list/create/update/delete` on those resources,
  `watch` on upload sessions and Lease access in its own namespace.
- **Existing JSON data is not imported.** After switching, users no longer see
  workspaces from `data.json` or shares from `workspace-shares.json`; their
  files remain on the volume. Back up `/data/users` first, and ask users to
  re-upload what they need. Switching back to `json` shows the old files again.

Resumable upload file lists, chunks and import results remain on the volume.
For the CRD backend, a Lease-elected Wrangler controller watches upload sessions,
reconciles existing sessions on startup and requeues active sessions approximately
every 10 seconds. It records advisory chunk counts and bytes in
the CR and dispatches imports after completion is requested. The progress scan
checks filenames and sizes, not content digests; upload queries and completion
still perform their existing verification. A process interruption after an
import is claimed is marked failed once the claim expires; check the workspace
and upload again rather than automatically taking over the import.

The controller does **not** yet reconcile simulator desired state or fence
filesystem operations. The import heartbeat does not prevent an old process
from continuing after its claim expires.
Quota reservations, chunk publication and cleanup are serialized by an
owner-scoped Redis lock; imports also use a separate per-session lock. Their
cross-Pod behavior and leader transitions still need cluster validation. Keep
`replicas: 1` and avoid writes during RollingUpdate overlap until the complete
multi-Pod flow has been verified.

### Longhorn RWX StorageClass

By default, the chart creates and uses a non-migratable StorageClass named
`sim-gui-longhorn-rwx` for Longhorn's NFS-backed RWX volumes. Installing it
requires cluster-scoped permission to create StorageClasses. StorageClasses are
cluster-scoped, so other Helm releases must either use a different
`persistence.storageClass` name or set `persistence.createLonghornStorageClass`
to `false` to use an existing class without taking ownership. For example:

```yaml
persistence:
  createLonghornStorageClass: false
  storageClass: guest-rwx
```

The chart-managed class does not change the cluster's default StorageClass or
existing PVCs. It requests three Longhorn replicas and has `reclaimPolicy:
Delete`: deleting a PVC may delete its backing volume and data. Adjust the
template before installation if needed. Helm keeps the StorageClass on uninstall
because the PVC is also kept; remove it manually only when no PVC needs it. A
pre-existing PVC cannot be switched to this StorageClass in place; create a new
PVC for testing. Verify that the mounted volume is writable by UID/GID 1000,
since RWX does not guarantee filesystem permissions.

## Optional dashboard AI assistant

The Kubernetes chart can run the Pi agent as a sidecar. Build and push both
the sim-gui image and the separate sidecar image to a registry reachable by
the cluster:

For example, build and push the sidecar for an amd64 cluster (adjust the
platform to match your cluster):

```bash
make docker-build-ai-agent REGISTRY=registry.example.com/team TAG=v1 PUSH=true
```

Enable the assistant with Helm values (alongside the normal sim-gui image
settings):

```yaml
ai:
  enabled: true
  image:
    repository: <registry>/sim-gui-pi
    tag: <tag>
  ollamaURL: http://<ollama-service>:11434/v1
  model: <tool-capable-model>
```

The Ollama endpoint must expose its OpenAI-compatible API and be reachable
from the Pod; pull the configured model into Ollama separately. Use an
endpoint trusted to receive user questions and diagnostic results. Plain
HTTP is not encrypted. This first version does not configure Ollama
authentication. Changes to model settings require a Pod restart.

AI conversations are stored in the state Redis instance and can continue on
another server Pod without sticky sessions. Only completed turns are saved;
an interrupted streaming reply may be lost, or may have completed before the
client disconnected. A busy session is locked across Pods. Conversations expire
after 30 minutes of inactivity and are lost if state Redis restarts. If a Pod
crashes during a turn, its session can remain reserved for up to 41 minutes
from the start of that turn. Conversation history and diagnostic tool results
are stored in Redis without encryption.

### GitHub Copilot

Instead of Ollama, the sidecar can use one shared GitHub Copilot account.
Set `ai.provider` to `github-copilot` and `ai.model` to a model ID supported
by both the installed Pi version and the account. When `ai.provider` is
omitted, the chart selects `ollama`. The sidecar needs outbound
HTTPS access to GitHub and the Copilot API.

Build and push a new sidecar image, then upgrade the release (replace the
image tag and model ID with your choices):

```bash
make docker-build-ai-agent REGISTRY=registry.example.com/team TAG=v1 PUSH=true
helm upgrade sim-gui ./deploy/sim-gui --namespace sim-gui --reuse-values \
  --set-string ai.image.repository=registry.example.com/team/sim-gui-pi \
  --set-string ai.image.tag=v1 \
  --set-string ai.provider=github-copilot \
  --set-string ai.model=gemini-3.8-flash
```

The example model must be available to your account; it is only an initial
choice for starting the Pod. After rollout, a Kubernetes administrator signs
in from their terminal (replace the kubeconfig and namespace as appropriate):

```bash
kubectl --kubeconfig ~/.kube/config-1.3.0 -n sim-gui \
  rollout status deployment/sim-gui
kubectl --kubeconfig ~/.kube/config-1.3.0 -n sim-gui \
  exec -it deployment/sim-gui -c pi-agent -- \
  env HOME=/var/lib/pi-auth \
  PI_CODING_AGENT_DIR=/var/lib/pi-auth/credentials \
  /app/node_modules/.bin/pi auth login github-copilot --no-browser
```

Leave the enterprise-domain prompt blank for github.com. Open the displayed
GitHub URL, enter the device code and authorize the login. Do not send the
code or credential in chat. During login, the Pi SDK automatically attempts
to enable account models whose policy is unconfigured. List models supported
by the installed Pi version and available to the account:

```bash
kubectl --kubeconfig ~/.kube/config-1.3.0 -n sim-gui \
  exec deployment/sim-gui -c pi-agent -- \
  env HOME=/var/lib/pi-auth \
  PI_CODING_AGENT_DIR=/var/lib/pi-auth/credentials \
  /app/node_modules/.bin/pi --list-models github-copilot
```

Select a different model with a Helm upgrade if needed:

```bash
helm upgrade sim-gui ./deploy/sim-gui --namespace sim-gui --reuse-values \
  --set-string ai.model=gemini-3.8-flash
```

Replace the example ID with one from the displayed list. Model changes restart
the Pod. Without login, dashboard chat reports an authentication error. Account
policies, model availability and premium request charges are governed by GitHub.

The sidecar stores the OAuth credential in a mode-0600 file on a memory-backed
`emptyDir`, and Pi refreshes it on use. The volume survives a container restart
within the same Pod, but its contents are deleted when the Pod is replaced or
removed. Sign in again after a rollout or other Pod replacement. This is not a
Kubernetes Secret; restrict Kubernetes API, node and Pod-exec access to trusted
administrators. The account and its quota are shared by dashboard users; local
auth mode does not isolate users.

To remove the local credential, run:

```bash
kubectl --kubeconfig ~/.kube/config-1.3.0 -n sim-gui \
  exec deployment/sim-gui -c pi-agent -- \
  env HOME=/var/lib/pi-auth \
  PI_CODING_AGENT_DIR=/var/lib/pi-auth/credentials \
  /app/node_modules/.bin/pi auth logout github-copilot
```

Neither removing the Pod nor logging out revokes the authorization on GitHub;
revoke it separately in GitHub account settings. A credential PVC created by
an earlier chart may still be retained and contain credentials; review and
remove it separately when no longer needed. To return to Ollama, set
`ai.provider=ollama`, `ai.model` and `ai.ollamaURL` in a Helm upgrade.

Questions and tool results are sent to GitHub Copilot and its model providers.
Only use information authorized for external processing; test with fictional
or de-identified data, not real support bundles or credentials.

The chat is disabled by default and is not available in Docker runtime.
Sessions are scoped to the logged-in user and saved in state Redis;
the Clear button, a 30-minute idle timeout, or a state Redis restart ends them. Closing
the window or refreshing the page keeps the session, and the browser's
`localStorage` keeps the question and answer text for up to 30 minutes on that
browser (shared browsers can show it to the next user until then). A page
refresh during an answer interrupts the stream but retains the last completed
turn. At most four sessions per user scope and 64 per installation are supported. The agent
only exposes a whitelist of workspace, VM inventory and diagnostic tools;
it cannot import bundles, start simulators, export kubeconfigs or run shell
commands. Tool calls are limited to 100 per message and runs to ten minutes.
Conversations are limited to 100 messages and approximately 20 MiB of
questions, answers and tool results; reaching the limit requires a new session.

The sidecar listens on Pod-local `127.0.0.1:8765` with no service-to-service
authentication. Other processes sharing the Pod network can access it;
do not place untrusted containers in the Pod. No Kubernetes Service or
Ingress exposes the sidecar. Use OAuth mode when multiple users need
separate data; local auth mode uses a shared `local` scope.

## One-time setup

1. Select the intended cluster and sign in to your registry:

   ```bash
   kubectl config current-context
   docker login
   ```

   Configure registry pull credentials on the cluster separately if the images
   are private; `docker login` only authenticates the local build/push.

2. Create the namespace:

   ```bash
   kubectl create namespace sim-gui
   ```

3. Set `domain` in [values.yaml](sim-gui/values.yaml) to a domain with
   wildcard DNS pointing at the Traefik entrypoint; the default
   `192.168.122.100.sslip.io` resolves to `192.168.122.100`. Ensure that
   address is reachable. The chart enables Traefik Ingress at:

   - sim-gui: `https://sim-gui.<domain>/`
   - code-server: `https://sim-gui.<domain>/editor/`

   Traefik strips `/editor` before forwarding to code-server. Use a trusted
   certificate matching the hostname; browsers warn when Traefik's default
   certificate is untrusted or does not match. Set `ingress.className` and
   `ingress.annotations` if your controller uses different settings. Simulator
   hostnames also use `domain`, so its wildcard DNS must cover them.

4. Enable GitHub login for the Ingress to use the editor. Without OAuth the
   application can still run, but the editor is unavailable. Register a GitHub
   OAuth App with the callback `https://sim-gui.<domain>/oauth2/callback`.
   Before installing, prepare the example files in
   [github-oauth-data/](sim-gui/github-oauth-data/):

   - `client-id.example`: template for the GitHub OAuth App client ID.
   - `client-secret.example`: template for the GitHub OAuth App client secret.
   - `cookie-secret.example`: template for a URL-safe base64-encoded random 32-byte value.

   Copy the credential templates to private runtime files, then restrict their
   permissions before replacing the placeholder values:

   ```bash
   cp deploy/sim-gui/github-oauth-data/client-id.example \
     deploy/sim-gui/github-oauth-data/client-id
   cp deploy/sim-gui/github-oauth-data/client-secret.example \
     deploy/sim-gui/github-oauth-data/client-secret
   cp deploy/sim-gui/github-oauth-data/cookie-secret.example \
     deploy/sim-gui/github-oauth-data/cookie-secret
   chmod 600 deploy/sim-gui/github-oauth-data/client-id \
     deploy/sim-gui/github-oauth-data/client-secret \
     deploy/sim-gui/github-oauth-data/cookie-secret
   ```

   Generate the cookie secret directly into its file:

   ```bash
   umask 077
   python3 -c 'import base64, os, sys; sys.stdout.write(base64.urlsafe_b64encode(os.urandom(32)).decode())' > deploy/sim-gui/github-oauth-data/cookie-secret
   ```

   The three credential files must contain only their respective values, with
   no trailing newline. **Never stage or commit the runtime files after adding
   real credentials.** Git does not ignore untracked files automatically, and
   `.gitignore` cannot protect already tracked files. Avoid passing credentials
   as Helm values or command-line literals. The chart's `.helmignore` excludes
   `github-oauth-data/` from Helm packages and releases; it does not prevent
   Git from staging or committing these files.

   Create the Secret:

   ```bash
   kubectl -n sim-gui create secret generic sim-gui-oauth \
     --from-file=client-id=deploy/sim-gui/github-oauth-data/client-id \
     --from-file=client-secret=deploy/sim-gui/github-oauth-data/client-secret \
     --from-file=cookie-secret=deploy/sim-gui/github-oauth-data/cookie-secret

   ```

   Configure the allowlist in a local values file (replace the examples with
   the exact GitHub usernames to allow). Helm creates the ConfigMap whenever
   OAuth is enabled:

   ```yaml
   oauth:
     enabled: true
     configMapName: sim-gui-oauth-users
     githubUsers:
       - user-a
       - user-b
   ```

   Pass that file with `-f /path/to/values.yaml` when installing or upgrading.
   `oauth.githubUsers` is stored in the Helm release; do not put credentials
   in this list. The array must not be empty; invalid usernames and usernames
   longer than 39 characters are rejected. A `busybox:1.37.0` init container
   copies and validates the generated configuration before starting the proxy.
   The cluster must be able to pull both images.

   Enable OAuth when installing or upgrading the chart:

   ```bash
   helm upgrade sim-gui ./deploy/sim-gui --namespace sim-gui --reuse-values \
     -f /path/to/values.yaml --set oauth.enabled=true
   ```

   The image, Secret, and ConfigMap names default to the values in
   `values.yaml`. This command assumes the release is already installed; for a
   new release, add the OAuth settings to the install command below.
   OAuth requires Ingress and a ClusterIP server Service.
   The backend validates the browser session directly with oauth2-proxy and
   obtains the immutable GitHub user ID from `api.github.com`; it never trusts
   a client-supplied identity header. Both services require network access to
   GitHub. Authentication mode is independent of the simulator runtime.
   The `/admin` page is disabled by default. To grant cross-user read access,
   configure a comma-separated list of immutable GitHub numeric user IDs with
   `--set-string admin.githubIDs='101\,202'` on the Helm release. Only an
   authenticated OAuth user whose ID is listed can access the administration
   API; local mode and the unauthenticated MCP bypass cannot access it. The
   page displays GitHub logins (when known; sim-gui saves a user's public login in `users/<id>/profile.json`, containing only the ID and login, the next time they sign in) with their IDs (and the shared `local` scope, if present), workspace names, and support-bundle simulator
   instance counts, and each running simulator's CPU and memory. CPU and memory
   in Kubernetes come from the cluster's metrics-server (`metrics.k8s.io`); if
   it is missing they show as unknown. Failed runtime queries are also shown as
   unknown. It does not count external kubeconfigs or persist metrics.
   The oauth2-proxy container runs as non-root with a read-only root filesystem,
   no Linux capabilities, and the `RuntimeDefault` seccomp profile. Its default
   resource requests are 50m CPU and 64Mi memory, with a 256Mi memory limit;
   tune `oauth.resources` in `values.yaml` for the expected workload.

   To temporarily allow remote MCP clients without OAuth, explicitly enable:

   ```bash
   helm upgrade sim-gui ./deploy/sim-gui --namespace sim-gui --reuse-values \
     --set oauth.allowUnauthenticatedMCP=true
   ```

   **Warning:** anyone who can reach the Ingress can use all MCP tools,
   including importing bundles, starting simulators, and retrieving
   kubeconfigs in the shared `local` scope. Authenticated browser users have
   separate scopes. HTTPS encrypts traffic but does not authenticate MCP clients.
   Restrict network access to trusted clients. `/api`, the web UI, and the
   editor retain OAuth authentication. The bridge's local-file uploads still
   use `/api` and therefore do not work without API authentication. In OAuth
   mode, direct server-path imports are restricted to the current user's data
   directory; use the browser upload for external files.
   Restore MCP OAuth protection with
   `--set oauth.allowUnauthenticatedMCP=false` in a Helm upgrade.

   To update a Helm-managed allowlist, edit `oauth.githubUsers` in the values
   file and upgrade the release:

   ```bash
   helm upgrade sim-gui ./deploy/sim-gui --namespace sim-gui --reuse-values \
     -f /path/to/values.yaml
   kubectl -n sim-gui rollout status deployment/sim-gui-oauth
   ```

   Helm changes the Pod template checksum when the ConfigMap changes,
   triggering a rollout. The running proxy uses a validated snapshot.
   An invalid replacement prevents the new
   Pod from starting, but an existing Pod may continue serving its previous
   allowlist during a rolling update. Check the rollout status and init
   container logs if the new Pod does not become ready.

   oauth2-proxy's GitHub provider requests `user:email` and `read:org` scopes.
   Only the configured usernames are allowed; GitHub authentication alone does
   not grant access. Username matching is case-sensitive. Existing sessions
   can remain valid for up to eight hours after a user is removed from the
   allowlist. To immediately invalidate them, rotate the cookie secret and
   restart the OAuth Deployment. Restart it after changing any Secret value:

   ```bash
   kubectl -n sim-gui rollout restart deployment/sim-gui-oauth
   ```

   The sign-out URL is `/oauth2/sign_out`; this clears the sim-gui session,
   not the user's GitHub session.

   The OAuth chart template is in [sim-gui/templates/oauth/](sim-gui/templates/oauth/),
   and its validation script is in [sim-gui/files/oauth/](sim-gui/files/oauth/).
   To run the local regression tests:

   ```bash
   bash deploy/sim-gui/tests/oauth/oauth-allowlist.sh
   bash deploy/sim-gui/tests/oauth/oauth.sh
   ```

## Build, push, and deploy

After the one-time setup, build and push the server, simulator, and AI agent
images, then install or upgrade the release. For example, with tag `v4`:

```bash
make docker-build REGISTRY=docker.io/jk82421 TAG=v4 PUSH=true

helm upgrade --install sim-gui ./deploy/sim-gui \
  --namespace sim-gui --create-namespace \
  --set-string domain=example.com \
  --set-string image.repository=jk82421/sim-gui \
  --set-string image.tag=v4 \
  --set-string simulatorImage.repository=jk82421/sim-gui-simulator \
  --set-string simulatorImage.tag=v4 \
  --set persistence.createLonghornStorageClass=false \
  --set-string persistence.storageClass=guest-rwx
```

The node IP, registry, and StorageClass above are examples: use your own
reachable node address, registry, and RWX-capable StorageClass. The configured
image tags must match the images you pushed.
For each later release, choose a **new tag** and update it in both commands;
the chart defaults to `image.pullPolicy: IfNotPresent`, so reusing a tag can
leave cached images running. Updating the configured simulator image does not
by itself guarantee that existing simulator Pods are recreated with it. When
AI is enabled, also update `ai.image.repository` and `ai.image.tag`.

Check the rollout and resources:

```bash
kubectl -n sim-gui rollout status deployment/sim-gui
kubectl -n sim-gui get pods,pvc,svc,ingress
```

`REGISTRY` prefixes all three image names and `TAG` defaults to `dev`. With
`PUSH=true`, Buildx pushes images rather than loading them locally; omit it
to use `--load`. After all three builds succeed, `docker-build` lists their
image names and tags. `IMAGE_PLATFORM` defaults to `linux/amd64`. Use
`docker-build-server`, `docker-build-simulator`, or `docker-build-ai-agent`
to build one image, and override `SERVER_IMAGE`, `SIMULATOR_IMAGE`, or
`AI_AGENT_IMAGE` when needed. The server and simulator Dockerfiles define a
`KUBECTL_VERSION` build argument. The AI agent is deployed only when
`ai.enabled` is set, even though its image is built by `docker-build`.
The simulator image extends `rancher/support-bundle-kit:master-head`; pin and
maintain image versions appropriate for your environment.

## Access and operation

- To use port-forwarding instead of Ingress, disable it with
  `--set ingress.enabled=false`, then run
  `kubectl -n sim-gui port-forward service/sim-gui 8080:8080` and open
  `http://localhost:8080`. The Node Explorer editor is served through Ingress
  at `/editor/`, so it is unavailable without both Ingress and OAuth.
- For remote MCP imports from a client computer, use the local
  `sim-cli mcp-bridge` as described in the [MCP guide](../README.md#import-local-bundles-into-a-remote-server).
  Direct HTTP MCP import paths are on the server, not the client. When OAuth
  is enabled, MCP clients do not automatically reuse the browser session. For
  temporary cookie-based access, configure the bridge's `--header-file` with
  the oauth2-proxy session cookie; this is not standard MCP OAuth. The optional
  unauthenticated MCP ingress allows MCP tool calls but not bridge uploads
  through the protected `/api` endpoint; token-based access is not included
  in this stage.
- Download kubeconfig through the UI or REST API for use on your computer.
  `sim_get_kubeconfig` writes its file inside the server Pod.
  Simulator kubeconfigs skip server certificate verification because the
  simulator certificate does not match its public hostname. This permits
  server impersonation; use only on a trusted network. Client certificate
  authentication remains enabled. Runtime-cluster kubeconfigs retain their
  original TLS settings.
- The PVC is retained when the chart is uninstalled. Delete it manually only
  when the stored workspace data is no longer needed.

Simulator startup reloads the bundle and regenerates credentials; download a
fresh kubeconfig after a stop/start or Pod recreation. Changes made directly
to the simulator API are not guaranteed to survive. Stopping a simulator retains
its ClusterIP Service and TCP route; cleaning removes its Deployment, Service,
route, and simulator state but preserves the bundle.

The Kubernetes runtime has been smoke-tested with a synthetic bundle on one
Harvester/Longhorn cluster; other configurations and real bundles need further
validation. RWX availability and recovery depend on the storage provider and
network; test cross-node access, Pod replacement, and storage failure with the
actual Harvester and CSI driver versions before relying on them.

**Security:** OAuth is disabled by default. In OAuth mode the backend verifies
sessions even for direct Service/Pod requests, except for the explicitly
enabled unauthenticated MCP bypass. The shared editor has no password and
requires OAuth at the Ingress, but its ClusterIP Service and Pod do not perform
authentication. Restrict direct cluster network access to the editor Service
and Pod, and restrict Kubernetes API access (including port-forward and exec)
to trusted users. The shared editor permits authenticated users to read and
modify one another's files, and its open-file operation may target any active
shared editor window; directories do not provide tenant security. Opening an
editor initially selects the current user's requested workspace and version,
not all of their workspaces. Simulator TCP routes bypass website OAuth and
authenticate clients with simulator certificates; SNI is routing, not
authorization.

User data is stored in `/data/users/<user-key>/`; editor files are under
`/data/code-server-project/<user-key>/<workspace>/<version>/`.

Local Docker installations also bind-mount `<data-dir>/code-server-project`
into the shared editor. An existing editor container with a different mount is
left untouched and must be replaced manually before starting the new editor.
