#!/usr/bin/env bash

# Render the platform chart and assert the properties the cluster depends on.
#
# These checks used to live inline in the repository-checks workflow. They are a
# script so the same assertions run locally through `task tests:chart`, and so the
# repository-wide shell lint covers them like every other script here.
#
# The rendered document is left behind on purpose: kubeconform reads it as a
# separate step in CI.

set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
output_file="${1:-${repo_root}/rendered-platform.yaml}"
kube_version="${KUBE_VERSION:-1.36.0}"

helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system \
  --kube-version "$kube_version" \
  --api-versions policy/v1/PodDisruptionBudget \
  --values "${repo_root}/charts/platform/values.local.yaml.example" \
  >"$output_file"

# Gateway API routing is the whole point of the chart, so its two kinds must be
# present and the whoami probe must render with the arguments it is given.
grep -q '^kind: Gateway$' "$output_file"
grep -q '^kind: HTTPRoute$' "$output_file"
grep -q -- '- --port=8080' "$output_file"

# Every workload runs unprivileged as the same non-root user.
grep -q 'runAsUser: 65532' "$output_file"

# Traefik must stay ClusterIP. The cluster has no LoadBalancer and public traffic
# arrives through cloudflared, so a Service type change would silently ask for an
# address nothing can provide.
awk '
  $0 == "# Source: home-lab-platform/charts/traefik/templates/service.yaml" {
    in_traefik_service = 1
  }
  in_traefik_service && $1 == "type:" {
    found = 1
    if ($2 != "ClusterIP") exit 1
    exit 0
  }
  END { if (!found) exit 1 }
' "$output_file"

# Ingress and Gateway API are two ways to say the same thing, and mixing them
# splits routing across two mechanisms that have to be reasoned about together.
if grep -q '^kind: Ingress$' "$output_file"; then
  printf 'Platform chart must use Gateway API, not Ingress\n' >&2
  exit 1
fi

# metrics-server backs the admin panel's usage figures and nothing else, so it is
# conditional. Assert both halves: it renders by default, and a cluster that
# already has one (k3s ships it) can switch it off without disabling anything else
# — two aggregated API servers cannot both back metrics.k8s.io.
grep -q 'name: metrics-server' "$output_file"
grep -q -- '- --kubelet-insecure-tls' "$output_file"

without_metrics=$(helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system \
  --kube-version "$kube_version" \
  --api-versions policy/v1/PodDisruptionBudget \
  --values "${repo_root}/charts/platform/values.local.yaml.example" \
  --set metrics-server.enabled=false)
if grep -q 'name: metrics-server' <<<"$without_metrics"; then
  printf 'Disabling metrics-server must leave nothing of it behind\n' >&2
  exit 1
fi
grep -q '^kind: Gateway$' <<<"$without_metrics"

# --- the cluster's storage keeps what it is given -----------------------------
#
# One class, and deleting a claim must not destroy its data. Two settings say so
# together, and the pairing is the whole assertion.
#
# reclaimPolicy MUST be Delete, which is the opposite of how it reads. It selects
# which handler runs, and only Delete hands the volume to this provisioner —
# Retain leaves the PV Released and never calls it, so archiveOnDelete would be
# read by nobody and nothing would ever be renamed. So `Retain` here is the
# regression, not the safe choice, and it is asserted against by name because it
# is what somebody reaching for safety would reach for.
storage_class=$(awk '/^kind: StorageClass$/,/^---$/' "$output_file")
grep -q 'reclaimPolicy: Delete' <<<"$storage_class"
grep -q 'archiveOnDelete: "true"' <<<"$storage_class"
if grep -q 'archiveOnDelete: "false"' <<<"$storage_class"; then
  printf 'archiveOnDelete must be true; deleting a claim would otherwise destroy its data\n' >&2
  exit 1
