import { Cable } from "lucide-react";
import { SectionCard } from "@/components/ui/card";
import type { TunnelConnector, TunnelStatus } from "@/lib/api/types";
import {
	edgeLocations,
	formatLocations,
	summarizeTunnel,
	type TunnelState,
	type TunnelSummary,
} from "@/lib/tunnel/summary";
import { plural } from "./plural";

const STATE_TONE: Record<TunnelState, string> = {
	healthy: "text-success-fg",
	degraded: "text-warning-fg",
	down: "text-danger-fg",
	absent: "text-muted-foreground",
};

/** A suffix for when some ready connectors could not be measured. */
function unmeasuredNote(summary: TunnelSummary): string {
	return summary.unmeasured > 0 ? ` (metrics unavailable for ${summary.unmeasured})` : "";
}

/** The one-line verdict, coloured by state. */
function headline(summary: TunnelSummary, status: TunnelStatus): string {
	switch (summary.state) {
		case "healthy":
			return `Healthy — ${plural(summary.total, "connector")}, ${plural(summary.connections, "edge connection")}${unmeasuredNote(summary)}`;
		case "degraded":
			return `Degraded — ${summary.ready} of ${summary.total} connectors ready${unmeasuredNote(summary)}`;
		case "down":
			return "Down — no connector is ready, so the public routes are unreachable";
		case "absent":
			return `No connectors found in ${status.namespace} (${status.selector})`;
	}
}

/** One connector: where it runs, whether it is up, and what it is carrying. */
function ConnectorRow({ connector }: { connector: TunnelConnector }) {
	const locations = formatLocations(edgeLocations(connector));
	return (
		<li className="py-2 text-sm">
			<div className="flex items-baseline justify-between gap-3">
				<span className="truncate font-medium" title={connector.pod}>
					{connector.node || connector.pod}
				</span>
				<span className={connector.ready ? "text-success-fg" : "text-danger-fg"}>
					{connector.ready ? "ready" : "not ready"}
				</span>
			</div>
			{connector.problem ? (
				<p className="text-xs text-danger-fg">{connector.problem}</p>
			) : (
				<p className="text-xs text-muted-foreground">
					{plural(connector.connections, "connection")}
					{locations ? ` to ${locations}` : ""} · {plural(connector.requests, "request")},{" "}
					<span className={connector.errors > 0 ? "text-warning-fg" : undefined}>
						{plural(connector.errors, "error")}
					</span>
					{connector.version ? ` · cloudflared ${connector.version}` : ""}
				</p>
			)}
		</li>
	);
}

/**
 * The Cloudflare tunnel, which every public route arrives through.
 *
 * The verdict comes first because it is what someone opening the dashboard after
 * a site went dark wants; the rows say which connector is the problem. Request
 * counts are since each connector started, not a rate.
 */
export function TunnelCard({ status }: { status: TunnelStatus }) {
	const summary = summarizeTunnel(status);
	return (
		<SectionCard title="Cloudflare tunnel" icon={Cable}>
			<p className={`text-sm font-medium ${STATE_TONE[summary.state]}`}>{headline(summary, status)}</p>
			{summary.sharedNode ? (
				<p className="mt-1 text-xs text-warning-fg">
					Every ready connector runs on {summary.sharedNode}: if that node goes down, so does the tunnel.
				</p>
			) : null}
			{status.connectors.length > 0 ? (
				<ul className="mt-2 divide-y divide-border">
					{status.connectors.map((connector) => (
						<ConnectorRow key={connector.pod} connector={connector} />
					))}
				</ul>
			) : null}
		</SectionCard>
	);
}
