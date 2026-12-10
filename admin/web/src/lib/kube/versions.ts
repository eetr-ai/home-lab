import type { ClusterVersions, NodeVersions } from "@/lib/api/types";

/** One piece of the cluster's own software and the version it runs. */
export interface VersionEntry {
	name: string;
	version: string;
	/** Where the cluster disagrees with itself, e.g. "7.0.0-44-generic on cp-1". */
	note?: string;
}

/** One value a node-level field takes, and the nodes reporting it. */
export interface NodeSpread {
	value: string;
	nodes: string[];
}

/**
 * The distinct values one field takes across the nodes, most common first.
 *
 * A cluster that is not mid-upgrade answers with one entry; more than one is
 * itself the news, so the nodes behind each value come along.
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

/** "containerd://2.2.2" as "containerd 2.2.2". */
export function formatRuntime(runtime: string): string {
	const [name, version] = runtime.split("://");
	return version ? `${name} ${version}` : runtime;
}

/** A node-level field as one entry: the common value, and any node that differs. */
function nodeEntry(
	name: string,
	nodes: NodeVersions[],
	field: (node: NodeVersions) => string,
): VersionEntry {
	const [common, ...others] = spreadAcross(nodes, field);
	const note = others.map((other) => `${other.value} on ${other.nodes.join(", ")}`).join("; ");
	return { name, version: common?.value ?? "unknown", ...(note ? { note } : {}) };
}

/**
 * The cluster's own software: Kubernetes first, then what every node runs.
 *
 * The kubelet is compared against the API server rather than listed beside it,
 * because outside an upgrade they match and a second identical line is noise.
 */
export function clusterVersions(versions: ClusterVersions): VersionEntry[] {
	const { kubernetes, nodes } = versions;
	const behind = nodes.filter((node) => node.kubelet !== kubernetes);
	const kubeletNote = behind.map((node) => `kubelet ${node.kubelet} on ${node.name}`).join("; ");
	return [
		{ name: "Kubernetes", version: kubernetes, ...(kubeletNote ? { note: kubeletNote } : {}) },
		nodeEntry("Container runtime", nodes, (node) => formatRuntime(node.containerRuntime)),
		nodeEntry("Kernel", nodes, (node) => node.kernel),
		nodeEntry("Operating system", nodes, (node) => node.os),
	];
}

/**
 * The cluster's versions as the Nodes tile wears them: Kubernetes in the corner,
 * everything else — and any node that disagrees — in its tooltip. Warning when
 * anything disagrees, which outside an upgrade nothing should.
 */
export function nodesBadge(versions: ClusterVersions): { version: string; title: string; skewed: boolean } {
	const [kubernetes, ...rest] = clusterVersions(versions);
	const lines = [kubernetes, ...rest].map(
		(entry) => `${entry.name}: ${entry.version}${entry.note ? ` (${entry.note})` : ""}`,
	);
	return {
		version: kubernetes.version,
		title: lines.join("\n"),
		skewed: [kubernetes, ...rest].some((entry) => entry.note),
	};
}
