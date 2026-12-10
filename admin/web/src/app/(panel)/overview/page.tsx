import { LayoutDashboard, Leaf } from "lucide-react";
import { listDeployments, listReleases } from "@/app/actions/helm";
import { readSummary, readVersions } from "@/app/actions/kube";
import {
	listDatabases as listMongoDatabases,
	readServer as readMongoServer,
} from "@/app/actions/mongo";
import {
	listDatabases as listPostgresDatabases,
	readServer as readPostgresServer,
} from "@/app/actions/postgres";
import { readTunnel } from "@/app/actions/tunnel";
import { Banner } from "@/components/ui/banner";
import { PageHeader } from "@/components/ui/page-header";
import { PostgresIcon } from "@/components/ui/postgres-icon";
import { ClusterCapacity, ClusterCounts, ClusterTotals } from "./_components/cluster-section";
import { DatabaseStat } from "./_components/database-stat";
import { HelmCard } from "./_components/helm-card";
import { TunnelCard } from "./_components/tunnel-card";

export const dynamic = "force-dynamic";

/**
 * The panel's landing page: what is running, what it is using, and what is wrong.
 *
 * The rollup across the cluster, the databases and Helm happens here rather than
 * in the API. The Go slices do not import each other — see
 * docs/contributing/layer-conventions.md — and a dashboard spanning all of them is
 * exactly the change that would tempt one to. The BFF is where a view that
 * crosses slices belongs.
 *
 * Every tile reports its own failure rather than one banner standing in for the
 * page. A database that is down must not blank the cluster tiles: the dashboard
 * earns its place precisely when something is broken. A version that cannot be
 * read costs only its badge.
 *
 * Versions sit in the corner of the tile they describe, and only there: the
 * dashboard is not an inventory of every image on the cluster. Each tile links to
 * the section it summarizes.
 */
export default async function OverviewPage() {
	const [cluster, versions, mongo, mongoServer, postgres, postgresServer, tunnel, releases, deployments] =
		await Promise.all([
			readSummary(),
			readVersions(),
			listMongoDatabases(),
			readMongoServer(),
			listPostgresDatabases(),
			readPostgresServer(),
			readTunnel(),
			listReleases(),
			listDeployments(),
		]);

	return (
		<main className="flex min-h-screen flex-col gap-6 p-6">
			<PageHeader
				icon={LayoutDashboard}
				title="Overview"
				description="What the lab is running, and what it is using to run it."
			/>

			{cluster.ok ? (
				<ClusterCounts summary={cluster.data} versions={versions.ok ? versions.data : null} />
			) : (
				<Banner variant="error" message={cluster.error} />
			)}

			<div className="grid gap-3 sm:grid-cols-3">
				<DatabaseStat
					label="PostgreSQL on disk"
					icon={PostgresIcon}
					result={postgres}
					server={postgresServer}
					href="/postgres"
				/>
				<DatabaseStat
					label="MongoDB on disk"
					icon={Leaf}
					result={mongo}
					server={mongoServer}
					href="/mongo"
				/>
				{tunnel.ok ? (
					<TunnelCard status={tunnel.data} />
				) : (
					<Banner variant="error" message={tunnel.error} />
				)}
			</div>

			{cluster.ok ? (
				<>
					<ClusterCapacity summary={cluster.data} />
					<ClusterTotals summary={cluster.data} />
				</>
			) : null}

			<HelmCard releases={releases} deployments={deployments} />
		</main>
	);
}
