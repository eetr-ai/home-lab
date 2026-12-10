import { describe, expect, it } from "vitest";
import type { TunnelConnector, TunnelStatus } from "@/lib/api/types";
import { summarizeTunnel, tunnelVersion } from "./summary";

function connector(pod: string, overrides: Partial<TunnelConnector> = {}): TunnelConnector {
	return {
		pod,
		node: `node-${pod}`,
		ready: true,
		connections: 4,
		locations: ["sjc01", "sjc11", "sjc01", "sjc08"],
		requests: 10,
		errors: 0,
		version: "2026.11.0",
		metricsAvailable: true,
		...overrides,
	};
}

function status(...connectors: TunnelConnector[]): TunnelStatus {
	return { namespace: "platform-system", selector: "app=cloudflared", connectors };
}

describe("summarizeTunnel", () => {
	it("is healthy when every connector is ready and connected, on separate nodes", () => {
		expect(summarizeTunnel(status(connector("a"), connector("b")))).toEqual({
			state: "healthy",
			ready: 2,
			total: 2,
			connections: 8,
			unmeasured: 0,
		});
	});

	it("is degraded when only some connectors are ready, and counts only theirs", () => {
		const summary = summarizeTunnel(status(connector("a"), connector("b", { ready: false, connections: 0 })));
		expect(summary).toMatchObject({ state: "degraded", ready: 1, total: 2, connections: 4 });
	});

	it("does not count a connector that is ready but holds no connection", () => {
		const summary = summarizeTunnel(status(connector("a"), connector("b", { connections: 0 })));
		expect(summary.state).toBe("degraded");
	});

	it("counts a ready connector whose metrics did not answer as up, not as an outage", () => {
		const summary = summarizeTunnel(
			status(connector("a", { metricsAvailable: false, connections: 0, problem: "metrics did not answer" })),
		);
		expect(summary).toMatchObject({ state: "healthy", ready: 1, connections: 0, unmeasured: 1 });
	});

	it("still treats measured zero connections as not carrying traffic", () => {
		const summary = summarizeTunnel(status(connector("a", { connections: 0 })));
		expect(summary).toMatchObject({ state: "down", ready: 0, unmeasured: 0 });
	});

	it("is down when no connector is ready", () => {
		const summary = summarizeTunnel(
			status(connector("a", { ready: false, connections: 0, problem: "pod is Pending" })),
		);
		expect(summary).toMatchObject({ state: "down", ready: 0, total: 1, connections: 0 });
	});

	it("is absent when there are no connectors at all", () => {
		expect(summarizeTunnel(status()).state).toBe("absent");
	});

	it("names the node when every ready connector shares it", () => {
		const summary = summarizeTunnel(
			status(connector("a", { node: "worker-1" }), connector("b", { node: "worker-1" })),
		);
		expect(summary.sharedNode).toBe("worker-1");
		expect(summary.state).toBe("healthy");
	});

	it("does not call a single connector shared", () => {
		expect(summarizeTunnel(status(connector("a"))).sharedNode).toBeUndefined();
	});

	it("ignores a connector that is not ready when looking for a shared node", () => {
		const summary = summarizeTunnel(
			status(
				connector("a", { node: "worker-1" }),
				connector("b", { node: "worker-1" }),
				connector("c", { node: "worker-2", ready: false, connections: 0 }),
			),
		);
		expect(summary.sharedNode).toBe("worker-1");
	});
});

describe("tunnelVersion", () => {
	it("is the version every connector runs", () => {
		expect(tunnelVersion(status(connector("a"), connector("b")))).toEqual({ version: "2026.11.0" });
	});

	it("takes the most common version and names the connectors on any other", () => {
		expect(
			tunnelVersion(
				status(connector("a"), connector("b", { version: "2026.10.0" }), connector("c")),
			),
		).toEqual({ version: "2026.11.0", note: "2026.10.0 on b" });
	});

	it("leaves out connectors that reported no version", () => {
		expect(tunnelVersion(status(connector("a", { version: "" }), connector("b")))).toEqual({
			version: "2026.11.0",
		});
	});

	it("is null when no connector reported one, or there are none", () => {
		expect(tunnelVersion(status(connector("a", { version: "" })))).toBeNull();
		expect(tunnelVersion(status())).toBeNull();
	});
});
