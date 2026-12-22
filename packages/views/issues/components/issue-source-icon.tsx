"use client";

import { Beetle, Clipboard } from "@multica/ui/icons";
import { cn } from "@multica/ui/lib/utils";
import { useT } from "../../i18n";

export type IssueSourceKind = "story" | "bug";

/** Maps an issue's external_source to the work-item kind it was imported as. */
export function issueSourceKind(source: string | null | undefined): IssueSourceKind | null {
  switch (source) {
    case "tapd_story":
      return "story";
    case "tapd_bug":
      return "bug";
    default:
      return null;
  }
}

function SourceGlyph({ kind, className }: { kind: IssueSourceKind; className?: string }) {
  return kind === "bug" ? (
    <Beetle className={cn("size-3.5 shrink-0 text-destructive", className)} aria-hidden="true" />
  ) : (
    <Clipboard className={cn("size-3.5 shrink-0 text-success", className)} aria-hidden="true" />
  );
}

/** Compact story/bug marker for dense rows; renders nothing for native issues. */
export function IssueSourceIcon({ source, className }: { source: string | null | undefined; className?: string }) {
  const { t } = useT("issues");
  const kind = issueSourceKind(source);
  if (!kind) return null;
  const label = t(($) => $.source[kind]);
  return (
    <span role="img" aria-label={label} title={label} data-issue-source={kind} className="inline-flex shrink-0">
      <SourceGlyph kind={kind} className={className} />
    </span>
  );
}

/** Icon plus label, for the issue detail header. */
export function IssueSourceBadge({ source }: { source: string | null | undefined }) {
  const { t } = useT("issues");
  const kind = issueSourceKind(source);
  if (!kind) return null;
  return (
    <div
      data-issue-source={kind}
      className={cn(
        "mb-2 inline-flex items-center gap-1 rounded-full border border-border bg-muted/40 px-2 py-0.5 text-caption font-medium",
        kind === "bug" ? "text-destructive" : "text-success",
      )}
    >
      <SourceGlyph kind={kind} />
      {t(($) => $.source[kind])}
    </div>
  );
}
