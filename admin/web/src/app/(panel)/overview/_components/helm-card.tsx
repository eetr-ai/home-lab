import { ChevronRight, ShipWheel } from "lucide-react";
import Link from "next/link";
import { Banner } from "@/components/ui/banner";
import { Card } from "@/components/ui/card";
import type { ActionResult } from "@/lib/api/result";
import type { HelmDeploymentSummary, HelmRelease } from "@/lib/api/types";
import { notInstalledCount, releaseRows, summarizeReleases } from "@/lib/helm/overview";
import { StatusBadge } from "../../helm/_components/status-badge";
import { StateBadge } from "../../helm/deployments/_components/state-badge";

const SUMMARY_TONE = {
	normal: "text-muted-foreground",
	warning: "text-warning-fg",
	danger: "text-danger-fg",
} as const;

const releaseHref = (release: HelmRelease) =>
	`/helm/dashboard/${encodeURIComponent(release.namespace)}/${encodeURIComponent(release.name)}`;

/**
 * Every Helm release on the cluster, its status and chart version, and — where
 * this lab declared it — whether the declaration and the cluster agree.
 *
 * Live releases are the rows because that is what runs; the declarations only
 * mark them. A failed read of the declarations costs the marks, never the rows.
 */
export function HelmCard({
	releases,
	deployments,
}: {
	releases: ActionResult<HelmRelease[]>;
	deployments: ActionResult<HelmDeploymentSummary[]>;
}) {
	return (
		<Card>
			<h2 className="mb-1 text-lg font-medium">
				<Link
					href="/helm/dashboard"
					className="group inline-flex items-center gap-2 rounded-control outline-none ring-brand focus-visible:ring-2"
				>
					<ShipWheel className="h-5 w-5" />
					<span className="group-hover:underline">Helm releases</span>
					<ChevronRight className="h-4 w-4 text-muted-foreground" />
				</Link>
			</h2>
			{releases.ok ? (
				<Releases releases={releases.data} deployments={deployments.ok ? deployments.data : null} />
			) : (
				<Banner variant="error" message={releases.error} />
			)}
		</Card>
	);
}

function Releases({
	releases,
	deployments,
}: {
	releases: HelmRelease[];
	deployments: HelmDeploymentSummary[] | null;
}) {
	const rows = releaseRows(releases, deployments);
	const summary = summarizeReleases(rows, notInstalledCount(releases, deployments));
	return (
		<>
			<p className={`mb-3 text-sm ${SUMMARY_TONE[summary.tone]}`}>{summary.text}</p>
			{rows.length > 0 ? (
				<ul className="-mx-2 divide-y divide-border">
					{rows.map(({ release, drift }) => (
						<li key={`${release.namespace}/${release.name}`}>
							<Link
								href={releaseHref(release)}
								title={release.description}
								className="group flex items-center gap-3 rounded-control px-2 py-2 text-sm outline-none ring-brand transition-colors hover:bg-surface-hover focus-visible:ring-2"
							>
								<span className="min-w-0 truncate">
									<span className="font-medium group-hover:underline">{release.name}</span>
									<span className="ml-2 text-xs text-muted-foreground">{release.namespace}</span>
								</span>
								<StatusBadge status={release.status} />
								{drift ? <StateBadge state={drift} /> : null}
								<span className="ml-auto shrink-0 font-mono text-xs text-muted-foreground">
									{release.chartVersion}
								</span>
							</Link>
						</li>
					))}
				</ul>
			) : null}
		</>
	);
}