fi
if grep -q 'reclaimPolicy: Retain' <<<"$storage_class"; then
  printf 'reclaimPolicy must be Delete, or the provisioner never runs and nothing is archived\n' >&2
  exit 1
fi
# onDelete overrides archiveOnDelete whenever it is set, so naming both is two
# settings answering one question with only one of them winning.
if grep -q 'onDelete:' <<<"$storage_class"; then
  printf 'onDelete overrides archiveOnDelete; set one of them, not both\n' >&2
  exit 1
fi

# --- Redis installs by default, and switches off cleanly ----------------------
#
# The exception among the optional services here, so both halves are asserted the
# way metrics-server's are: it renders by default, and disabling it leaves nothing
# behind rather than a Service pointing at no pods.
grep -q 'app.kubernetes.io/name: redis' "$output_file"

without_redis=$(helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system \
  --kube-version "$kube_version" \
  --api-versions policy/v1/PodDisruptionBudget \
  --values "${repo_root}/charts/platform/values.local.yaml.example" \
  --set platform.redis.enabled=false)
if grep -q 'app.kubernetes.io/name: redis' <<<"$without_redis"; then
  printf 'Disabling Redis must leave nothing of it behind\n' >&2
  exit 1
fi

redis=$(helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system \
  --kube-version "$kube_version" \
  --api-versions policy/v1/PodDisruptionBudget \
  --values "${repo_root}/charts/platform/values.local.yaml.example" \
  --show-only templates/redis.yaml)

# One replica, and not for want of raising it: a lock has to have one authority,
# so a second Redis is a second answer to a question that must have exactly one.
# Recreate is the second half — the default RollingUpdate runs two pods behind one
# Service for a few seconds, which is the same failure for a shorter time.
redis_deploy=$(awk '/^kind: Deployment$/,/^---$/' <<<"$redis")
grep -q '^  replicas: 1$' <<<"$redis_deploy"
grep -q 'type: Recreate' <<<"$redis_deploy"

# Nothing durable lives here, and the flags are what say so. BOTH are asserted
# because they disable different mechanisms: --save "" stops RDB snapshots and
# --appendonly no stops the append-only log, and either one alone leaves the pod
# writing state it is not supposed to keep.
grep -q -- '--save ""' <<<"$redis_deploy"
grep -q -- '--appendonly no' <<<"$redis_deploy"

# noeviction, deliberately. This holds locks, and an evicted lock is not a lock —
# reaching the memory ceiling has to fail a write loudly instead.
grep -q -- '--maxmemory-policy noeviction' <<<"$redis_deploy"

# ACL users survive a restart, and nothing else does. The users live in an aclfile
# on a claim; /data stays an emptyDir, so "a restart is an empty cache" is still
# true of every key.
grep -q -- '--aclfile "[$]acl"' <<<"$redis_deploy"
grep -q 'acl=/acl/users.acl' <<<"$redis_deploy"
grep -A1 'name: acl$' <<<"$redis_deploy" | grep -q 'persistentVolumeClaim:'
grep -A1 'name: data$' <<<"$redis_deploy" | grep -q 'emptyDir: {}'
redis_pvc=$(awk '/^kind: PersistentVolumeClaim$/,/^---$/' <<<"$redis")
grep -q 'name: redis-acl' <<<"$redis_pvc"
grep -q 'helm.sh/resource-policy: keep' <<<"$redis_pvc"

# ...and `requirepass` is gone, because redis.conf ignores it once an aclfile is
# configured. Leaving it in would read as protection while doing nothing: the
# default user's password is the hashed line the startup script writes from the
# Secret, and that line has to be there.
if grep -q -- '--requirepass' <<<"$redis_deploy"; then
  printf 'requirepass is ignored alongside an aclfile; the default user belongs in the file\n' >&2
  exit 1
fi
grep -q "user default on #%s ~\* &\* +@all" <<<"$redis_deploy"
# A root-owned fresh claim is writable by Redis's group only with fsGroup.
grep -q 'fsGroup: 999' <<<"$redis_deploy"
grep -q 'sha256sum' <<<"$redis_deploy"

