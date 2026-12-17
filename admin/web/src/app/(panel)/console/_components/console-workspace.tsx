"use client";

import { useEffect, useReducer, useRef } from "react";
import { Plus, SquareTerminal } from "lucide-react";
import { Button, EmptyState } from "@/components/ui";
import { restoreSessions, sessionsReducer, STORAGE_KEY } from "@/lib/console/sessions";
import { endSession } from "@/lib/console/ttyd";
import { SessionTabs } from "./session-tabs";
import { TerminalPane } from "./terminal-pane";

/** Remembered tabs, or none when storage is unavailable (private mode). */
function readStored(): string | null {
	try {
		return localStorage.getItem(STORAGE_KEY);
	} catch {
		return null;
	}
}

/**
 * The tab strip and the terminals under it.
 *
 * Every open tab keeps its terminal mounted, hidden when it is not the active one,
 * so switching tabs is instant and does not reconnect. Closing a tab ends its
 * tmux session; leaving the page does not, and the tabs reattach on return.
 */
export function ConsoleWorkspace({ socketBase }: { socketBase: string }) {
	const [state, dispatch] = useReducer(sessionsReducer, null, () => restoreSessions(readStored()));

	useEffect(() => {
		try {
			localStorage.setItem(STORAGE_KEY, JSON.stringify(state.sessions));
		} catch {
			/* the tabs just will not be remembered */
		}
	}, [state.sessions]);

	// Names whose sessions are being ended, so a new tab does not take one of them.
	// A ref is enough: it is read when a tab is opened, and nothing renders from it.
	const ending = useRef(new Set<string>());

	const open = () => dispatch({ type: "open", avoid: [...ending.current] });

	// The × and the Delete key. A shell that exited on its own (onEnded) is gone
	// already and only needs its tab removed.
	const close = (name: string) => {
		dispatch({ type: "close", name });
		ending.current.add(name);
		void endSession(socketBase, name, window.location).finally(() => {
			ending.current.delete(name);
		});
	};

	return (
		<div className="flex min-h-0 flex-1 flex-col">
			<SessionTabs
				sessions={state.sessions}
				active={state.active}
				onSelect={(name) => dispatch({ type: "select", name })}
				onClose={close}
				onOpen={open}
			/>

			{state.sessions.length > 0 ? (
				<div className="relative min-h-0 flex-1 overflow-hidden rounded-card border border-border bg-terminal-background">
					{state.sessions.map((name) => (
						<TerminalPane
							key={name}
							name={name}
							socketBase={socketBase}
							visible={name === state.active}
							onEnded={() => dispatch({ type: "close", name })}
						/>
					))}
				</div>
			) : (
				<EmptyState
					icon={SquareTerminal}
					title="No sessions open"
					description="Closing a tab ends its shell. Open a new session to start another."
					action={<Button type="button" icon={Plus} onClick={open}>New session</Button>}
				/>
			)}
		</div>
	);
}
