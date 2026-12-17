/**
 * When the panel should next check in on the operator's session.
 *
 * Tokens are renewed lazily, by whichever request finds them stale: the proxy
 * and the server actions run Auth.js's `jwt` callback, and that is the only place
 * a refresh happens. A page that sends no such request has a session nobody
 * renews. The console is exactly that page: its traffic is a WebSocket through
 * the console gate, which never passes through Next, so an hour of watching a
 * shell leaves an expired token behind, and the first click afterwards sets off
 * a burst of requests that all find it expired at once.
 *
 * The keepalive closes that gap by asking {@link KEEPALIVE_PATH} just after the token
 * enters the refresh window, so the renewal happens in one quiet request and the
 * new cookie is in the browser before the operator needs it. Pure, so the
 * timing is tested without a clock.
 */
import { REFRESH_SKEW_SECONDS } from "./token-set";

/**
 * Answered by proxy.ts itself, never by a route handler: see the comment there
 * for why a second `auth()` on the same request would be unsafe.
 */
export const KEEPALIVE_PATH = "/api/session";

/** Never sooner than this, so a token that is already due cannot set off a loop. */
export const MIN_DELAY_SECONDS = 30;

/**
 * Never later than this. Long enough to cost nothing, short enough that a
 * session revoked elsewhere is noticed while the operator is still here.
 */
export const MAX_DELAY_SECONDS = 15 * 60;

/** How long after a failed check (the network, not the session) to try again. */
export const RETRY_DELAY_SECONDS = 60;

/**
 * Seconds until the access token enters the refresh window: the moment a
 * request would renew it. Unknown expiry is "now", as it is for needsRefresh.
 */
export function renewInSeconds(expiresAt: number | undefined, nowSeconds: number): number {
	if (expiresAt === undefined) return 0;
	return Math.max(0, expiresAt - REFRESH_SKEW_SECONDS - nowSeconds);
}

/**
 * How long the client waits before its next check, given what the server said.
 * A few seconds past the window's start, so the clocks on either side do not
 * have to agree for the next check to find the token due.
 */
export function nextCheckDelaySeconds(renewIn: number): number {
	const delay = Number.isFinite(renewIn) ? renewIn + 5 : MIN_DELAY_SECONDS;
	return Math.min(MAX_DELAY_SECONDS, Math.max(MIN_DELAY_SECONDS, delay));
}
