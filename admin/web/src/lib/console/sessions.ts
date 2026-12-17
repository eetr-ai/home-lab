import { DEFAULT_SESSION, SESSION_NAME } from "./session-name";

/**
 * The console's open tabs.
 *
 * A tab is a view onto a tmux session in the console pod. Closing the tab ends
 * the session, so a name opened again is a fresh shell rather than the one that
 * was closed. Leaving the page, or losing the connection, does not: those
 * sessions keep running and the tabs (kept in localStorage) reattach to them.
 */

export interface SessionsState {
	sessions: string[];
	active: string | null;
}

export type SessionsAction =
	| { type: "open"; avoid?: string[] }
	| { type: "select"; name: string }
	| { type: "close"; name: string };

export const STORAGE_KEY = "console-sessions";

export function sessionsReducer(state: SessionsState, action: SessionsAction): SessionsState {
	switch (action.type) {
		case "open": {
			// `avoid` is the sessions still being ended: reusing one of those names
			// could attach to the old shell just before it is killed.
			const name = nextName([...state.sessions, ...(action.avoid ?? [])]);
			return { sessions: [...state.sessions, name], active: name };
		}
		case "select":
			return state.sessions.includes(action.name) ? { ...state, active: action.name } : state;
		case "close": {
			const index = state.sessions.indexOf(action.name);
			if (index === -1) return state;
			const sessions = state.sessions.filter((name) => name !== action.name);
			// Closing the tab you are on lands on its neighbour, the way browser
			// tabs do; closing another one leaves you where you were.
			const active =
				state.active !== action.name
					? state.active
					: (sessions[Math.min(index, sessions.length - 1)] ?? null);
			return { sessions, active };
		}
	}
}

/** `main` first, then `shell-2`, `shell-3`… — the lowest number not in use. */
export function nextName(taken: string[]): string {
	if (!taken.includes(DEFAULT_SESSION)) return DEFAULT_SESSION;
	for (let n = 2; ; n++) {
		const name = `shell-${n}`;
		if (!taken.includes(name)) return name;
	}
}

/**
 * The state to start from, given what localStorage held. Anything unreadable,
 * and any name the gate would refuse, is dropped; an empty result opens `main`,
 * because a console page with no terminal on it is not what anyone came for.
 */
export function restoreSessions(stored: string | null): SessionsState {
	let parsed: unknown = null;
	try {
		parsed = stored ? JSON.parse(stored) : null;
	} catch {
		parsed = null;
	}
	const names = Array.isArray(parsed)
		? [...new Set(parsed.filter((n): n is string => typeof n === "string" && SESSION_NAME.test(n)))]
		: [];
	const sessions = names.length > 0 ? names : [DEFAULT_SESSION];
	return { sessions, active: sessions[0] };
}

/**
 * Where a key pressed on a focused tab moves focus, the ARIA tablist way: arrows
 * step and wrap, Home and End jump to the ends. Null for any other key, so the
 * caller leaves it alone.
 */
export function tabKeyTarget(sessions: string[], current: string, key: string): string | null {
	const index = sessions.indexOf(current);
	if (index === -1 || sessions.length === 0) return null;
	switch (key) {
		case "ArrowRight":
			return sessions[(index + 1) % sessions.length];
		case "ArrowLeft":
			return sessions[(index - 1 + sessions.length) % sessions.length];
		case "Home":
			return sessions[0];
		case "End":
			return sessions[sessions.length - 1];
		default:
			return null;
	}
}

/** The ids that tie a tab to its panel, for aria-controls and aria-labelledby. */
export function tabIds(name: string): { tab: string; panel: string } {
	return { tab: `console-tab-${name}`, panel: `console-panel-${name}` };
}
