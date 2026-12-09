import { Fragment } from "react";
import { Cpu, Package, Server, Ship, Tags } from "lucide-react";
import { Table, TBody, THead, Td, Th } from "@/components/ui/table";
import type { ClusterVersions, NodeVersions } from "@/lib/api/types";
import {
	formatRuntime,
	groupByNamespace,
	kubeletsBehind,
	spreadAcross,
	type NodeSpread,
} from "@/lib/kube/versions";
import { plural } from "./plural";
import { Stat } from "../../_components/stat";

/**
 * The second line of a node-level tile: "on all 3 nodes" when the cluster
 * agrees, and otherwise which nodes run what — the disagreement is the news.
 */
function spreadDetail(spread: NodeSpread[], total: number): string {
	if (spread.length <= 1) return `on ${total === 1 ? "the only node" : `all ${total} nodes`}`;
	return spread.map((entry) => `${entry.value} on ${entry.nodes.join(", ")}`).join("; ");
}

/** One node-level field as a tile: the most common value, and where it differs. */
function NodeFieldStat({
	label,
	icon,
	nodes,
	field,
}: {
	label: string;
	icon: typeof Server;
	nodes: NodeVersions[];
	field: (node: NodeVersions) => string;
}) {
	const spread = spreadAcross(nodes, field);
	return (
		<Stat
			icon={icon}
			label={label}
			value={<span className="text-lg">{spread[0]?.value ?? "—"}</span>}
			detail={spreadDetail(spread, nodes.length)}
			tone={spread.length > 1 ? "warning" : "normal"}
		/>
	);
}

/** The cluster and node software, one tile per layer. */
function Platform({ versions }: { versions: ClusterVersions }) {
	const { kubernetes, nodes } = versions;
	const behind = kubeletsBehind(kubernetes, nodes);
	return (
		<div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
			<Stat
				icon={Ship}
				label="Kubernetes"
				value={kubernetes}
				detail={
					behind.length === 0
						? `every kubelet at ${kubernetes}`
						: `${plural(behind.length, "kubelet")} behind: ${behind
								.map((node) => `${node.name} at ${node.kubelet}`)
								.join(", ")}`
				}
				tone={behind.length > 0 ? "warning" : "normal"}
			/>
			<NodeFieldStat
				label="Container runtime"
				icon={Package}
				nodes={nodes}
				field={(node) => formatRuntime(node.containerRuntime)}
			/>
			<NodeFieldStat label="Kernel" icon={Cpu} nodes={nodes} field={(node) => node.kernel} />
			<NodeFieldStat label="Operating system" icon={Server} nodes={nodes} field={(node) => node.os} />
		</div>
	);
}

/** How a component's owner reads in the table. */
function ownerLabel(kind: string, workload: string): string {
	return kind === "StaticPod" ? `${workload} (static pod)` : `${kind} ${workload}`;
}

/**
 * Every image the workloads run, grouped by namespace.
 *
 * One table rather than a card per namespace: a table already draws its own
 * edge, and the namespace rows are what separates the groups.
 */
function Components({ versions }: { versions: ClusterVersions }) {
	const groups = groupByNamespace(versions.components);
	return (
		<Table minWidth="min-w-[640px]">
			<THead>
				<Th>Component</Th>
				<Th>Version</Th>
				<Th>Running as</Th>
			</THead>
			<TBody>
				{groups.map((group) => (
					<Fragment key={group.namespace}>
						<tr className="bg-surface-sunken">
							<Td colSpan={3} className="py-1.5 text-xs font-medium text-muted-foreground">
								{group.namespace}
							</Td>
						</tr>
						{group.components.map((component) => (
							<tr key={`${component.workload}\u0000${component.image}`}>
								<Td className="font-medium">{component.name}</Td>
								<Td className="font-mono text-xs" title={component.image}>
									{component.version}
								</Td>
								<Td className="text-muted-foreground">
									{ownerLabel(component.kind, component.workload)}
								</Td>
							</tr>
						))}
					</Fragment>
				))}
			</TBody>
		</Table>
	);
}

/**
 * What the lab runs, read off the cluster rather than taken from the
 * repository's pins — so a half-finished upgrade or a chart bumped by hand shows
 * up here as it is.
 */
export function VersionsSection({ versions }: { versions: ClusterVersions }) {
	return (
		<section className="flex flex-col gap-3">
			<h2 className="flex items-center gap-2 text-lg font-medium">
				<Tags className="h-5 w-5" />
				Versions
			</h2>
			<Platform versions={versions} />
			<Components versions={versions} />
		</section>
	);
}
