# Admin panel chart

Installs the in-cluster administration panel: the Go API that manages the host
PostgreSQL and MongoDB services and reads the cluster, the web panel an operator
signs in to, a console for managing the whole lab from a terminal, and —
optionally — the assistant that answers questions about it.

It is a separate chart from [platform](../platform/README.md) rather than a
section of it. The platform chart installs the cluster's shared services and its
values schema is strict about what it requires; the panel is an application this
repository owns, with its own release cadence and its own version. `ansible/README.md`
draws the same line: a custom chart belongs here when an application owned by this
repository has a cohesive set of configurable Kubernetes resources.

## What it installs

| Resource | Notes |
| --- | --- |
| `Deployment/admin-api` | Unprivileged, read-only root filesystem, distroless image. **Two replicas** — see below |
| `PodDisruptionBudget/admin-api` | `minAvailable: 1`, emitted only above one replica |
| `Service/admin-api` | ClusterIP on port 80 |
| `ServiceAccount/admin-api` | The API's identity, and what the read-only ClusterRole is bound to |
| `ClusterRole` + binding | Read-only cluster access for the API — see below |
| `HTTPRoute/admin-api` | **Disabled by default** — see below |
| `Deployment/admin-web` | The panel. No ServiceAccount token: it asks the API. **Two replicas** — see below |
| `PodDisruptionBudget/admin-web` | `minAvailable: 1`, emitted only above one replica |
| `Service/admin-web` | ClusterIP on port 80 |
| `HTTPRoute/admin-web` | Enabled — a panel nobody can reach is not a panel |
| `Deployment/admin-agent` | **Disabled by default.** One replica, `Recreate` — see below |
| `Service/admin-agent` | ClusterIP on port 80. No route: the panel proxies to it |
| `PersistentVolumeClaim/admin-agent-data` | The agent's memory and workspace, on the NFS class |
| `Deployment/admin-console` | The console: a `gate` and a `shell`. One replica, `Recreate`. **Holds cluster-admin** — see below |
| `Service/admin-console` | ClusterIP on 8080, the gate's port. Reached through the panel's route at `/console/socket` |
| `ServiceAccount/admin-console` | The console's identity, and the only subject of the cluster-admin binding |
| `ClusterRoleBinding` to `cluster-admin` | `<release>-console-admin` |
| `PersistentVolumeClaim/admin-console-home` | The console's home directory, `/home/lab`, on the NFS class |
| `ConfigMap/admin-console-ssh` | The `admin.console.hosts` ssh_config; only when the list is non-empty |

The images always carry the same version, and **a values file normally names no
version at all**. `admin.image.tag` defaults to the chart's own `appVersion`,
which is the version the images were published under — one release builds every
image and packages the chart, and every one of them gets the release tag
with the `admin-v` prefix stripped. So installing chart `1.5.0` runs the `1.5.0`
images by construction rather than because somebody remembered a second number,
and release-please keeps `Chart.yaml` in step so this holds for a checkout too.

Set `admin.image.tag` only to run something the chart was not released with — a
branch build, say. There is one key rather than one per image because a per-component tag
could only ever express a mistake; each component keeps its own
`image.repository` and `image.pullPolicy`, which genuinely differ, and naming a
`tag` beside one of those is refused by the schema rather than ignored.

`latest` is refused twice over: once in `values.schema.json`, and again in
`_helpers.tpl` because the schema never sees a tag that arrives through
`appVersion`.

## Where the chart is published

Each release publishes the chart to two places, and the images to one. Every
artifact carries **one version**: the release tag with the `admin-v` prefix
stripped, so `admin-v1.5.0` publishes chart `1.5.0` and images `1.5.0`. That
single number is what `admin.image.tag` defaults to.

| Location | Readable by | Published from |
| --- | --- | --- |
| `oci://ghcr.io/eetr-ai/charts/home-lab-admin` | anyone | `.github/workflows/release-please.yml` |
| `oci://us-west1-docker.pkg.dev/PROJECT/home-lab/home-lab-admin` | the lab's Google project | `cloudbuild.yaml` |

