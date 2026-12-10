import { call } from "./http";
import type { ActionResult } from "./result";
import type { TunnelStatus } from "./types";

export function readTunnel(): Promise<ActionResult<TunnelStatus>> {
	return call<TunnelStatus>("GET", "/api/tunnel");
}
