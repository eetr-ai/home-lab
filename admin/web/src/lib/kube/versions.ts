import type { ComponentVersion, NodeVersions } from "@/lib/api/types";

/** One value a node-level field takes, and the nodes reporting it. */
export interface NodeSpread {
	value: string;
	nodes: string[];
}

/**
 * The distinct values one field takes across the nodes, most common first.
 *
 * A cluster that is not mid-upgrade answers with one entry, and that is what the
 * dashboard wants to show at a glance; more than one is itself the news, so the
 * nodes behind each value come along to say where the odd one out is.
 */
export function spreadAcross(
	nodes: NodeVersions[],
	field: (node: NodeVersions) => string,
): NodeSpread[] {
	const byValue = new Map<string, string[]>();
	for (const node of nodes) {
		const value = field(node) || "unknown";
		const names = byValue.get(value) ?? [];
		names.push(node.name);
		byValue.set(value, names);
	}
	return [...byValue.entries()]
		.map(([value, names]) => ({ value, nodes: names }))
		.sort((a, b) => b.nodes.length - a.nodes.length || a.value.localeCompare(b.value));
}

/**
 * The nodes whose kubelet is not at the API server's version.
 *
 * Kubernetes allows kubelets to trail the control plane, so this is not an
 * error — but outside an upgrade it means one was left behind.
 */
export function kubeletsBehind(server: string, nodes: NodeVersions[]): NodeVersions[] {
	return nodes.filter((node) => node.kubelet !== server);
}

/**
 * "containerd://2.2.2" as "containerd 2.2.2".
 *
 * The kubelet reports the runtime as a URI-ish string; the scheme is the
 * runtime's name and the rest its version.
 */
export function formatRuntime(runtime: string): string {
	const [name, version] = runtime.split("://");
	return version ? `${name} ${version}` : runtime;
}

/** The components of one namespace. */
export interface ComponentGroup {
	namespace: string;
	components: ComponentVersion[];
}

/**
 * Components grouped by namespace, in the order they arrive.
 *
 * The API sorts by namespace and then workload, so grouping is a single pass
 * and keeps both orders; it does not sort again.
 */
export function groupByNamespace(components: ComponentVersion[]): ComponentGroup[] {
	const groups: ComponentGroup[] = [];
	for (const component of components) {
		const last = groups.at(-1);
		if (last && last.namespace === component.namespace) {
			last.components.push(component);
		} else {
			groups.push({ namespace: component.namespace, components: [component] });
		}
	}
	return groups;
}