The difference that matters is who can read them, and it is why the public copy
exists. **The panel installs charts through the Helm SDK inside its own pods, and
has no registry credential.** The node-level key
`ansible/roles/registry_credentials` writes belongs to the kubelet: it authenticates
image pulls and is never handed to a process in a pod. So the Artifact Registry
copy — private — cannot be fetched by the panel, and a deployment declared against
it fails when it tries to pull the chart. The GHCR copy is public and needs no
credential, which is what lets the panel upgrade itself.

The images stay in Artifact Registry and are unaffected by any of this: those are
pulled by the kubelet, which does hold the credential. Only the chart needed a
public home.

> **First publish only.** A new GHCR package is private until somebody says
> otherwise. After the first release that pushes it, open the package under the
> organisation's Packages tab and set its visibility to public — otherwise the
> panel gets the same anonymous-token `403` the private registry gives, and the
> symptom looks identical to no chart having been published at all.

The templates are folded by component rather than by resource kind, the same way
the Go code is:

```text
templates/
  _helpers.tpl
  api/    deployment.yaml service.yaml httproute.yaml serviceaccount.yaml pdb.yaml
          rbac.yaml rbac-deploy.yaml rbac-jobs.yaml
  web/    deployment.yaml service.yaml httproute.yaml pdb.yaml
  agent/  deployment.yaml service.yaml pvc.yaml
```

Helm walks the directory, so nesting costs nothing and everything one half of the
panel needs is in one place.

## The RBAC files, and which identity holds what

Worth knowing before reading any of them, because the split is the whole security
story of the Helm feature.

