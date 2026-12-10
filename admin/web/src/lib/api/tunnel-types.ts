// Wire types for GET /api/tunnel. Their own module, like versions-types.ts;
// re-exported from types.ts.

/** What the Cloudflare tunnel's connectors report about themselves. */
export interface TunnelStatus {
	/** Where the connectors were looked for, so an empty list can say where. */
	namespace: string;
	selector: string;
	connectors: TunnelConnector[];
}

/** One cloudflared replica. */
export interface TunnelConnector {
	pod: string;
	node: string;
	/** cloudflared's own answer: at least one edge connection is registered. */
	ready: boolean;
	/** Edge connections held; cloudflared opens four. */
	connections: number;
	/** The Cloudflare data centre each connection reaches, in connection order. */
	locations: string[];
	/** Proxied requests and errors since the connector started. */
	requests: number;
	errors: number;
	version: string;
	/**
	 * Whether the counts were read at all. False means the metrics endpoint did
	 * not answer: a zero is unknown, not a measurement.
	 */
	metricsAvailable: boolean;
	/** Why the counts are empty, when the connector could not be read. */
	problem?: string;
}
