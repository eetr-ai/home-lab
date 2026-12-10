"use server";

import * as tunnel from "@/lib/api/tunnel";
import { withRead } from "./_auth";
import type { ActionResult } from "@/lib/api/result";
import type { TunnelStatus } from "@/lib/api/types";

export async function readTunnel(): Promise<ActionResult<TunnelStatus>> {
	return withRead(() => tunnel.readTunnel());
}
