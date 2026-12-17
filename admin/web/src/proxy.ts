import { NextResponse } from "next/server";
import type { ProxyConfig } from "next/server";
import { auth } from "@/auth";
import { KEEPALIVE_PATH, renewInSeconds } from "@/lib/auth/keepalive";

/**
 * Next.js proxy (what earlier versions called middleware): the session gate every
 * navigation passes through.
 *
 * It does two jobs. The obvious one is refusing unauthenticated requests. The
 * quieter one is that running `auth()` here is what lets a refreshed token pair
 * actually be stored: a Server Component cannot write cookies, so a renewal that
 * happened during a page render would be thrown away and recomputed on the next
 * request. The proxy and the server actions can write, and between them they
 * cover every path that reaches the API.
 *
 * A session whose refresh failed counts as no session at all, so a revoked
 * refresh token sends the operator to sign in rather than to a page that can load
 * nothing.
 */

/**
 * Paths this gate does not answer for: the sign-in page, Auth.js, and assets.
 *
 * `/api/v1/` is not public — it is the pipeline endpoint, and it authenticates
 * every request itself with an eetr-auth API key it exchanges for a token. It has
 * to be listed here because this gate refuses anything under `/api/` without a
 * *session*, and a pipeline has none by design. Removing this line does not make
 * that endpoint safer; it makes it unreachable.
 */
function isPublic(pathname: string): boolean {
	return (
		pathname === "/" || pathname.startsWith("/api/auth") || pathname.startsWith("/api/v1/")
	);
}

export default auth((req) => {
	const { pathname, search } = req.nextUrl;
	if (isPublic(pathname)) return NextResponse.next();
	if (req.auth && req.auth.error === undefined) {
		// The session keepalive is answered here rather than by a route handler,
		// and that is what makes it safe. This `auth()` has just renewed the token
		// pair if it was due; a route handler's own `auth()` would read the
		// request's cookie, which still holds the refresh token this call has
		// already spent, and spending it again is what reuse detection revokes the
		// whole family for. Auth.js adds the renewed cookie to this response too.
		if (pathname === KEEPALIVE_PATH) {
			const renewIn = renewInSeconds(req.auth.expiresAt, Math.floor(Date.now() / 1000));
			return NextResponse.json({ renewIn }, { headers: { "Cache-Control": "no-store" } });
		}
		return NextResponse.next();
	}

	// A redirect is the right refusal for a navigation and the wrong one for a
	// fetch: the browser follows it, and the caller gets the sign-in page's HTML
	// as a 200 it will try to parse. The log viewer would render markup as log
	// lines, and `res.ok` would be true the whole time. API routes get a status
	// they can branch on instead.
	if (pathname.startsWith("/api/")) {
		return NextResponse.json({ error: "not signed in" }, { status: 401 });
	}

	// Carry the original path so sign-in returns there rather than to the root.
	const url = new URL("/", req.nextUrl.origin);
	url.searchParams.set("callbackUrl", `${pathname}${search}`);
	return NextResponse.redirect(url);
});

export const config: ProxyConfig = {
	// Everything except Next internals and static files (which have a dot).
	matcher: ["/((?!_next/static|_next/image|.*\\..*).*)"],
};
