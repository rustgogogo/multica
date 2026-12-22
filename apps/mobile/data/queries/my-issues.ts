/**
 * Server-filtered My Issues scopes: direct assignments, creations, or involvement
 * through owned agents and squad membership. The agents scope excludes direct
 * member assignment, which belongs to assigned.
 *
 * Mobile owns these query keys and its QueryClient. useMyIssuesRealtime patches
 * or invalidates local lists; each client receives its own server events.
 */
import { queryOptions } from "@tanstack/react-query";
import type { Issue } from "@multica/core/types";
import { api } from "@/data/api";
import {
  issueKeys,
  type MyIssuesFilter,
  type MyIssuesScope,
} from "./issue-keys";

export function buildMyIssuesFilter(
  scope: MyIssuesScope,
  userId: string,
): MyIssuesFilter {
  switch (scope) {
    case "assigned":
      return { assignee_id: userId };
    case "created":
      return { created_by_user_id: userId };
    case "agents":
      return { involves_user_id: userId };
  }
}

export const myIssueListOptions = (
  wsId: string | null,
  scope: MyIssuesScope,
  filter: MyIssuesFilter,
) =>
  queryOptions({
    queryKey: issueKeys.myList(wsId, scope, filter),
    queryFn: async ({ signal }) => {
      const res = await api.listIssues(filter, { signal });
      return res.issues;
    },
    enabled: !!wsId,
  });

// GET /api/issues caps a page at 100 rows; the My Issues tab must show every
// issue, so it walks the pages until a short one comes back.
const MY_ISSUES_PAGE_SIZE = 100;
const MY_ISSUES_MAX_PAGES = 30;

async function listAllPages(
  filter: MyIssuesFilter,
  signal: AbortSignal | undefined,
): Promise<Issue[]> {
  const all: Issue[] = [];
  for (let page = 0; page < MY_ISSUES_MAX_PAGES; page++) {
    const res = await api.listIssues(
      { ...filter, limit: MY_ISSUES_PAGE_SIZE, offset: page * MY_ISSUES_PAGE_SIZE },
      { signal },
    );
    all.push(...res.issues);
    if (res.issues.length < MY_ISSUES_PAGE_SIZE) break;
  }
  return all;
}

/**
 * Every issue related to the user — assigned to them, created by them, or
 * assigned to their agents / squads — merged and de-duplicated, across all
 * statuses. Stays under `issueKeys.myAll` so realtime patches reach it.
 */
export const myAllIssuesOptions = (wsId: string | null, userId: string | null) =>
  queryOptions({
    queryKey: [...issueKeys.myAll(wsId), "mine", userId] as const,
    queryFn: async ({ signal }) => {
      if (!userId) return [] as Issue[];
      const scopes: MyIssuesScope[] = ["assigned", "created", "agents"];
      const lists = await Promise.all(
        scopes.map((scope) => listAllPages(buildMyIssuesFilter(scope, userId), signal)),
      );
      const byId = new Map<string, Issue>();
      for (const list of lists) {
        for (const issue of list) {
          if (!byId.has(issue.id)) byId.set(issue.id, issue);
        }
      }
      return [...byId.values()];
    },
    enabled: !!wsId && !!userId,
  });
