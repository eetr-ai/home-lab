# A local cluster

`task dev` runs the panel, the API and the assistant as plain containers, which is
quick, but it has no cluster. The Kubernetes and Helm sections answer 404 there,
and a backup schedule, which is a CronJob, has nowhere to run.

`task cluster:deploy` fills that gap. It runs the same chart on a throwaway
[k3d](https://k3d.io) cluster on this machine. PostgreSQL and MongoDB run as
containers beside the cluster, the way the lab runs them beside its own.

```bash
task cluster:deploy   # create or start everything, build, install, forward :3000
task cluster:stop     # stop it all, keep the data
task cluster:delete   # remove it all, data included
```

## Before the first deploy

- **Tools:** Docker, `k3d`, `kubectl`, `helm` and `openssl`.
- **`admin/.env`:** the file `task dev` uses. The local cluster signs in with the
  same eetr-auth client, so its redirect URIs must include
  `http://localhost:3000/api/auth/callback/eetr`.
- **Optional, for backups:** the `GOOGLE_*` variables in `admin/.env.example`.
  Without them the Backups section says Drive is not set up, and the rest works.

## What a deploy does

1. Creates the cluster `home-lab-local`, or starts it if it already exists. It
   has no load balancer and no Traefik, and its kubeconfig goes to the state
   directory, so `~/.kube/config` is never touched.
2. Starts the databases from `local/compose.yaml` on the cluster's Docker
   network.
   - Pods can't resolve container names, so each database becomes a
     selectorless Service in `local-databases`. Its EndpointSlice holds the
     container's address, read at deploy time.
   - Neither database is published on the host.
3. Builds `admin-api` and `admin-web` from this checkout under a fresh
   `local-<time>` tag, then imports them, along with the backup jobs' dump
   images, straight into the cluster.
4. Creates the Secrets from `admin/.env` and the database passwords it
   generated on the first deploy. It then installs the chart with
   `local/values.yaml`:
   - one replica each
   - no agent or console; Redis is the platform chart's own template, applied on its own into `platform-system`
   - Helm deployments switched on, with the panel's database on the local
     PostgreSQL
5. Forwards `http://localhost:3000` to the panel and `http://localhost:8090` to the
   API in the background. `task cluster:stop` ends both.

The API is forwarded for its MCP endpoint, `http://localhost:8090/mcp`. Only the
addresses in `ADMIN_WRITE_EMAILS` in `admin/.env` may use it.

The generated passwords, the kubeconfig and the port-forwards' pids and logs live
in a state directory outside the repository. It is the first of these that
applies:

1. `$HOME_LAB_LOCAL_STATE`, when set
2. `$XDG_STATE_HOME/home-lab/local-cluster`, when `XDG_STATE_HOME` is set
3. `~/.local/state/home-lab/local-cluster`

There is one per machine, not one per checkout, because the cluster and the
database volumes are per machine too.

To use kubectl on the cluster, point it at the kubeconfig there. The cluster is
deliberately not added to `~/.kube/config`:

```bash
export KUBECONFIG="${HOME_LAB_LOCAL_STATE:-${XDG_STATE_HOME:-$HOME/.local/state}/home-lab/local-cluster}/kubeconfig"
```

Or merge it into `~/.kube/config` once, as the context `k3d-home-lab-local`:

```bash
k3d kubeconfig merge home-lab-local --kubeconfig-merge-default
```

Run `task cluster:deploy` again after changing the code. It rebuilds and
upgrades in place, and the data stays.
