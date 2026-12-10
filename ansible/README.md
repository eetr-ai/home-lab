# Ansible Kubernetes bootstrap

This layer turns the Terraform-created Ubuntu VMs into a kubeadm Kubernetes
cluster. It pins Kubernetes v1.36.6 (`1.36.6-1.1` Debian packages), configures
containerd with systemd cgroups, initializes one control plane with encrypted
Secrets at rest, and joins two workers using short-lived tokens.

Ansible does not install Calico. The operational boundary remains:

```text
terraform apply
ansible-playbook
helm upgrade --install
```

## Security invariants

- The secretbox key is exactly 32 bytes, stored in a mode-`0600` file outside
  this repository, and never copied into Terraform state or Git.
- Bootstrap refuses to initialize until the operator confirms that a
  recoverable copy of the key exists.
- Key and join-token tasks use `no_log`; `kubeadm init` output is also hidden
  because it contains a bootstrap token.
- An initialized control plane refuses a different encryption key. Rotating a
  key requires a deliberate migration that retains the old decryption key
  until every stored object has been rewritten.
- The fetched administrator kubeconfig and generated inventory are ignored and
  mode `0600`. Both contain environment-specific or privileged data.
- SSH host-key checking stays enabled. When a disposable VM is rebuilt at a
  reused reserved address, remove only that stale entry with `ssh-keygen -R ADDRESS`
  after independently verifying that the VM was intentionally replaced.

Losing the encryption key makes encrypted Secrets in etcd unrecoverable. Store
the backup somewhere independent of the control-plane VM before initialization.

## Prerequisites

On the operator laptop, install Terraform, Ansible Core, Helm,
`jq`, and OpenSSH. Terraform must already have applied the VM stack, and all
three VMs must be reachable at their router-reserved addresses.

For bridge mode, the generated inventory reads direct node addresses from
Terraform output and does not configure ProxyJump. Terraform does not create
the router reservations; its ignored input records the operator-managed
address contract.

## 1. Generate the ignored inventory

From the repository root, provide the VM administrator:

```bash
./scripts/render-ansible-inventory.sh \
  --vm-user YOUR_VM_ADMIN_USER
```

The script reads node names, roles, and reserved IPv4 addresses from Terraform
output and writes `ansible/inventory/hosts.yml` with mode `0600`.

For optional NAT mode, provide the libvirt host. The network defaults to the
source recorded by Terraform, but `--network` can override it:

```bash
./scripts/render-ansible-inventory.sh \
  --vm-user YOUR_VM_ADMIN_USER \
  --libvirt-host YOUR_LIBVIRT_HOST
```

Review connectivity before making changes:

```bash
cd ansible
ansible kubernetes -m ansible.builtin.ping
```

## 2. Create and safeguard the encryption key

Create exactly 32 random bytes outside the repository. The destination must be
an absolute path on storage that is backed up separately:

```bash
KEY_PATH=/ABSOLUTE/PATH/OUTSIDE/REPOSITORY/kubernetes-secretbox.key
if [ -e "$KEY_PATH" ]; then
  printf '%s\n' "Refusing to overwrite existing key: $KEY_PATH" >&2
  exit 1
fi

umask 077
(set -C; openssl rand 32 >"$KEY_PATH") || exit 1
chmod 0600 "$KEY_PATH"
test "$(wc -c <"$KEY_PATH" | tr -d '[:space:]')" -eq 32
```

The existence check and shell no-clobber mode protect against both accidental
reruns and a concurrent creator. Store a recoverable copy now. Do not encode,
print, paste, or commit the key.

## 3. Bootstrap the nodes

From `ansible/`, run:

```bash
ansible-playbook playbooks/bootstrap.yml \
  -e encryption_key_file=/ABSOLUTE/PATH/OUTSIDE/REPOSITORY/kubernetes-secretbox.key \
  -e encryption_key_backup_confirmed=true
```

