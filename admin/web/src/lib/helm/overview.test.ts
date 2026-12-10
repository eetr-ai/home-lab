import { describe, expect, it } from "vitest";
import type { HelmDeploymentState, HelmDeploymentSummary, HelmRelease } from "@/lib/api/types";
import { notInstalledCount, releaseRows, summarizeReleases } from "./overview";

function release(namespace: string, name: string, status = "deployed"): HelmRelease {
	return {
		name,
		namespace,
		revision: 1,
		status,
		chart: name,
		chartVersion: "1.0.0",
		appVersion: "1.0.0",
		updatedAt: "2026-12-10T00:00:00Z",
	};
}

function declared(namespace: string, releaseName: string, state: HelmDeploymentState): HelmDeploymentSummary {
	return {
		id: `${namespace}/${releaseName}`,
		namespace,
		releaseName,
		chartRef: "oci://example/chart",
		createdBy: "someone",
		createdAt: "2026-12-10T00:00:00Z",
		current: {
			version: 1,
			chartVersion: "1.0.0",
			valuesYaml: "",
			source: "panel",
			createdBy: "someone",
			createdAt: "2026-12-10T00:00:00Z",
		},
		state,
	};
}

const names = (rows: ReturnType<typeof releaseRows>) => rows.map((r) => `${r.release.namespace}/${r.release.name}`);

describe("releaseRows", () => {
	it("puts failed first, then in progress, then drifted, then by namespace and name", () => {
		const rows = releaseRows(
			[
				release("b", "ok"),
				release("a", "ok"),
				release("z", "drifts"),
				release("y", "upgrading", "pending-upgrade"),
				release("x", "broken", "failed"),
			],
			[declared("z", "drifts", "drifted")],
		);
		expect(names(rows)).toEqual(["x/broken", "y/upgrading", "z/drifts", "a/ok", "b/ok"]);
	});

	it("marks only declarations that are not in sync, matched on namespace and name", () => {
		const rows = releaseRows(
			[release("a", "web"), release("b", "web"), release("c", "api")],
			[declared("a", "web", "in-sync"), declared("b", "web", "pending"), declared("c", "other", "drifted")],
		);
		expect(rows.map((r) => [`${r.release.namespace}/${r.release.name}`, r.drift])).toEqual([
			["b/web", "pending"],
			["a/web", undefined],
			["c/api", undefined],
		]);
	});

	it("keeps every release when the declarations could not be read", () => {
		const rows = releaseRows([release("a", "web", "failed"), release("b", "api")], null);
		expect(names(rows)).toEqual(["a/web", "b/api"]);
		expect(rows.every((r) => r.drift === undefined)).toBe(true);
	});
});

describe("notInstalledCount", () => {
	it("counts only declarations the API confirmed are not installed", () => {
		expect(
			notInstalledCount([
				declared("a", "web", "in-sync"),
				declared("b", "web", "not-installed"),
				declared("a", "api", "unknown"),
				declared("c", "db", "not-installed"),
			]),
		).toBe(2);
	});

	it("does not infer absence from a release list that left a namespace out", () => {
		// The declaration is in sync, so it is installed, whatever the list says.
		expect(notInstalledCount([declared("unreadable", "web", "in-sync")])).toBe(0);
	});

	it("is zero when the declarations could not be read", () => {
		expect(notInstalledCount(null)).toBe(0);
	});
});

describe("summarizeReleases", () => {
	it("says all deployed when nothing is wrong", () => {
		const rows = releaseRows([release("a", "x"), release("b", "y")], []);
		expect(summarizeReleases(rows, 0)).toEqual({ text: "2 releases, all deployed", tone: "normal" });
	});

	it("does not claim all deployed when a release is in some other state", () => {
		const rows = releaseRows([release("a", "x", "uninstalled")], []);
		expect(summarizeReleases(rows, 0)).toEqual({ text: "1 release", tone: "normal" });
	});

	it("lists each problem, and a failure makes it danger", () => {
		const rows = releaseRows(
			[release("a", "x", "failed"), release("b", "y", "pending-install"), release("c", "z")],
			[declared("c", "z", "drifted")],
		);
		expect(summarizeReleases(rows, 1)).toEqual({
			text: "3 releases: 1 failed, 1 in progress, 1 out of step with its declaration, 1 declaration not installed",
			tone: "danger",
		});
	});

	it("is a warning for drift without failure", () => {
		const rows = releaseRows([release("a", "x"), release("b", "y")], [declared("a", "x", "pending"), declared("b", "y", "drifted")]);
		expect(summarizeReleases(rows, 0)).toEqual({
			text: "2 releases: 2 out of step with their declaration",
			tone: "warning",
		});
	});

	it("reports an empty cluster, and declarations waiting on one", () => {
		expect(summarizeReleases([], 0)).toEqual({ text: "No releases on the cluster", tone: "normal" });
		expect(summarizeReleases([], 2)).toEqual({ text: "No releases; 2 declarations not installed", tone: "warning" });
	});
});
