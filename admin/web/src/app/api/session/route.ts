import { auth } from "@/auth";
import { renewInSeconds } from "@/lib/auth/keepalive";

/**
 * The session keepalive's check-in. See src/lib/auth/keepalive.ts for why it
 * exists.
 *
 * The renewal itself is not done here: the request passes through `proxy.ts`,
 * whose `auth()` runs the `jwt` callback and writes the renewed cookie onto this
 * response. A route handler is where that lands because it is the cheapest
 * request that still goes through the proxy. All it answers is when to come back,
 * and the expiry it reports says nothing a token would.
 */

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const NO_STORE = { "Cache-Control": "no-store" };

export async function GET(): Promise<Response> {
	const session = await auth();
	if (!session?.user || session.error !== undefined) {
		return Response.json({ error: "not signed in" }, { status: 401, headers: NO_STORE });
	}
	const renewIn = renewInSeconds(session.expiresAt, Math.floor(Date.now() / 1000));
	return Response.json({ renewIn }, { headers: NO_STORE });
}
