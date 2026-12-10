import { Cable } from "lucide-react";
import type { TunnelStatus } from "@/lib/api/types";
import { summarizeTunnel, tunnelVersion, type TunnelState, type TunnelSummary } from "@/lib/tunnel/summary";
import { plural } from "./plural";
import { Stat } from "../../_components/stat";

const STATE_WORD: Record<TunnelState, string> = {
	healthy: "Healthy",
	degraded: "Degraded",
	down: "Down",
	absent: "Not found",
};

const STATE_TONE: Record<TunnelState, "normal" | "warning" | "danger"> = {
	healthy: "normal",
	degraded: "warning",
	down: "danger",
	absent: "warning",
};

/** The second line: what it is carrying, or what is wrong with it. */
function detail(summary: TunnelSummary, status: TunnelStatus): string {
	const unmeasured = summary.unmeasured > 0 ? `, metrics unavailable for ${summary.unmeasured}` : "";
	switch (summary.state) {
		case "healthy":
			// The single point of failure outranks the counts: everything is up, and
			// one node going down still takes every public route with it.
			if (summary.sharedNode) return `Every connector runs on ${summary.sharedNode}`;
			return `${plural(summary.total, "connector")}, ${plural(summary.connections, "edge connection")}${unmeasured}`;
		case "degraded":
			return `${summary.ready} of ${summary.total} connectors ready${unmeasured}`;
		case "down":
			return "No connector is ready: public routes are unreachable";
		case "absent":
			return `No connectors in ${status.namespace} (${status.selector})`;
	}
}

/**
 * The Cloudflare tunnel, which every public route arrives through, as one tile.
 *
 * The verdict is the figure, because it is what someone opening the dashboard
 * after a site went dark wants. Which connector is the problem is one click away
 * on the pods of the tunnel's namespace. Not a named workload: connectors are
 * found by a configurable label selector, and the status does not say which
 * workload owns them, so a fixed Deployment name could lead nowhere.
 */
export function TunnelCard({ status }: { status: TunnelStatus }) {
	const summary = summarizeTunnel(status);
	const version = tunnelVersion(status);
	return (
		<Stat
			icon={Cable}
			label="Cloudflare tunnel"
			value={STATE_WORD[summary.state]}
			detail={detail(summary, status)}
			tone={summary.sharedNode && summary.state === "healthy" ? "warning" : STATE_TONE[summary.state]}
			badge={version ? `cloudflared ${version.version}` : undefined}
			badgeTitle={version?.note}
			badgeTone={version?.note ? "warning" : "normal"}
			href={`/kubernetes/pods?namespace=${encodeURIComponent(status.namespace)}`}
		/>
	);
}