| File | Identity | Reach |
| --- | --- | --- |
| `rbac.yaml` | `admin-api` | Cluster-wide, almost entirely read-only. Reading the cluster; two write verbs for restart and scale. |
| `rbac-deploy.yaml` | `admin-api` **and** `admin-helm-job` | Split in three. Two ClusterRoles nothing binds cluster-wide — `secrets` `get`/`list`/`watch` plus `create`/`update` for the API, everything a deploy needs for the Job — granted one namespace at a time by a RoleBinding the panel creates when that namespace is enrolled. Plus the small enrolment grant, which is the one thing here bound cluster-wide. |
| `rbac-jobs.yaml` | `admin-api` | `batch/jobs` `get`/`list`/`watch`/`create`, in the release namespace only. |
| `console/rbac.yaml` | `admin-console` | `cluster-admin`, cluster-wide. Nothing else in the chart is bound to it — see [The console](#the-console). |

**Enrolment replaced the per-namespace Roles**, and it is worth knowing why. A
`Role` needs a concrete `metadata.namespace`, which Helm only knows at render
time, so the grants used to be rendered per entry in a values list — and adding a
namespace meant reinstalling this chart and restarting the API's pods, in the
middle of the workflow the feature exists for. A `RoleBinding` onto a
`ClusterRole` has neither problem: the rules are written once, the reach is still
one namespace per binding, and the panel can create one at runtime.

State the cost plainly: the API can enrol any namespace that is not protected, so
its eventual reach is every unprotected namespace's Secrets — the same as the
cluster-wide grant this replaced. What differs is that it is not standing.
Enrolling leaves two named objects behind, a namespace nobody enrolled is one the
panel cannot read, and `kubectl get rolebindings -A` is the whole audit. What
bounds it is `bind` on those two ClusterRoles **by name**: Kubernetes refuses any
other `roleRef`, so the panel cannot hand out a grant this chart did not write.
`get` and `delete` on RoleBindings name the same two objects, so revoking reaches
only what enrolling created — it is not a way to remove anybody else's binding.

Every Helm mutation runs as a Kubernetes Job in the panel's own namespace, so the
deploy grant belongs to `admin-helm-job` and exists for the lifetime of one
operation. The API cannot delete a Secret anywhere, and can create or update one
only in a Helm-managed namespace — that is the credential-installing route, and
it is the only thing the API writes to a Secret. It can write nothing else in a
Helm-managed namespace at all. Its other writes are the two in `rbac.yaml` —
`patch` on Deployments and StatefulSets, which is how a workload is restarted,
and `update` on their `scale` subresource, which is how its replica count
changes.

The Secret write is worth weighing on its own, since it is the one grant here
that the API holds rather than the Job. It reaches only namespaces this panel
already manages, where it could already *read* every Secret and therefore already
knew every credential; what it adds is the ability to overwrite one, which breaks
a workload rather than exposing anything new. There is no `delete` and no
`patch`.

**Read the warning at the top of `rbac-jobs.yaml` before treating that as
containment.** Kubernetes does not check whether the creator of a Job may run as
the Job's ServiceAccount, so `create` on a Job here is, in reach, equivalent to
holding the deploy grant. What changed is that the API's long-lived pods no longer
carry it — a leaked token now buys one audited API call that leaves an object
behind, rather than silent write access to every Secret in every managed
namespace. That is worth having, and it is not a smaller grant.

`admin.api.helm.selfDeploy` is gone. It existed because the RBAC-write verbs were
held by the API's own credential, which made "the panel can hand every permission
it holds to any ServiceAccount" a standing property of it. They belong to a
short-lived Job now, so the flag was deleted rather than defaulted.

## How many of each, and why they differ

The API, the panel and the agent run different replica counts, and the differences are
decisions rather than oversights. "Make them consistent" is the change to resist.

**`admin-api` runs two.** It holds no state: the operator's bearer token comes
with each request, the cluster reads go through the pod's own ServiceAccount, and
database connections are per-request. There is nothing in one process a second
would disagree with. This is availability, not throughput — a panel one operator
uses is not short of capacity — so what it buys is that a drained node or an
OOM-killed pod does not take the API down. Anti-affinity is *preferred* rather
than required, because `required` on a single-node cluster leaves the second
replica `Pending` forever, which turns redundancy into an outage.

The `PodDisruptionBudget` covers voluntary disruption only — a node drain. It
does nothing about a node failing, which is why the count is two rather than one
with a budget. It is not emitted at one replica on purpose: `minAvailable: 1` over
a single replica can never be satisfied, so the drain hangs instead of proceeding.

**`admin-web` runs two, but only because its refresh is coordinated.** It ran one
for a long time, and the reason is what the `admin.redis` block now answers.
Sessions themselves are stateless — the Auth.js cookie is a JWE carrying the
tokens — so more replicas always served requests fine. The token *refresh* is what
did not survive: eetr-auth rotates refresh tokens with OAuth 2.1 reuse detection,
so presenting a superseded one cascade-revokes the family and signs the operator
out everywhere. Two concurrent requests from one browser carry the same cookie —
neither response has returned, so neither can have seen the other's rotation — and
the single-flight collapsing them was an in-process `Map`. Two replicas was two
Maps.

Moving the token somewhere else was never the fix: a cookie has no
compare-and-swap, and it is the *input* to the race rather than a lock on it. The
fix is a shared lock, and the important half is that **the loser of the race must
receive the winner's result** — by the time it is unblocked its own refresh token
is the superseded one, so it cannot simply retry. See
[the assistant's sibling docs](../../admin/web/src/lib/auth/shared-refresh.ts) for
the rules, which are tested against a fake rather than a live Redis.

**Raising `replicas` above one without `admin.redis.enabled` is a render
failure**, not a setting that quietly reintroduces the race.

Redis needs two things from this namespace, and both are the installer's job: a
`admin-redis` Secret holding the same password as the platform chart's (a Secret
is namespaced, so `platform-system`'s cannot be read from here), and the
`home-lab.example/redis-access` label, which is what the platform's NetworkPolicy
admits on.

`admin.redis` sits at the top level rather than under `web` because the API uses
it too. The panel's Redis section (overview, keys, ACL users) reads it with the
same URL and Secret, as `ADMIN_REDIS_URL` and `ADMIN_REDIS_PASSWORD`.

**`admin-agent` runs one, for a different reason** — see [The assistant](#the-assistant).

## Before installing

### Registry access

Nothing to do here, if the cluster was bootstrapped with a registry credential.
The nodes hold it: `ansible/roles/registry_credentials` writes it into the
kubelet's configuration, so every namespace can pull private images without a
Secret of its own. See [the Ansible guide](../../ansible/README.md).

That is a deliberate trade. One credential on each node, rather than a copy in
every namespace that has to be rotated in step. It costs per-namespace scoping —
any pod scheduled on a node can pull anything the key can read — which is why the
key is read-only and bound to a single repository.

If you ever do want one release to pull with its own credential, create a
`kubernetes.io/dockerconfigjson` Secret in its namespace and name it in
`admin.imagePullSecrets`. The installer checks it exists before Helm runs.

### The values file

```bash
cp charts/admin/values.local.yaml.example charts/admin/values.local.yaml
```

Replace the registry path, set the image tag to the version you intend to run, and
fill in the identity provider:

- `admin.api.oidc.issuer` — the OpenID Connect issuer whose tokens the API accepts,
  written exactly as the provider publishes it. It is `required` in the template,
  so leaving it out fails the render: Helm refuses and Kubernetes never sees a
  Deployment. That is the point — the failure lands where you can read it, rather
  than as an unauthenticated API nobody notices.
- `admin.api.oidc.audience` — the value a token must carry in `aud`, normally the
  panel's client id. It is what stops a token minted for another application being
  replayed here. Neither value is a secret; both travel in every authorization
  request, which is why they live in values rather than a Secret.

  It reaches the panel too, as `OIDC_AUDIENCE`, and only the pipeline endpoint
  reads it: a token minted from a CI API key has to name the same audience the API
  checks. One value serves both, because it is one fact — what the API will
  accept — and two places to write it is one place to get it wrong.

The provider's signing keys may be served from a different host than the issuer —
eetr-auth publishes its JWKS on a CDN — so that host has to be reachable from the
cluster.
`values.local.yaml` is ignored. The installer refuses to run while any
`example.invalid` placeholder is still present.

### The database credentials

Each managed service is served only when configured, so a panel with no MongoDB
answers 404 for those routes rather than pretending. Turn one on with
`admin.api.postgres.enabled` / `admin.api.mongo.enabled`, and give it the Secret
holding its connection string.

Both strings carry a superuser password, so they are Secrets created outside Helm
— a values file holding one would end up in Git. The installer checks each exists,
with the key the chart names, before Helm runs.

```bash
kubectl create secret generic admin-postgres --namespace admin \
  --from-literal=dsn='postgres://USER:PASSWORD@HOST:5432/postgres?sslmode=disable' \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl create secret generic admin-mongo --namespace admin \
  --from-literal=uri='mongodb://USER:PASSWORD@HOST:27017/?authSource=admin' \
  --dry-run=client -o yaml | kubectl apply -f -
```

The credentials are the ones `databases/.env` holds — the single superuser account
each server has. `sslmode=disable` and the plain MongoDB URI are correct here:
those servers carry no TLS by design, which `databases/README.md` documents.

There is no second credential for the query consoles: they run as these accounts
too, so whoever may open the panel may run SQL as a PostgreSQL superuser — which
reaches the server's container, not only the database. `databases/README.md` says
exactly how far that goes and what to do if the panel ever has viewers as well as
operators.

Prefer `--from-file` over `--from-literal` if you would rather the connection
string not enter your shell history.

### The panel's identity provider

The panel is a confidential OIDC client of eetr-auth, and it holds the operator's
access token so it can call the API as them — the same way the assistant agent
will later.

Register the client in eetr-auth first (Clients → New Client):

- token endpoint authentication `client_secret_basic`
- scopes `openid profile email`
- redirect URI `https://<admin.web.hostname>/api/auth/callback/eetr`, matched
  exactly — there are no wildcards, and a loopback URI for local development is
  the only exception
- and **grant every operator that client's environment**. eetr-auth answers
  `access_denied` at `/authorize` otherwise, however administrative the account
  is; admins are environment-scoped for OAuth, not exempt.

Then set `admin.web.hostname` and `admin.web.clientId` in the values file, and
create the Secret holding the two values that must not be in Git:

```bash
kubectl create secret generic admin-oidc --namespace admin \
  --from-literal=authSecret="$(openssl rand -base64 32)" \
  --from-literal=clientSecret='THE_CLIENT_SECRET' \
  --dry-run=client -o yaml | kubectl apply -f -
```

`authSecret` seals the session cookie, which is a JWE carrying the operator's
access and refresh tokens — rotating it signs everybody out. `clientSecret` is
what eetr-auth issued when the client was registered, and it is shown once.

`admin.web.writeEmails` narrows who may change anything. Leave it empty and every
operator who can sign in may write, which is right for one person; set it to a
comma-separated list to hand somebody the panel read-only.

`admin.web.replicas` is 2, which `admin.redis` is what makes safe — see
[How many of each, and why they differ](#how-many-of-each-and-why-they-differ).
Raising it with the coordination switched off is a render failure rather than a
setting that reintroduces the race.

### Reading the cluster

On by default, and it needs no credential: in the cluster the pod's own
ServiceAccount is one. The chart creates a ClusterRole and binds it.

Cluster-wide, because the panel's job is to say what is running everywhere and a
Role per namespace would mean editing the chart whenever a namespace is added.

`tests/validate-admin-chart.sh` pins every `(resource, verb)` pair the role grants
and fails the build on any it does not expect — scoped to the rule that granted
it, so it can tell `get` on `nodes` from `get` on `nodes/proxy`, or `patch` on
`deployments/scale` from `patch` on `secrets`. Adding a grant means adding the
pair there in the same change.

### Changing workloads

The role is not read-only any more. It holds four write pairs and no others:

| resource | verb | for |
| --- | --- | --- |
| `apps/deployments` | `patch` | rollout restart |
| `apps/statefulsets` | `patch` | rollout restart |
| `apps/deployments/scale` | `update` | replica count |
| `apps/statefulsets/scale` | `update` | replica count |

Neither operation can create or delete anything, and both are things that already
happen without the panel. What a workload *is* still comes from this repository's
Helm releases.

**Read this before adding another write verb.** `patch` on a Deployment is patch
on *any field of it*. RBAC grants verbs on resources and has no way to express
"only this annotation", so anyone who can reach the restart endpoint could, in
principle, change any Deployment's image, env, `securityContext`, or
ServiceAccount. What actually confines it to a restart is one function in the Go
code — `restartPatch` in `internal/kube/scale.go` — not this role.

Two consequences follow, and both are worth acting on:

- **Set `admin.web.writeEmails`.** An unset allowlist permits every operator who
  can sign in, and the API itself does not authorize per endpoint at all — any
  valid token can restart anything. The allowlist in the panel is the only gate.
- **A `ValidatingAdmissionPolicy`** restricting this ServiceAccount's Deployment
  patches to the `restartedAt` annotation path is the real fix. It is not here
  yet; this note is the record that it should be.

DaemonSets are read but never written. One is sized by the nodes it matches, so
there is no scale subresource to update, and a section that could restart what it
cannot resize would be a confusing half-capability.

Set `admin.api.kubernetes.enabled=false` to serve neither the endpoints nor the
role — for running the API somewhere with no cluster to read.

### Live CPU and memory

The dashboard's usage figures come from `metrics.k8s.io`, which is served by
metrics-server — an optional component the platform chart installs. The grant for
it is unconditional and harmless without it: the panel treats a metrics API that
does not answer as a missing reading, and the dashboard says so for that one
figure rather than failing. Capacity and reservations are read from the core API
and are unaffected.

On k3s, which bundles its own metrics-server, set `metrics-server.enabled=false`
in the platform chart instead of installing a second one — two aggregated API
servers cannot both back the same group.

### Node disk usage

Off by default, and the one grant here worth a deliberate decision.

Node disk usage is in neither the Kubernetes API nor metrics-server, so the only
source is the kubelet's own stats endpoint, reached through the API server's node
proxy. Setting `admin.api.kubernetes.nodeStats.enabled=true` adds `get` on
`nodes/proxy` and sets `ADMIN_KUBERNETES_NODE_STATS` on the pod. That verb reaches
every read endpoint a kubelet serves, including the one that returns files under
`/var/log` on the host. It does **not** permit exec or attach — those need
`create` on the same subresource, which the chart never grants.

Left off, the nodes page reports every other figure and shows the node's
ephemeral-storage allocatable in place of a usage reading, labelled as the
capacity it is.

### The assistant

Off by default, and it costs money per answer, so turning it on is a decision.
It needs one Secret:

```bash
kubectl -n admin create secret generic admin-agent-llm \
  --from-literal=apiKey=sk-or-...
```

...and then `admin.agent.enabled: true` with an image tag. Everything else has a
default: `admin.agent.model` (an OpenRouter model id, vendor-prefixed —
`deepseek/deepseek-v4-flash`), `admin.agent.reasoning`, and
`admin.agent.storage.{className,size}`.

Three things about it are worth understanding before you run it.

**It runs exactly one replica, and that is not an oversight.** The agent is an
[Octo](https://juancavallotti.github.io/octo/) app on Octo's standalone runtime.
Its memory — the working transcript, the recorded conversation history and the
facts it keeps about an operator — lives under `OCTO_STORAGE_DIR` as per-thread
files, so it is durable and survives a restart.

Durable is not the same as shareable. The runtime coordinates those writes only
*within* a process: the per-thread lock is an in-process mutex, leader election
grants unconditionally because there is nothing to elect, and the transcript is
appended with `O_APPEND`, which is not atomic on NFS. The version check guarding a
working-memory write is read-then-write under that same in-process lock, so across
two pods it is a race rather than a compare-and-swap. That is also why the
Deployment is `Recreate`: a rolling update runs two pods against one volume for a
few seconds, which is the same problem for a shorter time.

A store two replicas could share needs the runtime's Kubernetes services module,
and that needs `ORCHESTRATOR_URL` and `NATS_URL` — the whole Octo platform rather
than a component of it.

The claim is `ReadWriteMany` on `nfs-client` anyway, and for a different reason:
the store has to be where the pod lands, so a pod rescheduled onto another node
has to find it. RWX is also what keeps raising the replica count a values change
once there is somewhere shared to put the store, rather than a storage migration
as well. Deleting this PVC leaves the conversations on the export as
`archived-<name>` rather than destroying them — recoverable, but not reclaimed
either.

**It calls the API as whoever is asking.** The panel's own route handler attaches
the signed-in operator's bearer token to every chat request, and the agent's
`admin_api` tool sends it on. So there is no service identity, no
client-credentials grant and no standing token — and the agent can do exactly what
that operator could do from the panel itself, which is the point of doing it this
way.

**That includes changing things**, and it is worth deciding on rather than
discovering: restarting and scaling workloads, creating and dropping databases and
roles, running statements. An earlier version pinned the tool to `GET`, which
withheld half of what the agent is for while withholding nothing an operator could
not already do — the panel's own query consoles are POSTs, so a verb is not a
proxy for "destructive". The prompt and the skills carry the manners instead: say
what you are about to do first, one change at a time, never guess an identifier
for a destructive call, and offer the page when there is no hurry.

If you want it narrower than the operator is, the place for that is the token —
`admin.web.writeEmails` decides who may open the drawer at all, and per-endpoint
authorization would belong in the API rather than in the agent's definition, which
anyone who can reach the image can edit.

**It is a privileged pod.** It carries `curl`, `jq` and GNU `find`, and a
workspace it can write to, because an assistant that can fetch a health endpoint
and read the JSON back is worth more than one that can only describe how. The
allow list on those tools keeps the ordinary path predictable; it is not a
boundary. The boundary is the pod: it holds the OpenRouter key, it reaches
anything it can route to, and it carries **no ServiceAccount token at all**. If
its network reach matters on your cluster, a NetworkPolicy is the control.

The drawer is gated by `admin.web.writeEmails` — the same allowlist every other
change goes through. An operator given the panel read-only sees no launcher.

### The console

On by default, and it needs nothing new to start: its gate reads the panel's
own Secret, and its image is published with the others. Set
`admin.console.image.repository` beside the other three.

**It is cluster-admin, and the panel's write allowlist is what guards it.** The
console's ServiceAccount is bound to the built-in `cluster-admin` ClusterRole, and
the pod has no egress NetworkPolicy, because managing the lab is what it is for:
`kubectl` against anything, `ssh` to the host and the machines beside it. The gate
admits exactly the operators `admin.web.writeEmails` lets write, so **every
address on that list is a cluster-admin**.

An unset list is where the console parts ways with the rest of the panel. There
it means every operator may write; here it means **the console is closed** — the
page says so and the gate refuses every socket — because handing the cluster to
whoever can sign in should be written down, not the result of a missing value.
Set `admin.web.writeEmails`, or set `admin.console.allowAnyOperator: true` to
open it to every operator deliberately.

**The gate is the only way in, and that rests on two things.** The pod runs two
containers: `gate`, from the panel's image, which checks the session cookie and
the allowlist on the WebSocket upgrade, and `shell`, which runs ttyd and tmux
bound to `127.0.0.1`. The shell declares no port and the Service targets only the
gate's, so the only path to a terminal is the panel's route at `/console/socket`
and through the gate. A change that binds ttyd wider, or points a Service at it,
leaves the cluster-admin binding in place with no authentication in front of it.
`tests/validate-admin-chart.sh` asserts the chart's half of that.

**The home directory is a volume.** `/home/lab` is a `ReadWriteOnce` claim on
`admin.console.storage.className` (`nfs-client`, 2Gi), so the ssh key, history,
kubeconfigs and anything cloned survive a restart. That is also why the
Deployment is `Recreate`: a rolling update would start the new pod while the old
one still held the volume. Deleting the claim archives the directory on the
export rather than destroying it — which, for a volume holding a private key, is
worth remembering when you remove the console.

**First use.** Open the console from the panel and make it a key:

```bash
ssh-keygen -t ed25519
```

Add the public key it prints to `~/.ssh/authorized_keys` on each host the console
should reach, then name those hosts in `values.local.yaml` so `ssh <name>` works:

```yaml
admin:
  console:
    hosts:
      - name: virt-host
        address: virt-host.example.invalid
        user: your-user
        port: 22
```

They render into `/etc/ssh/ssh_config.d/lab.conf` as `Host` blocks; your own
`~/.ssh/config`, on the volume, still wins for anything it also names. The real
addresses belong in the ignored values file, never in Git.

To leave it out, set `admin.console.enabled: false`. That removes all of it,
the binding included.

## Install

```bash
export KUBECONFIG=ansible/artifacts/admin.conf
task admin:install -- --values charts/admin/values.local.yaml
```

The installer creates the `admin` namespace, applies the
`home-lab.example/gateway-access=true` label the platform Gateway requires before
it will admit a route from this namespace, verifies every pull secret the chart
references actually exists, and then upgrades the release with
`--rollback-on-failure`.

Checking the Secret first is the point of the preflight: a missing one is an
`ImagePullBackOff` several minutes later, with nothing in the event pointing at
the cause.

## The routes

The panel's route is on: `admin.web.hostname` is published through the platform
Gateway, and **Cloudflare Access belongs in front of that hostname**. eetr-auth
authenticates whoever arrives, but the root README lists Access in front of
administrative routes as a final-check requirement, and it is the layer that stops
a stranger reaching the sign-in page at all.

The same route carries the console: with `admin.console.enabled`, a
`PathPrefix /console/socket` rule sends the terminal's WebSocket to the console's
gate, and everything else still goes to the panel.

It also carries the MCP endpoint, which is how an agent such as Claude manages the
lab. Three exact paths go straight to the API, and no others do: `/mcp`,
`/.well-known/oauth-protected-resource/mcp` and
`/.well-known/oauth-protected-resource`. The endpoint checks its own callers:

- The agent signs a person in through eetr-auth and presents a token issued for
  `https://<admin.web.hostname>/mcp`. A panel token does not work there. That token
  does not work on the rest of the API either, **as long as
  `admin.api.oidc.audience` is set**; left empty, the API takes any token
  eetr-auth signs.
- That person's **verified** email must be in `admin.web.writeEmails`. An empty list
  admits nobody. Being able to sign in is not enough, because agents register
  themselves with eetr-auth in an environment shared with its other applications.
- **Treat a place on that list as control of the lab's data and its database host.**
  An agent acting for someone on it can change and delete databases, Secrets and
  namespaces. It also queries PostgreSQL as the superuser, who can run programs on
  that host.

If Cloudflare Access is in front of the hostname, it needs a bypass for those three
paths. An agent cannot answer an Access challenge.

The [agent guide](../../docs/mcp.md) covers connecting one and what it can do.

`admin.api.route.enabled` is `false`, and it stays that way until something needs
the rest of the API from outside the cluster. The panel does not: its server talks
to the API over the cluster network, at `http://admin-api.admin.svc.cluster.local`.
Put a Cloudflare Access policy in front of the hostname **before** enabling it. The
API authenticates its callers, but an administrative endpoint should not be the
only thing between the public internet and the cluster.

## Upgrading and uninstalling

Upgrading is the same command with a new image tag. Rolling back is
`helm rollback home-lab-admin --namespace admin`.

```bash
helm uninstall home-lab-admin --namespace admin
```

Uninstalling removes the panel and nothing it manages: the databases run on the
virtualization host under Docker Compose, entirely outside this release. The
`artifact-registry` Secret survives, because Helm does not own it.
