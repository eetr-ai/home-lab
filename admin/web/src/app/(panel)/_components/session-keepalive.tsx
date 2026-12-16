"use client";

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { Banner } from "@/components/ui/banner";
import { KEEPALIVE_PATH, RETRY_DELAY_SECONDS, nextCheckDelaySeconds } from "@/lib/auth/keepalive";

/** Checks closer together than this are dropped: focus and online often fire together. */
const DEBOUNCE_MS = 10_000;

/**
 * Keeps the operator's session renewed while the panel is open, even on a page
 * that sends no requests of its own, which is the console. See
 * src/lib/auth/keepalive.ts.
 *
 * It checks in when the token is about to need renewing, and again whenever the
 * tab comes back into view or the network returns, since a background tab's
 * timers are throttled and may have fallen behind. When the session is gone it
 * says so, rather than letting the next click find out: an open console keeps
 * its shell either way, but a reconnect would be refused.
 */
export function SessionKeepAlive() {
	const [expired, setExpired] = useState(false);
	const pathname = usePathname();

	useEffect(() => {
		let timer: ReturnType<typeof setTimeout> | undefined;
		let lastCheck = 0;
		let stopped = false;

		const schedule = (seconds: number) => {
			clearTimeout(timer);
			timer = setTimeout(() => void check(), seconds * 1000);
		};

		const check = async () => {
			if (stopped) return;
			lastCheck = Date.now();
			try {
				const res = await fetch(KEEPALIVE_PATH, { cache: "no-store" });
				if (res.status === 401) {
					stopped = true;
					setExpired(true);
					return;
				}
				if (!res.ok) return schedule(RETRY_DELAY_SECONDS);
				const { renewIn } = (await res.json()) as { renewIn: number };
				schedule(nextCheckDelaySeconds(renewIn));
			} catch {
				// The network, not the session: try again rather than report it.
				schedule(RETRY_DELAY_SECONDS);
			}
		};

		const nudge = () => {
			if (document.visibilityState !== "visible") return;
			if (Date.now() - lastCheck < DEBOUNCE_MS) return;
			void check();
		};

		void check();
		document.addEventListener("visibilitychange", nudge);
		window.addEventListener("online", nudge);
		return () => {
			stopped = true;
			clearTimeout(timer);
			document.removeEventListener("visibilitychange", nudge);
			window.removeEventListener("online", nudge);
		};
	}, []);

	if (!expired) return null;
	const signIn = `/?callbackUrl=${encodeURIComponent(pathname)}`;
	return (
		<Banner
			variant="warning"
			className="sticky top-0 z-50 mb-0 rounded-none"
			message={
				<>
					Your session ended and could not be renewed. Open shells keep running.{" "}
					<a href={signIn} className="font-medium underline">
						Sign in again
					</a>
				</>
			}
		/>
	);
}
