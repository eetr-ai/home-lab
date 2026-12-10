import type { ReactNode } from "react";
import type { LucideIcon } from "lucide-react";
import Link from "next/link";
import { Card } from "@/components/ui/card";
import { cn } from "@/components/ui/cn";

/**
 * One figure on the dashboard.
 *
 * Deliberately not a Client Component: the overview is a Server Component and
 * passes `icon`, which is a function. See the note in _components/directory.tsx —
 * marking this "use client" fails at render time rather than at build time.
 *
 * With `href` the whole tile is the link, not a word inside it: a tile that leads
 * somewhere should say so across its whole surface (see interactive-row.tsx for
 * the same reasoning applied to table rows). With `badge` the version of what the
 * tile is about sits in its corner, where it belongs to the figure rather than to
 * a separate list of every image on the cluster.
 */
export function Stat({
	icon: Icon,
	label,
	value,
	detail,
	tone = "normal",
	badge,
	badgeTitle,
	badgeTone = "normal",
	href,
}: {
	icon: LucideIcon;
	label: string;
	value: ReactNode;
	/** The second line: a denominator, a breakdown, or why there is no value. */
	detail?: ReactNode;
	/** Colours the value, for a figure that is itself the bad news. */
	tone?: "normal" | "warning" | "danger";
	/** A version, in the top-right corner. */
	badge?: string;
	/** What hovering the badge explains: the rest of the versions, or a disagreement. */
	badgeTitle?: string;
	/** Warning when the thing the badge describes disagrees with itself. */
	badgeTone?: "normal" | "warning";
	/** The section the tile summarizes. */
	href?: string;
}) {
	const card = (
		<Card padding="sm" className={cn("h-full", href && "transition-colors group-hover:bg-surface-hover")}>
			<div className="flex items-center gap-2 text-sm text-muted-foreground">
				<Icon className="h-4 w-4 shrink-0" />
				<span className={cn("truncate", href && "group-hover:underline")}>{label}</span>
				{badge ? (
					<span
						title={badgeTitle}
						className={cn(
							"ml-auto shrink-0 truncate rounded-chip px-1.5 py-0.5 font-mono text-xs",
							BADGE_TONES[badgeTone],
						)}
					>
						{badge}
					</span>
				) : null}
			</div>
			<p className={`mt-2 text-2xl font-semibold ${TONES[tone]}`}>{value}</p>
			{detail ? <p className="mt-1 text-xs text-muted-foreground">{detail}</p> : null}
		</Card>
	);

	if (!href) return card;
	return (
		<Link href={href} className="group block rounded-card outline-none ring-brand focus-visible:ring-2">
			{card}
		</Link>
	);
}

const TONES = {
	normal: "",
	warning: "text-warning-fg",
	danger: "text-danger-fg",
} as const;

const BADGE_TONES = {
	normal: "bg-surface-sunken text-muted-foreground",
	warning: "bg-warning-bg text-warning-fg",
} as const;
