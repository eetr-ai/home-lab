import type { TunnelConnector, TunnelStatus } from "@/lib/api/types";

/** How the tunnel is doing, as one word the card can colour. */
export type TunnelState = "healthy" | "degraded" | "down" | "absent";

/** One Cloudflare data centre and how many connections reach it. */
export interface EdgeLocation {
	code: string;
	count: number;
}

/** What the card shows above the per-connector rows. */
export interface TunnelSummary {
	state: TunnelState;
	ready: number;
	total: number;
	/** Edge connections across the ready connectors whose metrics were read. */
	connections: number;
	/** Ready connectors whose metrics could not be read, so are not counted above. */
	unmeasured: number;
	/**
	 * Set when every ready connector runs on one node. Each is healthy on its own,
	 * and one node failure still takes the tunnel — and every public route — down.
	 */
	sharedNode?: string;
}

/**
 * The tunnel's state, from what its connectors report.
 *
 * Healthy needs every connector ready and holding at least one connection: a
 * connector cloudflared calls ready but whose metrics report none is not
 * carrying traffic. Some ready is degraded, none is down, and no connectors at all is
 * absent — a lab without a tunnel, or one whose connectors are looked for in the
 * wrong place, which the card says by naming where it looked.
 */
export function summarizeTunnel(status: TunnelStatus): TunnelSummary {
	const total = status.connectors.length;
	// A ready connector whose metrics did not answer is up: cloudflared said so.
	// Its zero is unknown rather than measured, so it counts as carrying traffic
	// and is reported as unmeasured, never as an outage.
	const carrying = status.connectors.filter(
		(c) => c.ready && (!c.metricsAvailable || c.connections > 0),
	);
	const ready = carrying.length;
	const connections = carrying.reduce((sum, c) => sum + (c.metricsAvailable ? c.connections : 0), 0);
	const unmeasured = carrying.filter((c) => !c.metricsAvailable).length;

	let state: TunnelState;
	if (total === 0) state = "absent";
	else if (ready === total) state = "healthy";
	else if (ready > 0) state = "degraded";
	else state = "down";

	const nodes = new Set(carrying.map((c) => c.node));
	const sharedNode = ready > 1 && nodes.size === 1 ? carrying[0].node : undefined;

	return { state, ready, total, connections, unmeasured, ...(sharedNode ? { sharedNode } : {}) };
}

/**
 * A connector's edge connections grouped by data centre, most used first:
 * ["sjc01", "sjc11", "sjc01", "sjc08"] reads as sjc01 ×2, sjc08, sjc11.
 */
export function edgeLocations(connector: TunnelConnector): EdgeLocation[] {
	const counts = new Map<string, number>();
	for (const code of connector.locations) counts.set(code, (counts.get(code) ?? 0) + 1);
	return [...counts.entries()]
		.map(([code, count]) => ({ code, count }))
		.sort((a, b) => b.count - a.count || a.code.localeCompare(b.code));
}

/** The locations as one line: "sjc01 ×2, sjc08, sjc11". */
export function formatLocations(locations: EdgeLocation[]): string {
	return locations.map((l) => (l.count > 1 ? `${l.code} ×${l.count}` : l.code)).join(", ");
}
