import { describe, expect, it } from "vitest";
import {
	MAX_DELAY_SECONDS,
	MIN_DELAY_SECONDS,
	nextCheckDelaySeconds,
	renewInSeconds,
} from "./keepalive";
import { REFRESH_SKEW_SECONDS } from "./token-set";

const NOW = 1_700_000_000;

describe("renewInSeconds", () => {
	it("counts down to the start of the refresh window", () => {
		expect(renewInSeconds(NOW + 3600, NOW)).toBe(3600 - REFRESH_SKEW_SECONDS);
	});
	it("is zero once the token is due", () => {
		expect(renewInSeconds(NOW + REFRESH_SKEW_SECONDS - 1, NOW)).toBe(0);
		expect(renewInSeconds(NOW - 10, NOW)).toBe(0);
	});
	it("treats an unknown expiry as due", () => {
		expect(renewInSeconds(undefined, NOW)).toBe(0);
	});
});

describe("nextCheckDelaySeconds", () => {
	it("lands just inside the refresh window", () => {
		expect(nextCheckDelaySeconds(120)).toBe(125);
	});
	it("never checks sooner than the minimum", () => {
		expect(nextCheckDelaySeconds(0)).toBe(MIN_DELAY_SECONDS);
		expect(nextCheckDelaySeconds(Number.NaN)).toBe(MIN_DELAY_SECONDS);
	});
	it("never waits longer than the maximum", () => {
		expect(nextCheckDelaySeconds(3540)).toBe(MAX_DELAY_SECONDS);
	});
});