The common role verifies the platform, swap, hostnames, modules, sysctls, and
package versions. It installs containerd, enables systemd cgroups, and installs
and holds kubelet, kubeadm, and kubectl. The control-plane role writes kubeadm
v1beta4 configuration, mounts the secretbox configuration in kube-apiserver,
and initializes only when `/etc/kubernetes/admin.conf` is absent. Each worker
joins only when `/etc/kubernetes/kubelet.conf` is absent.

The control-plane endpoint is the stable router-reserved `k8s-cp-1` address in
the generated inventory. kubeadm includes that address in the API server
certificate, and the fetched kubeconfig is directly usable from the LAN.

The playbook fetches the administrator kubeconfig to the ignored
`ansible/artifacts/admin.conf` file.

## 4. Install Calico from its upstream chart

Calico is pinned to v3.33.1 through the Tigera operator chart. kube-proxy stays
enabled and keeps Services. Pods use a VXLAN overlay with BGP off, inside an IP
pool explicitly set to `10.244.0.0/16` to match the kubeadm pod CIDR. Goldmane
and Whisker are turned off. The aggregated API server stays on because the
operator's tiers controller needs it. Since Calico v3.32 the CRDs ship in their
own chart, applied server-side before the operator because some exceed the
client-side apply size limit. From the repository root:

```bash
export KUBECONFIG="$PWD/ansible/artifacts/admin.conf"
helm repo add projectcalico https://docs.tigera.io/calico/charts --force-update
helm template calico-crds projectcalico/crd.projectcalico.org.v1 \
  --version v3.33.1 | kubectl apply --server-side -f -
helm upgrade --install calico projectcalico/tigera-operator \
  --version v3.33.1 \
  --namespace tigera-operator \
  --create-namespace \
  --values helm-values/calico.yaml \
  --wait
kubectl wait --for=create tigerastatus/calico --timeout=5m
kubectl wait --for=condition=Available tigerastatus --all --timeout=5m
```

## 5. Prove rerun safety and validate

Run the same Ansible command a second time. It must not initialize the control
plane, generate join tokens, or join workers again. Package-cache timestamps or
download checks may run, but no cluster identity should change.

Then run the validation from the repository root:

```bash
export KUBECONFIG="$PWD/ansible/artifacts/admin.conf"
./scripts/validate-cluster.sh
```

The script requires exactly three Ready nodes on v1.36.6, waits for Calico,
runs `scripts/check-pod-network.sh` (pod-to-pod across every node pair, a
Service by DNS name, outgoing NAT, and a default-deny NetworkPolicy), creates a temporary Secret, and checks its
raw etcd record. The record must use the `secretbox` envelope and must not
contain the plaintext marker. The temporary Secret and local record are removed
on exit.

## Helm boundary

Use pinned upstream charts plus tracked, non-secret values for Calico and later
platform components. Do not create charts for kubeadm, containerd, encryption
configuration, namespaces, or wrappers around upstream Calico. A custom chart
belongs here only when an application owned by this repository has a cohesive
set of configurable Kubernetes resources. Secrets never belong in Helm values
or Git.

Calico remains a standalone bootstrap release because the cluster needs a CNI
before other services can run. After Calico validates, install the platform
umbrella chart described in [the platform guide](../charts/platform/README.md).
Its Traefik routing
contract is Kubernetes Gateway API, not `Ingress` or Traefik-specific routes.

## Rebuild and recovery

A rerun is safe only when the cluster identity remains intact. Replacing a VM,
changing the control-plane address, rotating the encryption key, or running
`kubeadm reset` is an explicit recovery or rebuild operation. Back up the
secretbox key and any durable cluster data first. The ignored kubeconfig can be
re-fetched from `/etc/kubernetes/admin.conf` when the control plane is healthy.

## Private registry access

`registry_credentials` gives every node credentials for a private image registry,
so any workload in any namespace can pull without its own `imagePullSecret`.

This is the **kubelet's** docker configuration at `/var/lib/kubelet/config.json`,
not containerd's. containerd 2.x no longer honors `registry.configs.<host>.auth`
under the transfer service it uses by default, and `hosts.toml` carries mirrors
and TLS but not credentials. The kubelet supplies the credential to the CRI on
each pull, which works the same whichever runtime is underneath.

