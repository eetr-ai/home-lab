import type { ClusterVersions, ComponentVersion, NodeVersions } from "@/lib/api/types";

/** One line of the versions card: a component and the version it runs. */
export interface VersionEntry {
	name: string;
	version: string;
	/** Where the cluster disagrees with itself, e.g. "7.0.0-44-generic on cp-1". */
	note?: string;
	/**
	 * The full image reference, set only when another entry in the group shows
	 * the same name and version from a different image — two digests behind one
	 * tag, say — so the card does not hide the split.
	 */
	detail?: string;
	/** A stable identity for rendering: the image, or the name for cluster lines. */
	key: string;
}

/** A titled run of entries: the cluster itself, or one namespace. */
export interface VersionGroup {
	title: string;
	entries: VersionEntry[];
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
	return { name, key: name, version: common?.value ?? "unknown", ...(note ? { note } : {}) };
}

/**
 * The cluster's own software: Kubernetes first, then what every node runs.
 *
 * The kubelet is compared against the API server rather than listed beside it,
 * because outside an upgrade they match and a second identical line is noise.
 */
export function clusterGroup(versions: ClusterVersions): VersionGroup {
	const { kubernetes, nodes } = versions;
	const behind = nodes.filter((node) => node.kubelet !== kubernetes);
	const kubeletNote = behind.map((node) => `kubelet ${node.kubelet} on ${node.name}`).join("; ");
	return {
		title: "Cluster",
		entries: [
			{
				name: "Kubernetes",
				key: "Kubernetes",
				version: kubernetes,
				...(kubeletNote ? { note: kubeletNote } : {}),
			},
			nodeEntry("Container runtime", nodes, (node) => formatRuntime(node.containerRuntime)),
			nodeEntry("Kernel", nodes, (node) => node.kernel),
			nodeEntry("Operating system", nodes, (node) => node.os),
		],
	};
}

/**
 * Components by namespace, one entry per image.
 *
 * The API reports an image once per workload that runs it, which is right for
 * the API and too much for a card: Calico's one image runs in four workloads.
 * Here it is one line. Identity is the full image reference, so two images that
 * share a tag but differ by digest stay two lines, each showing its reference.
 * Order is kept as the API sent it — namespace, then workload — so grouping is a
 * single pass.
 */
export function componentGroups(components: ComponentVersion[]): VersionGroup[] {
	const groups: VersionGroup[] = [];
	const seen = new Set<string>();
	for (const component of components) {
		let group = groups.at(-1);
		if (!group || group.title !== component.namespace) {
			group = { title: component.namespace, entries: [] };
			groups.push(group);
		}
		const key = `${component.namespace}\u0000${component.image}`;
		if (seen.has(key)) continue;
		seen.add(key);
		group.entries.push({ name: component.name, version: component.version, key: component.image });
	}
	for (const group of groups) markCollisions(group.entries);
	return groups;
}

/** Give each entry whose name and version another entry shares its full reference. */
function markCollisions(entries: VersionEntry[]): void {
	const counts = new Map<string, number>();
	const label = (entry: VersionEntry) => `${entry.name}\u0000${entry.version}`;
	for (const entry of entries) counts.set(label(entry), (counts.get(label(entry)) ?? 0) + 1);
	for (const entry of entries) {
		if ((counts.get(label(entry)) ?? 0) > 1) entry.detail = entry.key;
	}
}
