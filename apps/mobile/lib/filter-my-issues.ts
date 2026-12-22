import type { Issue } from "@multica/core/types";
import { NO_PROJECT_FILTER } from "@/data/stores/my-issues-view-store";

export interface MyIssuesFilterInput {
  statusFilters: string[];
  projectFilters: string[];
  /** True when the status belongs to the "done" lifecycle category. */
  isDoneStatus: (status: string) => boolean;
}

/**
 * My Issues visibility rules:
 * - project: empty = every project; NO_PROJECT_FILTER matches issues without one.
 * - status: explicit selection shows exactly those statuses; with nothing
 *   selected, every status except the done category is shown.
 */
export function filterMyIssues<T extends Pick<Issue, "status" | "project_id">>(
  issues: T[],
  { statusFilters, projectFilters, isDoneStatus }: MyIssuesFilterInput,
): T[] {
  return issues.filter((issue) => {
    if (projectFilters.length > 0) {
      const key = issue.project_id ?? NO_PROJECT_FILTER;
      if (!projectFilters.includes(key)) return false;
    }
    if (statusFilters.length > 0) return statusFilters.includes(issue.status);
    return !isDoneStatus(issue.status);
  });
}
