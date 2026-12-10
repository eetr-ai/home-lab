import { call, seg } from "./http";
import { isAllNamespaces, type NamespaceScope } from "@/lib/kube/scope";
import type { ActionResult } from "./result";
import type {
	ClusterEvent,
	ClusterNode,
	ClusterSummary,
	ClusterVersions,
	CreateNamespace,
	Namespace,
	Pod,
	PutSecret,
	EditSecret,
	SecretRef,
	SecretSummary,
	Storage,
	Workload,
	WorkloadDetail,
	JobListing,
} from "./types";

/**
 * The cluster operations. Mirrors admin/api/internal/kube.
 *
 * Reads, plus the two writes the panel offers: rolling a workload's pods and
 * changing its replica count. Both are reversible and neither can create or
 * delete anything — what a workload *is* still comes from this repository's Helm
 * releases. The API's ClusterRole holds exactly the verbs for those two and
 * nothing more.
 *
 * Namespaces can also be created and deleted, which is the one place the panel
 * brings something into being. What it may not delete is decided by the API, and
 * a namespace arrives already carrying that answer.
 *
 * Pod logs are not here. They stream, and `call()` buffers a whole response and
 * gives up after twenty seconds — see src/app/api/kubernetes/logs/route.ts.
 */

export function listNamespaces(): Promise<ActionResult<Namespace[]>> {
	return call<Namespace[]>("GET", "/api/kubernetes/namespaces");
}

export function readNamespace(namespace: string): Promise<ActionResult<Namespace>> {
	return call<Namespace>("GET", `/api/kubernetes/namespaces/${seg(namespace)}`);
}

export function createNamespace(request: CreateNamespace): Promise<ActionResult<Namespace>> {
	return call<Namespace>("POST", "/api/kubernetes/namespaces", request);
}

/**
 * Deletes a namespace and everything in it.
 *
 * `force` is only about emptiness — the API refuses a namespace that still runs
 * workloads without it. It is not a way past protection, and a protected
 * namespace is refused either way.
 */
export function deleteNamespace(namespace: string, force: boolean): Promise<ActionResult<void>> {
	const query = force ? "?force=true" : "";
	return call<void>("DELETE", `/api/kubernetes/namespaces/${seg(namespace)}${query}`);
}

/**
 * Writes an Opaque Secret into a namespace, so a credential the panel just
 * issued reaches the chart that will use it.
 *
 * The API refuses a protected namespace and one the panel does not manage, and
 * answers 409 when a Secret of that name is already there unless `overwrite` is
 * set. Nothing reads a value back: the response carries the keys.
 */
export function putSecret(
	namespace: string,
	name: string,
	request: PutSecret,
): Promise<ActionResult<SecretRef>> {
	return call<SecretRef>(
		"PUT",
		`/api/kubernetes/namespaces/${seg(namespace)}/secrets/${seg(name)}`,
		request,
	);
}

/**
 * The Secrets in a namespace, without any of their contents.
 *
 * Names, types, keys and ages. Each row carries whether the panel will delete or
 * edit it, so the list and the buttons on it cannot disagree with what the API
 * would answer.
 */
export function listSecrets(namespace: string): Promise<ActionResult<SecretSummary[]>> {
	return call<SecretSummary[]>("GET", `/api/kubernetes/namespaces/${seg(namespace)}/secrets`);
}

/**
 * Remove a Secret.
 *
 * Nothing checks whether a workload is using it. Deleting a Secret a running
 * release reads will break it at the next restart, and that is the operator's
 * call — which is why the confirmation is in front of this rather than inside it.
 */
export function deleteSecret(namespace: string, name: string): Promise<ActionResult<void>> {
	return call<void>("DELETE", `/api/kubernetes/namespaces/${seg(namespace)}/secrets/${seg(name)}`);
}

/**
 * Replace, add and remove keys on a Secret that already exists.
 *
 * This writes the Secret and stops. Pods already running hold the old values
 * until something restarts them, and the panel says so rather than reporting an
 * edit as though it had taken effect.
 */
export function editSecret(
	namespace: string,
	name: string,
	request: EditSecret,
): Promise<ActionResult<SecretRef>> {
	return call<SecretRef>(
		"PATCH",
		`/api/kubernetes/namespaces/${seg(namespace)}/secrets/${seg(name)}`,
		request,
	);
}

/**
 * Enrols a namespace as a Helm target, or repairs an enrolment that is there and
 * wrong. One call for both, because they are the same request.
 */