The credential never enters Git. Pass a path to a service account key on your
machine, exactly as the encryption key is passed:

```bash
ansible-playbook playbooks/registry-credentials.yml \
  -e registry_credentials_file=/absolute/path/to/key.json
```

`bootstrap.yml` runs the same role last, so a rebuilt cluster comes up able to
pull rather than needing a second run somebody has to remember. Supplying no
`registry_credentials_file` skips the role entirely, which is the right behavior
for a cluster that pulls only public images.

Rotating is the same command with a new key, followed by deleting the old one in
the provider.

**Clearing `registry_credentials_file` does not revoke anything.** The role skips,
and a credential already on the nodes stays there. That is deliberate: a bootstrap
rerun that forgot the flag would otherwise strip the cluster's registry access as a
side effect. Removing access is its own act — delete the key in the provider, which
takes effect everywhere at once, and remove the file if you also want it gone:

```bash
ansible kubernetes -b -m ansible.builtin.file \
  -a 'path=/var/lib/kubelet/config.json state=absent'
ansible kubernetes -b -m ansible.builtin.service -a 'name=kubelet state=restarted'
```

The role owns `/var/lib/kubelet/config.json` outright and rewrites it whole rather
than merging. Nothing else in this repository writes to that file, and a merge
would silently preserve a credential for a registry nobody remembers configuring.
A second registry belongs in the role, not in a separate writer. Installing a credential restarts the kubelet, one node at a time;
running containers are not disturbed, because they keep running under containerd
while it is down and are reconciled when it returns.

The key is on every node, readable by root. Treat node access as registry access,
and keep the key read-only and scoped to the one repository it needs.

## The virtualization host

`playbooks/hypervisor.yml` configures the libvirt host itself rather than the VMs
on it: the machine we build on. It has its own inventory because `hosts.yml` is
rendered from Terraform output and rewritten on every render, and the host is
not a Terraform resource.

```bash
cp inventory/hypervisor.example.yml inventory/hypervisor.yml
# Replace the placeholders, then:
ansible-playbook -i inventory/hypervisor.yml playbooks/hypervisor.yml -K
```

`-K` asks for the sudo password; the host does not allow passwordless sudo. Add
`--check --diff` first to see what a run would change.

The `host_toolchain` role installs:

- **From the Ubuntu archive:** Go, Node.js and npm, build tools, git, gh, jq,
  tmux, zsh, shellcheck, and the PostgreSQL client.
- **From vendor repositories:** Docker with Buildx and Compose, Terraform, and
  kubectl pinned to the cluster's `kubernetes_package_version` from the same
  repository the nodes use.
- **Into `~/.local/bin`, pinned in the role's defaults:** go-task and
  golangci-lint through `go install`, pnpm through npm, and Helm from its release
  tarball with the published checksum verified.
- **Claude Code**, from the `latest` channel. It is the one tool left unpinned,
  because it updates itself in place.

It does not install the virtualization stack — QEMU, libvirt, NFS, and the
bridge. Those come first, by hand, as step 1 of the [setup guide](../README.md).

### Keeping growth off the root volume

The root volume is deliberately small, and it has filled twice: once with Docker
images, once with Go build caches. The role moves everything that grows to a
volume of its own, and refuses to run unless `/srv/claude` and `/srv/docker` are
separate mounts, so it cannot quietly put any of it back on `/`.

- Go's build and module caches go to `/srv/claude/.cache`, set in
  `~/.config/go/env` — the file `go env -w` writes. Go reads it in every process,
  including the non-interactive shells coding agents run, which never source a
  shell profile.
- Docker's `data-root` goes to `/srv/docker`, and containerd's `root` to
  `/srv/docker/containerd`. Docker uses the containerd image store, so image
  layers follow containerd's root, not Docker's; moving only `data-root` leaves
  every image on `/`.

None of this moves data that already exists. Changing a root starts the daemon
against an empty store, and changing a cache path leaves the old cache behind.
On a host that was set up by hand, clear the old Go caches **before** the first
run, while `go clean` still points at them:

```bash
go clean -cache -modcache
```