# An unusable Secret reference is refused before it reaches the cluster, and the
# refusal names the VALUE rather than a line in a template.
#
# ASSERTED ON THE MESSAGE, not on the exit code, and that distinction is the whole
# of these checks. A null passwordSecret already failed before either guard
# existed — "nil pointer evaluating interface {}.name" against a line in
# redis.yaml — so a check that only asks whether helm exited non-zero passes
# without either guard present and pins nothing. It reads as coverage and is not.
redis_values=$(mktemp)
trap 'rm -f "$redis_values"' EXIT
printf 'platform:\n  redis:\n    passwordSecret: null\n' >"$redis_values"

# The schema layer. Its message names the path in the values, which is what tells
# somebody which line of their own file to go and fix.
schema_error=$(helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system --kube-version "$kube_version" \
  --values "${repo_root}/charts/platform/values.local.yaml.example" \
  --values "$redis_values" 2>&1 >/dev/null) && {
  printf 'A null redis.passwordSecret must be refused while Redis is enabled\n' >&2
  exit 1
}
if ! grep -q "missing property 'passwordSecret'" <<<"$schema_error"; then
  printf 'The schema must be what refuses a null redis.passwordSecret, naming the property\n' >&2
  exit 1
fi

# The template guard behind it, for `--skip-schema-validation`, which renders
# straight past the schema. Its job is to replace the nil-pointer message, so that
# is what is asserted — both that its own sentence appears and that the raw Go
# template error does not.
template_error=$(helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system --kube-version "$kube_version" \
  --values "${repo_root}/charts/platform/values.local.yaml.example" \
  --values "$redis_values" --skip-schema-validation 2>&1 >/dev/null) && {
  printf 'The template must refuse a null redis.passwordSecret even past the schema\n' >&2
  exit 1
}
if ! grep -q 'platform.redis.passwordSecret is required' <<<"$template_error"; then
  printf 'Past the schema, the refusal must name the value rather than a nil pointer\n' >&2
  exit 1
fi
if grep -q 'nil pointer' <<<"$template_error"; then
  printf 'The template guard is gone; a null passwordSecret fails as a nil pointer\n' >&2
  exit 1
fi

# ...and it is required only when Redis is actually installed. A cluster that has
# switched Redis off must not be made to invent a Secret reference for it.
printf 'platform:\n  redis:\n    enabled: false\n    passwordSecret: null\n' >"$redis_values"
helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system --kube-version "$kube_version" \
  --values "${repo_root}/charts/platform/values.local.yaml.example" \
  --values "$redis_values" >/dev/null

# The password comes from a Secret rather than from values; this repository is
# public. Asserted on the REDIS_PASSWORD entry ITSELF rather than as two
# independent greps: separate checks for the name and for a secretKeyRef both pass
# on a manifest where the secret reference belongs to some other variable and the
# password is inline, which is exactly the state worth failing on.
redis_password_env=$(grep -A3 'name: REDIS_PASSWORD' <<<"$redis_deploy")
grep -q 'valueFrom' <<<"$redis_password_env"
grep -q 'secretKeyRef' <<<"$redis_password_env"

# ...and authentication is not the only control. The NetworkPolicy is what says a
# leaked credential can only be spent from a namespace somebody labelled.
#
# Checked where the label actually has to be — under the ingress rule's
# namespaceSelector — rather than anywhere in the document. The loose form passes
# on a policy that merely mentions the label in a comment or carries it as its own
# metadata, neither of which admits anybody.
grep -q 'kind: NetworkPolicy' <<<"$redis"
grep -A2 'namespaceSelector:' <<<"$redis" | grep -q 'home-lab.example/redis-access: "true"'

