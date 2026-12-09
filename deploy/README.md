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

3. The default hostname `sim-gui.192.168.122.100.sslip.io` resolves to
   `192.168.122.100`. Ensure that address is reachable and points to the
   Traefik entrypoint, or set `ingress.host` to your own hostname. The defaults
   in [values.yaml](sim-gui/values.yaml) enable Traefik Ingress at:

   - sim-gui: `https://sim-gui.192.168.122.100.sslip.io/`
   - code-server: `https://sim-gui.192.168.122.100.sslip.io/editor/`

   Traefik strips `/editor` before forwarding to code-server. Use a trusted
   certificate matching the hostname; browsers warn when Traefik's default
   certificate is untrusted or does not match. Set `ingress.className` and
   `ingress.annotations` if your controller uses different settings.

4. Optional: enable GitHub login for the Ingress. Register a GitHub OAuth App
   with the callback `https://<ingress.host>/oauth2/callback`. Before installing,
   prepare the example files in [github-oauth-data/](sim-gui/github-oauth-data/):

   - `client-id.example`: template for the GitHub OAuth App client ID.
   - `client-secret.example`: template for the GitHub OAuth App client secret.
   - `cookie-secret.example`: template for a URL-safe base64-encoded random 32-byte value.
   - `oauth-users.yaml`: ConfigMap containing the allowed GitHub usernames.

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

   Replace the example usernames in `oauth-users.yaml` with the exact GitHub
   usernames to allow, then create the Secret and ConfigMap:

   ```bash
   kubectl -n sim-gui create secret generic sim-gui-oauth \
     --from-file=client-id=deploy/sim-gui/github-oauth-data/client-id \
     --from-file=client-secret=deploy/sim-gui/github-oauth-data/client-secret \
     --from-file=cookie-secret=deploy/sim-gui/github-oauth-data/cookie-secret

   kubectl apply -f deploy/sim-gui/github-oauth-data/oauth-users.yaml
   ```

   The ConfigMap key `oauth2-proxy.cfg` contains a TOML `github_users` array.
   Use one double-quoted username per line, with commas between usernames;
   the last comma is optional. Blank lines and comments are allowed. The
   array must not be empty; invalid usernames, additional configuration keys,
   and usernames longer than 39 characters are rejected. A missing ConfigMap
   or key prevents the Pod from starting. A `busybox:1.37.0` init container
   copies and validates the configuration before starting the proxy. The
   cluster must be able to pull both images.

   Enable OAuth when installing or upgrading the chart:

   ```bash
   helm upgrade sim-gui ./deploy/sim-gui --namespace sim-gui --reuse-values \
     --set oauth.enabled=true \
     --set-string oauth.existingSecret=sim-gui-oauth \
     --set-string oauth.image=quay.io/oauth2-proxy/oauth2-proxy:v7.15.6 \
     --set-string oauth.existingConfigMap=sim-gui-oauth-users
   ```

   The explicit image, Secret, and ConfigMap settings ensure upgrades using
   `--reuse-values` also work with releases created before these values
   existed. This command assumes the release is already installed; for a new
   release, add the OAuth settings to the install command below.
   OAuth requires Ingress and a ClusterIP server Service.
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
   kubeconfigs. HTTPS encrypts traffic but does not authenticate MCP clients.
   Restrict network access to trusted clients. `/api`, the web UI, and the
   editor retain OAuth authentication. The bridge's local-file uploads still
   use `/api` and therefore do not work without API authentication.
   Restore MCP OAuth protection with
   `--set oauth.allowUnauthenticatedMCP=false` in a Helm upgrade.

   To update the allowlist, edit the YAML and apply the ConfigMap, then
   restart the OAuth Deployment:

   ```bash
   kubectl apply -f deploy/sim-gui/github-oauth-data/oauth-users.yaml
   kubectl -n sim-gui rollout restart deployment/sim-gui-oauth
   kubectl -n sim-gui rollout status deployment/sim-gui-oauth
   ```

   The running proxy uses a validated snapshot; ConfigMap edits do not take
   effect until a Pod is restarted. An invalid replacement prevents the new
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
  Direct HTTP MCP import paths are on the server, not the client. When OAuth
  is enabled, remote MCP clients and the bridge do not yet support login and
  receive HTTP 401 by default. The optional unauthenticated MCP ingress allows
  MCP tool calls but not bridge uploads through the protected `/api` endpoint;
  token-based access is not included in this stage.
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

**Security:** OAuth is disabled by default and protects only requests through
the configured Ingress. sim-gui has no built-in authentication: direct
Service/Pod access and Kubernetes port-forwarding bypass OAuth. Restrict access
to the cluster network and Kubernetes API to trusted users. The editor
continues to require its password and can still be reached through its
NodePort. The allowlist does not isolate users or their workspace data. Use a
trusted TLS certificate; ignoring certificate errors permits interception even
on an internal network.
