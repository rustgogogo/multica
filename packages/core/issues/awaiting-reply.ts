import { queryOptions } from "@tanstack/react-query";
import { api } from "../api";

/**
 * Ids of open agent-assigned issues where the agent wrote the latest comment,
 * so the next move is a member's. Kept outside `issueKeys` so the broad issue
 * invalidations don't refetch it; comment events and assignee/status changes
 * refresh it instead (see use-realtime-sync).
 */
export const awaitingReplyIssueKeys = {
  all: (wsId: string) => ["issue-awaiting-reply", wsId] as const,
};

export function awaitingReplyIssueIdsOptions(wsId: string) {
  return queryOptions({
    queryKey: awaitingReplyIssueKeys.all(wsId),
    queryFn: () => api.listIssuesAwaitingReply(),
    staleTime: 30 * 1000,
  });
}