export function enrolNamespace(namespace: string): Promise<ActionResult<Namespace>> {
	return call<Namespace>(
		"POST",
		`/api/kubernetes/namespaces/${seg(namespace)}/helm-enrolment`,
	);
}

/** Removes the role bindings, after which the panel can neither deploy into the
 * namespace nor read its releases. */
export function revokeNamespace(namespace: string): Promise<ActionResult<void>> {
	return call<void>(
		"DELETE",
		`/api/kubernetes/namespaces/${seg(namespace)}/helm-enrolment`,
	);
}

/** Labels the namespace so the platform's Redis NetworkPolicy admits it. That
 *  label and nothing else is written. */
export function grantRedisAccess(namespace: string): Promise<ActionResult<Namespace>> {
	return call<Namespace>("PUT", `/api/kubernetes/namespaces/${seg(namespace)}/redis-access`);
}

/** Removes that label. Open connections stay open until they reconnect. */
export function revokeRedisAccess(namespace: string): Promise<ActionResult<Namespace>> {
	return call<Namespace>("DELETE", `/api/kubernetes/namespaces/${seg(namespace)}/redis-access`);
}

/**
 * The three listings that answer for one namespace or for the whole cluster.
 *
 * Two routes each, chosen here rather than at every call site. The API keeps them
 * apart on purpose — it refuses an empty namespace, so a dropped path segment
 * cannot widen a scoped request into a cluster-wide one — and this is the one
 * place that knows which of the two a scope means.
 *
 * Secrets are deliberately absent from this shape. The panel's grant for them is
 * bound per namespace by enrolment rather than held cluster-wide, so there is no
 * route to call and no answer to give; the Secrets page asks for a namespace
 * instead.
 */
export function listWorkloads(scope: NamespaceScope): Promise<ActionResult<Workload[]>> {
	return isAllNamespaces(scope)
		? call<Workload[]>("GET", "/api/kubernetes/workloads")
		: call<Workload[]>("GET", `/api/kubernetes/namespaces/${seg(scope)}/workloads`);
}

export function listPods(scope: NamespaceScope): Promise<ActionResult<Pod[]>> {
	return isAllNamespaces(scope)
		? call<Pod[]>("GET", "/api/kubernetes/pods")
		: call<Pod[]>("GET", `/api/kubernetes/namespaces/${seg(scope)}/pods`);
}

export function listJobs(scope: NamespaceScope): Promise<ActionResult<JobListing>> {
	return isAllNamespaces(scope)
		? call<JobListing>("GET", "/api/kubernetes/jobs")
		: call<JobListing>("GET", `/api/kubernetes/namespaces/${seg(scope)}/jobs`);
}

export function listEvents(scope: NamespaceScope): Promise<ActionResult<ClusterEvent[]>> {
	return isAllNamespaces(scope)
		? call<ClusterEvent[]>("GET", "/api/kubernetes/events")
		: call<ClusterEvent[]>("GET", `/api/kubernetes/namespaces/${seg(scope)}/events`);
}

export function listNodes(): Promise<ActionResult<ClusterNode[]>> {
	return call<ClusterNode[]>("GET", "/api/kubernetes/nodes");
}

export function readStorage(): Promise<ActionResult<Storage>> {
	return call<Storage>("GET", "/api/kubernetes/storage");
}

export function readSummary(): Promise<ActionResult<ClusterSummary>> {
	return call<ClusterSummary>("GET", "/api/kubernetes/summary");
}

export function readVersions(): Promise<ActionResult<ClusterVersions>> {
	return call<ClusterVersions>("GET", "/api/kubernetes/versions");
}

export function readWorkload(
	kind: string,
	namespace: string,
	name: string,
): Promise<ActionResult<WorkloadDetail>> {
	return call<WorkloadDetail>(
		"GET",
		`/api/kubernetes/namespaces/${seg(namespace)}/workloads/${seg(kind)}/${seg(name)}`,
	);
}

export function restartWorkload(
	kind: string,
	namespace: string,
	name: string,
): Promise<ActionResult<void>> {
	return call<void>(
		"POST",
		`/api/kubernetes/namespaces/${seg(namespace)}/workloads/${seg(kind)}/${seg(name)}/restart`,
	);
}

export function scaleWorkload(
	kind: string,
	namespace: string,
	name: string,
	replicas: number,
): Promise<ActionResult<void>> {
	return call<void>(
		"PUT",
		`/api/kubernetes/namespaces/${seg(namespace)}/workloads/${seg(kind)}/${seg(name)}/scale`,
		{ replicas },
	);
}
