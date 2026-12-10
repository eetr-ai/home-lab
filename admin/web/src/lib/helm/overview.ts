import type { HelmDeploymentState, HelmDeploymentSummary, HelmRelease } from "@/lib/api/types";
import { isPending } from "./status";

/**
 * The overview's Helm card: every live release, and where a declared deployment
 * disagrees with it.
 *
 * Kept out of the component for the reason lib/helm/status.ts is: which release
 * is worth a mark, and what order puts the bad news first, are rules rather than
 * formatting.
 */

/** A declaration that does not match what runs. `in-sync` is not worth a mark. */
export type Drift = Exclude<HelmDeploymentState, "in-sync">;

export interface ReleaseRow {
	release: HelmRelease;
	/** Set only when a declared deployment for this release is not in sync. */
	drift?: Drift;
}

export interface ReleasesSummary {
	text: string;
	tone: "normal" | "warning" | "danger";
}

const key = (namespace: string, name: string) => `${namespace}\u0000${name}`;

/** Lower sorts first: failed, then in progress, then drifted, then the rest. */
function rank(row: ReleaseRow): number {
	if (row.release.status === "failed") return 0;
	if (isPending(row.release.status)) return 1;
	if (row.drift) return 2;
	return 3;
}

/**
 * The releases joined to their declarations, worst first, then by namespace and
 * name.
 *
 * `deployments` is null when the declarations could not be read. The live
 * releases are still the answer then: the card loses its drift marks rather than
 * its rows, because a release list that vanished whenever the panel's own
 * database hiccupped would hide exactly the cluster state it exists to show.
 */
export function releaseRows(
	releases: HelmRelease[],
	deployments: HelmDeploymentSummary[] | null,
): ReleaseRow[] {
	const declared = new Map<string, HelmDeploymentSummary>();
	for (const deployment of deployments ?? []) {
		declared.set(key(deployment.namespace, deployment.releaseName), deployment);
	}

	return releases
		.map((release): ReleaseRow => {
			const state = declared.get(key(release.namespace, release.name))?.state;
			return state && state !== "in-sync" ? { release, drift: state } : { release };
		})
		.sort(
			(a, b) =>
				rank(a) - rank(b) ||
				a.release.namespace.localeCompare(b.release.namespace) ||
				a.release.name.localeCompare(b.release.name),
		);
}

/**
 * Declarations the API confirmed have no live release — declared and never
 * installed, or uninstalled by hand since. They have no row of their own, so the
 * summary line is where they show.
 *
 * Taken from each declaration's own state rather than inferred from the release
 * list: that list skips a namespace it could not read, and absence from an
 * incomplete list is not absence from the cluster. `unknown` is not counted
 * either — unreadable is not missing.
 */
export function notInstalledCount(deployments: HelmDeploymentSummary[] | null): number {
	return (deployments ?? []).filter((deployment) => deployment.state === "not-installed").length;
}

function count(n: number, one: string, many = `${one}s`): string {
	return `${n} ${n === 1 ? one : many}`;
}

/** The card's one-line verdict, coloured by the worst thing in it. */
export function summarizeReleases(rows: ReleaseRow[], notInstalled: number): ReleasesSummary {
	const failed = rows.filter((row) => row.release.status === "failed").length;
	const pending = rows.filter((row) => isPending(row.release.status)).length;
	const drifted = rows.filter((row) => row.drift).length;

	const problems: string[] = [];
	if (failed > 0) problems.push(`${failed} failed`);
	if (pending > 0) problems.push(`${pending} in progress`);
	if (drifted > 0) problems.push(`${drifted} out of step with ${drifted === 1 ? "its" : "their"} declaration`);
	if (notInstalled > 0) problems.push(`${count(notInstalled, "declaration")} not installed`);

	const tone = failed > 0 ? "danger" : problems.length > 0 ? "warning" : "normal";

	if (rows.length === 0) {
		return { text: problems.length > 0 ? `No releases; ${problems.join(", ")}` : "No releases on the cluster", tone };
	}
	if (problems.length > 0) return { text: `${count(rows.length, "release")}: ${problems.join(", ")}`, tone };

	const allDeployed = rows.every((row) => row.release.status === "deployed");
	return { text: `${count(rows.length, "release")}${allDeployed ? ", all deployed" : ""}`, tone };
}
