import { describe, expect, it } from "vitest";
import type { ComponentVersion, NodeVersions } from "@/lib/api/types";
import { clusterGroup, componentGroups, formatRuntime, spreadAcross } from "./versions";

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

function component(
	namespace: string,
	workload: string,
	name = workload,
	version = "1.0",
	image = `${name}:${version}`,
): ComponentVersion {
	return { namespace, kind: "Deployment", workload, name, version, image };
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

describe("clusterGroup", () => {
	it("reports a uniform cluster with no notes", () => {
		const group = clusterGroup({ kubernetes: "v1.37.4", nodes: [node("cp-1"), node("worker-1")], components: [] });
		expect(group.entries).toEqual([
			{ name: "Kubernetes", key: "Kubernetes", version: "v1.37.4" },
			{ name: "Container runtime", key: "Container runtime", version: "containerd 2.2.2" },
			{ name: "Kernel", key: "Kernel", version: "7.0.0-48-generic" },
			{ name: "Operating system", key: "Operating system", version: "Ubuntu 26.04.1 LTS" },
		]);
	});

	it("notes a node on a different kernel and a kubelet left behind", () => {
		const group = clusterGroup({
			kubernetes: "v1.37.4",
			nodes: [
				node("cp-1", { kernel: "7.0.0-44-generic" }),
				node("worker-1", { kubelet: "v1.36.6" }),
				node("worker-2"),
			],
			components: [],
		});
		expect(group.entries[0]).toMatchObject({
			name: "Kubernetes",
			version: "v1.37.4",
			note: "kubelet v1.36.6 on worker-1",
		});
		expect(group.entries[2]).toMatchObject({
			name: "Kernel",
			version: "7.0.0-48-generic",
			note: "7.0.0-44-generic on cp-1",
		});
	});
});

describe("componentGroups", () => {
	it("groups by namespace in the order the API sent", () => {
		const groups = componentGroups([
			component("apps", "api"),
			component("apps", "web"),
			component("kube-system", "coredns"),
		]);
		expect(groups.map((g) => [g.title, g.entries.map((e) => e.name)])).toEqual([
			["apps", ["api", "web"]],
			["kube-system", ["coredns"]],
		]);
	});

	it("lists an image that several workloads run once", () => {
		const groups = componentGroups([
			component("calico-system", "calico-apiserver", "calico/calico", "v3.33.1"),
			component("calico-system", "calico-node", "calico/calico", "v3.33.1"),
			component("calico-system", "calico-node", "calico/node", "v3.33.1"),
		]);
		expect(groups[0].entries.map((e) => [e.name, e.version, e.detail])).toEqual([
			["calico/calico", "v3.33.1", undefined],
			["calico/node", "v3.33.1", undefined],
		]);
	});

	it("keeps two versions of one image apart, since that is a rollout in progress", () => {
		const groups = componentGroups([
			component("apps", "api", "app", "1.0"),
			component("apps", "worker", "app", "1.1"),
		]);
		expect(groups[0].entries.map((e) => e.version)).toEqual(["1.0", "1.1"]);
	});

	it("keeps one tag with two digests apart and shows each reference", () => {
		const a = "quay.io/x/app:1.0@sha256:aaaaaaaaaaaa1111";
		const b = "quay.io/x/app:1.0@sha256:bbbbbbbbbbbb2222";
		const groups = componentGroups([
			component("apps", "api", "x/app", "1.0", a),
			component("apps", "worker", "x/app", "1.0", b),
			component("apps", "web", "x/web", "2.0"),
		]);
		expect(groups[0].entries.map((e) => [e.name, e.detail])).toEqual([
			["x/app", a],
			["x/app", b],
			["x/web", undefined],
		]);
	});

	it("still lists one reference used by several workloads once, with no detail", () => {
		const image = "quay.io/x/app:1.0@sha256:aaaaaaaaaaaa1111";
		const groups = componentGroups([
			component("apps", "api", "x/app", "1.0", image),
			component("apps", "worker", "x/app", "1.0", image),
		]);
		expect(groups[0].entries).toEqual([{ name: "x/app", version: "1.0", key: image }]);
	});

	it("does not merge the same image across namespaces", () => {
		const groups = componentGroups([component("a", "x", "redis", "8"), component("b", "y", "redis", "8")]);
		expect(groups.map((g) => g.entries.length)).toEqual([1, 1]);
	});

	it("returns no groups for no components", () => {
		expect(componentGroups([])).toEqual([]);
	});
});