# ...and that label is pinned, because the admin panel grants Redis access by
# writing exactly it. A different key here would let the panel report a grant
# that the NetworkPolicy never honours. Asserted on the message: the schema must
# be what refuses it, naming the property.
label_error=$(helm template home-lab-platform "${repo_root}/charts/platform" \
  --namespace platform-system \
  --set nfs-provisioner.nfs.server=nfs.example.invalid \
  --set nfs-provisioner.nfs.path=/exports/kubernetes \
  --set platform.redis.clientNamespaceLabel.key=example.com/other \
  --show-only templates/redis.yaml 2>&1 >/dev/null) && {
  printf 'A Redis client label other than the one the admin panel writes must be refused\n' >&2
  exit 1
}
if ! grep -q 'clientNamespaceLabel' <<<"$label_error"; then
  printf 'The refusal must name clientNamespaceLabel; got: %s\n' "$label_error" >&2
  exit 1
fi

# Every public route goes through cloudflared, so its replicas must be kept on
# separate nodes by a rule, not a preference: a preference let both settle on one
# worker after a drain, where one node failure takes every route down. The
# rollout must not surge, or with two workers the new pod has nowhere to go, and
# a PodDisruptionBudget must stop a drain taking both at once.
# One document of the rendered cloudflared template, by kind, with each line
# trimmed so a field can be matched exactly rather than as a substring.
cloudflared_doc() {
  awk -v kind="$1" '
    /^# Source: / { in_file = ($0 == "# Source: home-lab-platform/templates/cloudflared.yaml") }
    !in_file { next }
    /^---/ { if (doc_kind == kind) printf "%s", doc; doc = ""; doc_kind = ""; next }
    /^kind: / { doc_kind = $2 }
    { line = $0; sub(/^[ \t-]+/, "", line); doc = doc line "\n" }
    END { if (doc_kind == kind) printf "%s", doc }
  ' "$output_file"
}

# require_line DOC LINE MESSAGE fails unless DOC holds LINE exactly.
require_line() {
  if ! grep -qxF -- "$2" <<<"$1"; then
    printf '%s\n' "$3" >&2
    exit 1
  fi
}

deployment=$(cloudflared_doc Deployment)
budget=$(cloudflared_doc PodDisruptionBudget)
[[ -n $deployment ]] || { printf 'cloudflared Deployment did not render\n' >&2; exit 1; }
[[ -n $budget ]] || { printf 'cloudflared must have a PodDisruptionBudget\n' >&2; exit 1; }

# Under podAntiAffinity specifically: podAffinity takes the same field names and
# means the opposite, so the rule's parent has to be checked as well as the rule.
anti_affinity_rule=$(awk 'previous == "podAntiAffinity:" { print } { previous = $0 }' <<<"$deployment")
require_line "$anti_affinity_rule" 'requiredDuringSchedulingIgnoredDuringExecution:' \
  'cloudflared replicas must be kept apart by required pod anti-affinity'
if grep -qxF 'preferredDuringSchedulingIgnoredDuringExecution:' <<<"$deployment"; then
  printf 'cloudflared anti-affinity must not be a preference\n' >&2
  exit 1
fi
require_line "$deployment" 'topologyKey: kubernetes.io/hostname' \
  'cloudflared anti-affinity must spread replicas across nodes'
require_line "$deployment" 'maxSurge: 0' 'cloudflared must roll out without surging'
require_line "$deployment" 'maxUnavailable: 1' 'cloudflared must replace one pod at a time'
require_line "$budget" 'maxUnavailable: 1' 'cloudflared PodDisruptionBudget must allow one pod down, no more'
# The selector specifically: the budget's own labels carry the same pair, so a
# match anywhere in the document would pass with a selector that matches nothing.
budget_selector=$(awk 'previous == "matchLabels:" { print } { previous = $0 }' <<<"$budget")
require_line "$budget_selector" 'app.kubernetes.io/name: cloudflared' \
  'cloudflared PodDisruptionBudget must select the connector pods'

printf 'Platform chart validation passed.\n'
