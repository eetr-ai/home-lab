#!/usr/bin/env bash
# Proves the pod network end to end, in place of a CNI vendor's test suite:
#
#   - a pod on every node reaches a pod on every other node (the overlay);
#   - a pod reaches a Service by its DNS name (CoreDNS and kube-proxy);
#   - a pod reaches the internet (outgoing NAT);
#   - a default-deny NetworkPolicy actually blocks traffic (enforcement).
#
# Everything runs in a throwaway namespace that is deleted on exit.
set -euo pipefail

: "${KUBECONFIG:?Set KUBECONFIG to the ignored Ansible artifact path}"

namespace="pod-network-check-$(date +%s)"
image='registry.k8s.io/e2e-test-images/agnhost:2.68.0'
port=8080
external_target='1.1.1.1:443'

cleanup() {
  kubectl delete namespace "$namespace" --ignore-not-found --wait=false >/dev/null 2>&1 || true
}
trap cleanup EXIT

kubectl create namespace "$namespace" >/dev/null
kubectl label namespace "$namespace" pod-security.kubernetes.io/enforce=restricted >/dev/null

kubectl apply --namespace "$namespace" -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: netexec
spec:
  selector:
    matchLabels:
      app: netexec
  template:
    metadata:
      labels:
        app: netexec
    spec:
      tolerations:
        - key: node-role.kubernetes.io/control-plane
          operator: Exists
          effect: NoSchedule
      securityContext:
        runAsNonRoot: true
        runAsUser: 65534
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: netexec
          image: $image
          args: ["netexec", "--http-port=$port"]
          ports:
            - containerPort: $port
          readinessProbe:
            tcpSocket:
              port: $port
          securityContext:
            allowPrivilegeEscalation: false
            capabilities:
              drop: ["ALL"]
---
apiVersion: v1
kind: Service
metadata:
  name: netexec
spec:
  selector:
    app: netexec
  ports:
    - port: $port
      targetPort: $port
YAML

node_count=$(kubectl get nodes -o name | wc -l | tr -d ' ')
kubectl rollout status daemonset/netexec --namespace "$namespace" --timeout=5m >/dev/null

# A while loop rather than mapfile: this runs from the operator's laptop, and
# macOS still ships bash 3.2, which has no mapfile.
pods=()
while IFS= read -r line; do
  if [[ -n $line ]]; then
    pods+=("$line")
  fi
done < <(kubectl get pods --namespace "$namespace" -l app=netexec \
  -o jsonpath='{range .items[*]}{.metadata.name} {.status.podIP} {.spec.nodeName}{"\n"}{end}')
if [[ ${#pods[@]} != "$node_count" ]]; then
  printf 'Expected one check pod per node (%s), found %s\n' "$node_count" "${#pods[@]}" >&2
  exit 1
fi

connect() {
  kubectl exec --namespace "$namespace" "$1" -- /agnhost connect "$2" --timeout=5s
}

# kube-proxy programs a new Service on each node asynchronously, and answers
# REFUSED until it has, so the first attempts on a busy node can lose that race.
connect_service() {
  local attempt
  for attempt in 1 2 3 4 5 6; do
    if connect "$1" "$2" 2>/dev/null; then
      return 0
    fi
    sleep "$attempt"
  done
  connect "$1" "$2"
}

# probe_blocked asks whether a connection is refused or dropped, and tells that
# apart from the probe not running at all. agnhost prints TIMEOUT or REFUSED when
# it ran and could not connect; anything else (kubectl exec failing to reach the
# kubelet, say) is a failure to check, not evidence that a policy is enforced.
probe_blocked() {
  local output
  if output=$(connect "$1" "$2" 2>&1); then
    return 1
  fi
  case $output in
    *TIMEOUT* | *REFUSED*) return 0 ;;
  esac
  printf 'FAIL the policy probe could not run: %s\n' "$output" >&2
  exit 1
}

failures=0
for source in "${pods[@]}"; do
  read -r source_pod _ source_node <<<"$source"
  for target in "${pods[@]}"; do
    read -r _ target_ip target_node <<<"$target"
    if ! connect "$source_pod" "$target_ip:$port"; then
      printf 'FAIL pod on %s -> pod on %s (%s)\n' "$source_node" "$target_node" "$target_ip" >&2
      failures=$((failures + 1))
    fi
  done
  if ! connect_service "$source_pod" "netexec.$namespace.svc.cluster.local:$port"; then
    printf 'FAIL pod on %s -> Service by DNS name\n' "$source_node" >&2
    failures=$((failures + 1))
  fi
  if ! connect "$source_pod" "$external_target"; then
    printf 'FAIL pod on %s -> %s (outgoing NAT)\n' "$source_node" "$external_target" >&2
    failures=$((failures + 1))
  fi
done

if ((failures > 0)); then
  printf '%s pod network check(s) failed\n' "$failures" >&2
  exit 1
fi

kubectl apply --namespace "$namespace" -f - >/dev/null <<YAML
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-ingress
spec:
  podSelector: {}
  policyTypes: ["Ingress"]
YAML

read -r first_pod _ _ <<<"${pods[0]}"
read -r _ last_ip _ <<<"${pods[${#pods[@]} - 1]}"
denied=false
for _ in $(seq 1 10); do
  if probe_blocked "$first_pod" "$last_ip:$port"; then
    denied=true
    break
  fi
  sleep 2
done
if [[ $denied != true ]]; then
  printf 'FAIL a default-deny NetworkPolicy did not block pod traffic\n' >&2
  exit 1
fi

printf 'Pod network checks passed on %s nodes.\n' "$node_count"
