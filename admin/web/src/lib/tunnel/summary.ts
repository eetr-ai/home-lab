import type { TunnelStatus } from "@/lib/api/types";

/** How the tunnel is doing, as one word the card can colour. */
export type TunnelState = "healthy" | "degraded" | "down" | "absent";

/** What the overview's tunnel tile shows. */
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

/** The cloudflared version the connectors run, and any that run another. */
export interface TunnelVersion {
	version: string;
	/** Set mid-rollout: "2026.10.0 on cloudflared-abc". */
	note?: string;
}

/**
 * The version most connectors report, for the card's corner.
 *
 * Connectors that reported none — metrics unreadable — are left out rather than
 * counted as a version called "unknown". Null when none reported one.
 */
export function tunnelVersion(status: TunnelStatus): TunnelVersion | null {
	const byVersion = new Map<string, string[]>();
	for (const connector of status.connectors) {
		if (!connector.version) continue;
		const pods = byVersion.get(connector.version) ?? [];
		pods.push(connector.pod);
		byVersion.set(connector.version, pods);
	}
	const [common, ...others] = [...byVersion.entries()].sort(
		([a, aPods], [b, bPods]) => bPods.length - aPods.length || a.localeCompare(b),
	);
	if (!common) return null;
	const note = others.map(([version, pods]) => `${version} on ${pods.join(", ")}`).join("; ");
	return { version: common[0], ...(note ? { note } : {}) };
}
