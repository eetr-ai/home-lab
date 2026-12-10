import { Tags } from "lucide-react";
import { SectionCard } from "@/components/ui/card";
import type { ClusterVersions } from "@/lib/api/types";
import { clusterGroup, componentGroups, type VersionGroup } from "@/lib/kube/versions";

/** One titled run of name–version lines, laid out in columns. */
function Group({ group }: { group: VersionGroup }) {
	return (
		<div>
			<h3 className="mb-1.5 text-xs font-medium text-muted-foreground">{group.title}</h3>
			<dl className="grid gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
				{group.entries.map((entry) => (
					<div key={entry.key} className="py-1 text-sm">
						<div className="flex items-baseline justify-between gap-3">
							<dt className="truncate" title={entry.name}>
								{entry.name}
							</dt>
							<dd className="shrink-0 font-mono text-xs">{entry.version}</dd>
						</div>
						{entry.note ? <p className="text-xs text-warning-fg">{entry.note}</p> : null}
						{entry.detail ? (
							<p className="truncate font-mono text-xs text-muted-foreground" title={entry.detail}>
								{entry.detail}
							</p>
						) : null}
					</div>
				))}
			</dl>
		</div>
	);
}

/**
 * What the lab runs, in one card: the cluster and node software first, then
 * every component by namespace.
 *
 * Read off the cluster rather than taken from the repository's pins, so a
 * half-finished upgrade or a chart bumped by hand shows here as it is.
 */
export function VersionsSection({ versions }: { versions: ClusterVersions }) {
	const groups = [clusterGroup(versions), ...componentGroups(versions.components)];
	return (
		<SectionCard title="Versions" icon={Tags}>
			<div className="space-y-4">
				{groups.map((group) => (
					<Group key={group.title} group={group} />
				))}
			</div>
		</SectionCard>
	);
}
