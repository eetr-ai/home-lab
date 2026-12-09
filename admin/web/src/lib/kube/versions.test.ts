import { describe, expect, it } from "vitest";
import type { ComponentVersion, NodeVersions } from "@/lib/api/types";
import { formatRuntime, groupByNamespace, kubeletsBehind, spreadAcross } from "./versions";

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

function component(namespace: string, workload: string): ComponentVersion {
	return { namespace, kind: "Deployment", workload, name: workload, version: "1.0", image: `${workload}:1.0` };
}

describe("spreadAcross", () => {
	it("reports a uniform cluster as one value carrying every node", () => {
		const nodes = [node("cp-1"), node("worker-1"), node("worker-2")];
		expect(spreadAcross(nodes, (n) => n.kernel)).toEqual([
			{ value: "7.0.0-48-generic", nodes: ["cp-1", "worker-1", "worker-2"] },
		]);
	});

	it("puts the most common value first and names the odd one out", () => {
		const nodes = [
			node("cp-1", { kernel: "7.0.0-44-generic" }),
			node("worker-1"),
			node("worker-2"),
		];
		expect(spreadAcross(nodes, (n) => n.kernel)).toEqual([
			{ value: "7.0.0-48-generic", nodes: ["worker-1", "worker-2"] },
			{ value: "7.0.0-44-generic", nodes: ["cp-1"] },
		]);
	});

	it("breaks a tie by value so the order does not depend on node order", () => {
		const nodes = [node("a", { os: "Zeta" }), node("b", { os: "Alpha" })];
		expect(spreadAcross(nodes, (n) => n.os).map((s) => s.value)).toEqual(["Alpha", "Zeta"]);
	});

	it("reports a node that left the field empty as unknown rather than as a blank", () => {
		expect(spreadAcross([node("cp-1", { kernel: "" })], (n) => n.kernel)).toEqual([
			{ value: "unknown", nodes: ["cp-1"] },
		]);
	});
});

describe("kubeletsBehind", () => {
	it("is empty when every kubelet matches the API server", () => {
		expect(kubeletsBehind("v1.37.4", [node("cp-1"), node("worker-1")])).toEqual([]);
	});

	it("names a kubelet left on the previous version mid-upgrade", () => {
		const behind = kubeletsBehind("v1.37.4", [node("cp-1"), node("worker-1", { kubelet: "v1.36.6" })]);
		expect(behind.map((n) => n.name)).toEqual(["worker-1"]);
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

describe("groupByNamespace", () => {
	it("groups consecutive components and keeps their order", () => {
		const groups = groupByNamespace([
			component("apps", "api"),
			component("apps", "web"),
			component("kube-system", "coredns"),
		]);
		expect(groups.map((g) => [g.namespace, g.components.map((c) => c.workload)])).toEqual([
			["apps", ["api", "web"]],
			["kube-system", ["coredns"]],
		]);
	});

	it("returns no groups for no components", () => {
		expect(groupByNamespace([])).toEqual([]);
	});
});
