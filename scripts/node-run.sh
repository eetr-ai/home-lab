#!/usr/bin/env bash
# Runs a shell command on a node's host, through a `kubectl debug node` pod, and
# reports whether it worked. No SSH access to the nodes is needed.
#
#   scripts/node-run.sh NODE 'COMMAND'
#   scripts/node-run.sh --reboot NODE ['COMMAND']
#
# `kubectl debug` returns as soon as the pod exists, so on its own it says
# nothing about whether the command ran. This waits for the pod's outcome, prints
# its output, exits non-zero on any failure, and always deletes the pod.
#
# With --reboot, COMMAND (if given) runs first and the node reboots only if it
# succeeds. The script then waits for the node to report a new boot ID, which is
# the only reliable sign it went down and came back: its kubelet can answer for a
# few seconds after the reboot is requested. Every wait has a deadline and names
# the node when it runs out.
set -euo pipefail

: "${KUBECONFIG:?Set KUBECONFIG to the ignored Ansible artifact path}"

image='busybox:1.37.0'
start_timeout=120
run_timeout=300
reboot_timeout=900

usage() {
  printf 'usage: %s [--reboot] NODE [COMMAND]\n' "$0" >&2
  exit 2
}

reboot=false
if [[ ${1:-} == --reboot ]]; then
  reboot=true
  shift
fi
node=${1:-}
command=${2:-}
[[ -n $node ]] || usage
if [[ $reboot == false && -z $command ]]; then
  usage
fi

fail() {
  printf 'FAIL %s: %s\n' "$node" "$1" >&2
  exit 1
}

boot_id() {
  kubectl get node "$node" -o jsonpath='{.status.nodeInfo.bootID}' 2>/dev/null
}

if [[ $reboot == true ]]; then
  before=$(boot_id) || true
  [[ -n $before ]] || fail 'could not read its boot ID before rebooting'
  if [[ -n $command ]]; then
    command="$command && sleep 3 && systemctl reboot"
  else
    command='sleep 3 && systemctl reboot'
  fi
fi

created=$(kubectl debug "node/$node" --profile=sysadmin --image="$image" -- \
  chroot /host sh -c "$command" 2>&1) || fail "kubectl debug failed: $created"
pod=$(printf '%s\n' "$created" | awk '/Creating debugging pod/ {print $4}')
[[ -n $pod ]] || fail "no debug pod was created: $created"

cleanup() {
  kubectl -n default delete pod "$pod" --ignore-not-found --wait=false >/dev/null 2>&1 || true
}
trap cleanup EXIT

phase() {
  kubectl -n default get pod "$pod" -o jsonpath='{.status.phase}' 2>/dev/null || true
}

# Wait for the pod to leave Pending. A pod that never starts — an image that
# cannot be pulled, say — would otherwise leave the command unrun with nothing
# reporting it.
deadline=$((SECONDS + start_timeout))
while [[ $(phase) == Pending || -z $(phase) ]]; do
  ((SECONDS < deadline)) || fail "debug pod $pod did not start within ${start_timeout}s"
  sleep 2
done

if [[ $reboot == false ]]; then
  deadline=$((SECONDS + run_timeout))
  while :; do
    case $(phase) in
      Succeeded) break ;;
      Failed)
        kubectl -n default logs "$pod" >&2 2>/dev/null || true
        fail "the command failed"
        ;;
    esac
    ((SECONDS < deadline)) || fail "the command did not finish within ${run_timeout}s"
    sleep 2
  done
  kubectl -n default logs "$pod" 2>/dev/null || true
  exit 0
fi

# The exit code the command finished with, if it has. A command that fails
# exits normally with a small code; one killed because the node is shutting down
# exits by signal, at 128 or above, and that is the reboot working.
exit_code() {
  kubectl -n default get pod "$pod" \
    -o jsonpath='{.status.containerStatuses[0].state.terminated.exitCode}' 2>/dev/null || true
}

# Rebooting. If the command before the reboot fails, the pod fails rather than
# the node going down, so watch for both.
deadline=$((SECONDS + reboot_timeout))
while :; do
  current=$(boot_id) || true
  if [[ -n $current && $current != "$before" ]]; then
    printf '%s rebooted\n' "$node"
    exit 0
  fi
  code=$(exit_code)
  if [[ -n $current && $code =~ ^[0-9]+$ ]] && ((code > 0 && code < 128)); then
    kubectl -n default logs "$pod" >&2 2>/dev/null || true
    fail 'the command before the reboot failed; the node was not rebooted'
  fi
  ((SECONDS < deadline)) || fail "did not come back with a new boot ID within ${reboot_timeout}s"
  sleep 10
done
