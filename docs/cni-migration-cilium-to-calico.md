# Migrating the CNI from Cilium to Calico

A one-time runbook for a cluster built before the README switched to Calico.
A fresh build follows the README and never needs this.

Calico does not support converting a cluster from another CNI in place, so this
is a cutover: every pod loses networking from the moment Cilium is removed until
Calico is up and the pod is recreated. Plan for a full outage of everything in
the cluster, typically 15–30 minutes. The PostgreSQL and MongoDB services on the
host are unaffected.

Everything below runs from the repository root with the administrator
kubeconfig. Node commands go through `kubectl debug node/...`, so no SSH access
to the nodes is required.

```bash
export KUBECONFIG="$PWD/ansible/artifacts/admin.conf"
```

## 1. Record the starting point

```bash
kubectl get nodes -o wide
kubectl get pods -A -o wide > /tmp/pods-before-calico.txt
helm get values cilium -n kube-system > /tmp/cilium-values-before.yaml
```

Take an etcd snapshot on the control plane. It lands on the node's disk under
`/var/lib/etcd`, which the etcd pod mounts from the host:

```bash
control_plane=$(kubectl get nodes -l node-role.kubernetes.io/control-plane \
  -o jsonpath='{.items[0].metadata.name}')
kubectl -n kube-system exec "etcd-$control_plane" -- etcdctl \
  --endpoints=https://127.0.0.1:2379 \
  --cacert=/etc/kubernetes/pki/etcd/ca.crt \
  --cert=/etc/kubernetes/pki/etcd/server.crt \
  --key=/etc/kubernetes/pki/etcd/server.key \
  snapshot save /var/lib/etcd/pre-calico-snapshot.db
```

## 2. Remove Cilium

```bash
helm uninstall cilium --namespace kube-system --wait
kubectl get crd -o name | grep '\.cilium\.io$' | xargs -r kubectl delete
```

## 3. Clean and reboot each node

A reboot clears what Cilium leaves in the kernel: its interfaces, iptables
chains, and pinned BPF programs. Delete its CNI configuration and binary first,
so the kubelet does not find a stale network on the way back up. Do one node at
a time, workers first:

```bash
for node in $(kubectl get nodes -o name | sort -r | cut -d/ -f2); do
  boot_id=$(kubectl get node "$node" -o jsonpath='{.status.nodeInfo.bootID}')
  kubectl debug "node/$node" --profile=sysadmin --image=busybox:1.37.0 -- \
    chroot /host sh -c \
    'rm -f /etc/cni/net.d/*cilium* /opt/cni/bin/cilium-cni && sleep 3 && systemctl reboot'
  until current=$(kubectl get node "$node" -o jsonpath='{.status.nodeInfo.bootID}' 2>/dev/null) &&
    [[ -n $current && $current != "$boot_id" ]]; do
    sleep 10
  done
  printf '%s rebooted\n' "$node"
done
kubectl get pods -n default -o name | grep node-debugger | xargs -r kubectl delete -n default
```

Wait on the node's boot ID rather than the kubelet answering: the kubelet can
still answer for a few seconds after the reboot is requested. The control plane
reboots last, and the API is unavailable until it is back; the loop rides that
out. On a libvirt host, `virsh list` and `virsh console NODE` show a node that
does not come back.

The nodes report `NotReady` until Calico is installed. That is expected.

## 4. Install Calico

Follow step 6 of the [README](../README.md#6-install-calico-and-validate-the-cluster):

```bash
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
kubectl wait --for=condition=Ready nodes --all --timeout=5m
```

## 5. Recreate pods that predate Calico

The reboots recreated every pod sandbox, but anything still stuck from the gap
should be deleted so its controller replaces it with a Calico address:

```bash
kubectl get pods -A -o wide | grep -vE 'Running|Completed'
kubectl delete pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
```

## 6. Validate

```bash
./scripts/validate-cluster.sh
kubectl get pods -A -o wide
kubectl get gateway,httproute -A
```

Then check the applications through their routes, and that the Redis
NetworkPolicy still behaves: an app in a namespace without the access label is
refused, and granting access from the admin panel lets it connect.

Remove the etcd snapshot once you are satisfied. The etcd image has no `rm`, so
delete it on the node itself. `kubectl debug` returns as soon as the pod exists,
so wait for the pod to succeed: a failed `rm` leaves it `Failed` and the wait
times out instead of reporting success.

```bash
pod=$(kubectl debug "node/$control_plane" --profile=sysadmin --image=busybox:1.37.0 -- \
  chroot /host rm /var/lib/etcd/pre-calico-snapshot.db 2>&1 |
  awk '/Creating debugging pod/ {print $4}')
kubectl -n default wait --for=jsonpath='{.status.phase}'=Succeeded "pod/$pod" --timeout=2m
kubectl -n default delete pod "$pod"
```

## Rollback

The reverse of the cutover, with the same outage:

1. `kubectl delete installation default` and wait for the operator to remove
   `calico-system`, then `helm uninstall calico --namespace tigera-operator`
   and delete the CRDs it left (`kubectl get crd -o name | grep -E
   'projectcalico\.org|tigera\.io' | xargs kubectl delete`).
2. On each node, `rm -f /etc/cni/net.d/10-calico.conflist
   /etc/cni/net.d/calico-kubeconfig` and reboot, as in step 3.
3. Reinstall Cilium 1.20.4 with the values saved in step 1:

   ```bash
   helm upgrade --install cilium oci://quay.io/cilium/charts/cilium \
     --version 1.20.4 --namespace kube-system \
     --values /tmp/cilium-values-before.yaml --wait
   ```

The etcd snapshot is only for a broken control plane; the CNI swap does not
change anything stored in etcd beyond the CNI's own resources.
