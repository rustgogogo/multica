import type { Issue, IssueStatusCategory, UpdateIssueRequest } from "@multica/core/types";
import { issueStatusCategory } from "@multica/core/issues";
import { normalizeIssueStatusCategory, type IssueStatusCatalog } from "@multica/core/issue-statuses";

/** The issue fields the gate reads. */
export type GateIssue = Pick<
  Issue,
  "id" | "status" | "status_category" | "assignee_type" | "assignee_id"
>;

/** Payload for the `issue-run-confirm` modal, or null when nothing to confirm. */
export type RunConfirmIntent = {
  issueIds: [string];
  mode: "promote";
  status: string;
  assigneeType: "agent" | "squad";
  assigneeId: string;
};

/**
 * The category a status KEY belongs to — or `null` when nothing can answer.
 *
 * Three states, not two. `catalog.categoryOf` collapses "unknown custom key"
 * into `unstarted`, which is indistinguishable from a real lifecycle category and is exactly
 * the guess this gate must not make: it decides whether a write may start an
 * agent, so an unresolvable key has to stay unresolved and let the caller fail
 * safe. (MUL-6463)
 *
 * Resolves lifecycle classification, not special built-in behavior: a category the
 * payload already carries wins, a BUILT-IN key maps to its lifecycle category, and only a
 * custom key needs the workspace catalog.
 */
export function resolveStatusCategory(
  statusKey: string,
  carriedCategory: IssueStatusCategory | undefined,
  catalog: Pick<IssueStatusCatalog, "entryOf">,
): IssueStatusCategory | null {
  const carried = issueStatusCategory({ status: statusKey, status_category: carriedCategory });
  if (carried) return carried;
  const category = catalog.entryOf(statusKey)?.category;
  return category ? normalizeIssueStatusCategory(category) : null;
}

/** Categories a promotion can land in without starting a run. */
const NEVER_STARTS: IssueStatusCategory[] = ["done", "closed"];

/**
 * Which confirmation, if any, an issue write needs before it is applied.
 *
 * Assigning an agent or squad applies directly; the assignee change itself
 * tells the user who now owns the work. Only promotion confirms. Pure so
 * every entry point — issue detail, context menu, table row — routes on one
 * answer instead of re-deriving it (MUL-6463).
 *
 * - **promote**: moving an already-owned issue out of the fixed backlog status.
 *   That status change alone starts the run (`RunSourceStatus`), so it earns
 *   the same dialog when the target is not terminal, including custom statuses.
 *
 * Unresolvable categories fail toward confirming: a dialog the user dismisses
 * costs a click, a silent start costs an unwanted agent run.
 */
export function runConfirmIntent(
  issue: GateIssue,
  updates: Partial<UpdateIssueRequest>,
  catalog: Pick<IssueStatusCatalog, "entryOf">,
): RunConfirmIntent | null {
  const issueCategory = resolveStatusCategory(issue.status, issue.status_category, catalog);
  const parked = issue.status === "backlog";

  const owner = issue.assignee_type;
  if (
    updates.status &&
    updates.status !== issue.status &&
    // Unknown counts as possibly-parked: the write may promote, so confirm.
    (parked || issueCategory === null) &&
    (owner === "agent" || owner === "squad") &&
    issue.assignee_id
  ) {
    const target = resolveStatusCategory(updates.status, undefined, catalog);
    // An unresolvable TARGET is possibly-active for the same reason.
    if (updates.status !== "backlog" && (target === null || !NEVER_STARTS.includes(target))) {
      return {
        issueIds: [issue.id],
        mode: "promote",
        status: updates.status,
        assigneeType: owner,
        assigneeId: issue.assignee_id,
      };
    }
  }

  return null;
}
