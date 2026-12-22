"use client";

import { useCallback } from "react";
import { useQuery } from "@tanstack/react-query";
import { Check } from "@multica/ui/icons";
import { Button } from "@multica/ui/components/ui/button";
import { cn } from "@multica/ui/lib/utils";
import { useWorkspaceId } from "@multica/core/hooks";
import { agentTaskSnapshotOptions } from "@multica/core/agents";
import { awaitingReplyIssueIdsOptions } from "@multica/core/issues/awaiting-reply";
import { issueBehavesAsAny } from "@multica/core/issues";
import type { AgentTask, Issue } from "@multica/core/types";
import { useT } from "../../i18n";
import { selectIssueTasks } from "../surface/activity";

export type IssueSubStatus = "unassigned" | "processing" | "awaiting_reply" | "awaiting_review";

type SubStatusIssue = Pick<Issue, "id" | "status" | "status_category" | "assignee_type">;

/**
 * Where an open issue stands with its agent, derived on the client:
 *
 *   - no agent or squad assignee       → unassigned
 *   - a run is going or queued         → processing
 *   - the status is In Review          → awaiting_review (the agent finished)
 *   - the agent wrote the last comment → awaiting_reply
 *   - otherwise                        → processing (assigned, not picked up yet)
 *
 * Done and cancelled issues have none: their status already says it all.
 */
export function deriveIssueSubStatus(
  issue: SubStatusIssue,
  { hasActiveTask, agentSpokeLast }: { hasActiveTask: boolean; agentSpokeLast: boolean },
): IssueSubStatus | null {
  if (issueBehavesAsAny(issue, ["done", "closed"])) return null;
  if (issue.assignee_type !== "agent" && issue.assignee_type !== "squad") return "unassigned";
  if (hasActiveTask) return "processing";
  if (issue.status === "in_review") return "awaiting_review";
  if (agentSpokeLast) return "awaiting_reply";
  return "processing";
}

export function useIssueSubStatus(issue: SubStatusIssue): IssueSubStatus | null {
  const wsId = useWorkspaceId();
  const selectActive = useCallback(
    (snapshot: AgentTask[]) => {
      const groups = selectIssueTasks(snapshot, issue.id);
      return groups.running.length + groups.queued.length > 0;
    },
    [issue.id],
  );
  const { data: hasActiveTask = false } = useQuery({
    ...agentTaskSnapshotOptions(wsId),
    select: selectActive,
  });
  const selectAwaiting = useCallback((ids: string[]) => ids.includes(issue.id), [issue.id]);
  const { data: agentSpokeLast = false } = useQuery({
    ...awaitingReplyIssueIdsOptions(wsId),
    select: selectAwaiting,
  });
  return deriveIssueSubStatus(issue, { hasActiveTask, agentSpokeLast });
}

const TONE: Record<IssueSubStatus, string> = {
  unassigned: "bg-muted text-muted-foreground",
  processing: "bg-warning/15 text-warning",
  awaiting_reply: "bg-destructive/10 text-destructive",
  awaiting_review: "bg-success/15 text-success",
};

export function IssueSubStatusBadge({
  issue,
  className,
}: {
  issue: SubStatusIssue;
  className?: string;
}) {
  const { t } = useT("issues");
  const subStatus = useIssueSubStatus(issue);
  if (!subStatus) return null;
  return (
    <span
      data-sub-status={subStatus}
      className={cn(
        "inline-flex shrink-0 items-center rounded-full px-1.5 py-px text-caption font-medium whitespace-nowrap",
        TONE[subStatus],
        className,
      )}
    >
      {t(($) => $.sub_status[subStatus])}
    </span>
  );
}

/** Detail header: the sub-status plus a one-click way to close the issue. */
export function IssueSubStatusBar({
  issue,
  onMarkDone,
  disabled = false,
}: {
  issue: SubStatusIssue;
  onMarkDone: () => void;
  disabled?: boolean;
}) {
  const { t } = useT("issues");
  const subStatus = useIssueSubStatus(issue);
  if (!subStatus) return null;
  return (
    <div className="mb-2 flex items-center gap-2">
      <IssueSubStatusBadge issue={issue} />
      {!disabled && (
        <Button type="button" variant="outline" size="xs" onClick={onMarkDone}>
          <Check className="size-3.5" aria-hidden="true" />
          {t(($) => $.sub_status.mark_done)}
        </Button>
      )}
    </div>
  );
}
