import { describe, expect, it } from "vitest";
import type { NodeVersions } from "@/lib/api/types";
import { clusterVersions, formatRuntime, nodesBadge, spreadAcross } from "./versions";

function node(name: string, overrides: Partial<NodeVersions> = {}): NodeVersions {
	return {
		name,
		kubelet: "v1.37.4",
		containerRuntime: "containerd://2.2.2",
		kernel: "7.0.0-48-generic",
		os: "Ubuntu 26.04.1 LTS",
		...overrides,
	};
}

describe("spreadAcross", () => {
	it("puts the most common value first and names the odd one out", () => {
		const nodes = [node("cp-1", { kernel: "7.0.0-44-generic" }), node("worker-1"), node("worker-2")];
		expect(spreadAcross(nodes, (n) => n.kernel)).toEqual([
			{ value: "7.0.0-48-generic", nodes: ["worker-1", "worker-2"] },
			{ value: "7.0.0-44-generic", nodes: ["cp-1"] },
		]);
	});

	it("breaks a tie by value so the order does not depend on node order", () => {
		const nodes = [node("a", { os: "Zeta" }), node("b", { os: "Alpha" })];
		expect(spreadAcross(nodes, (n) => n.os).map((s) => s.value)).toEqual(["Alpha", "Zeta"]);
	});

	it("reports a node that left the field empty as unknown", () => {
		expect(spreadAcross([node("cp-1", { kernel: "" })], (n) => n.kernel)).toEqual([
			{ value: "unknown", nodes: ["cp-1"] },
		]);
	});
});

describe("formatRuntime", () => {
	it.each([
		["containerd://2.2.2", "containerd 2.2.2"],
		["cri-o://1.37.0", "cri-o 1.37.0"],
		["something-else", "something-else"],
	])("formats %s as %s", (input, expected) => {
		expect(formatRuntime(input)).toBe(expected);
	});
});

describe("clusterVersions", () => {
	it("reports a uniform cluster with no notes", () => {
		const entries = clusterVersions({ kubernetes: "v1.37.4", nodes: [node("cp-1"), node("worker-1")], components: [] });
		expect(entries).toEqual([
			{ name: "Kubernetes", version: "v1.37.4" },
			{ name: "Container runtime", version: "containerd 2.2.2" },
			{ name: "Kernel", version: "7.0.0-48-generic" },
			{ name: "Operating system", version: "Ubuntu 26.04.1 LTS" },
		]);
	});

	it("notes a node on a different kernel and a kubelet left behind", () => {
		const entries = clusterVersions({
			kubernetes: "v1.37.4",
			nodes: [
				node("cp-1", { kernel: "7.0.0-44-generic" }),
				node("worker-1", { kubelet: "v1.36.6" }),
				node("worker-2"),
			],
			components: [],
		});
		expect(entries[0]).toMatchObject({
			name: "Kubernetes",
			version: "v1.37.4",
			note: "kubelet v1.36.6 on worker-1",
		});
		expect(entries[2]).toMatchObject({
			name: "Kernel",
			version: "7.0.0-48-generic",
			note: "7.0.0-44-generic on cp-1",
		});
	});
});

describe("nodesBadge", () => {
	it("wears the Kubernetes version and lists the rest in the title", () => {
		expect(nodesBadge({ kubernetes: "v1.37.4", nodes: [node("cp-1")], components: [] })).toEqual({
			version: "v1.37.4",
			title:
				"Kubernetes: v1.37.4\nContainer runtime: containerd 2.2.2\nKernel: 7.0.0-48-generic\nOperating system: Ubuntu 26.04.1 LTS",
			skewed: false,
		});
	});

	it("is skewed when any node disagrees, and says which", () => {
		const badge = nodesBadge({
			kubernetes: "v1.37.4",
			nodes: [node("cp-1"), node("worker-1", { kubelet: "v1.36.6", os: "Ubuntu 24.04 LTS" }), node("worker-2")],
			components: [],
		});
		expect(badge.skewed).toBe(true);
		expect(badge.title).toContain("Kubernetes: v1.37.4 (kubelet v1.36.6 on worker-1)");
		expect(badge.title).toContain("Ubuntu 24.04 LTS on worker-1");
	});
});
