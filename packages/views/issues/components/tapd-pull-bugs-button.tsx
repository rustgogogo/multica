"use client";

import { usePullTapdStoryBugs } from "@multica/core/tapd";
import { useWorkspaceId } from "@multica/core/hooks";
import { Button } from "@multica/ui/components/ui/button";
import { Beetle, Loader2 } from "@multica/ui/icons";
import { toast } from "sonner";
import { useT } from "../../i18n";

/**
 * Button rendered next to the title of a TAPD-imported story issue. Clicking
 * re-fetches unresolved TAPD bugs owned by the current TAPD token user under
 * that story and creates unassigned Multica sub-issues (deduplicated).
 */
export function TapdPullBugsButton({
  issueId,
  externalSource,
}: {
  issueId: string;
  externalSource: string | null | undefined;
}) {
  const { t } = useT("issues");
  const wsId = useWorkspaceId();
  const pullMutation = usePullTapdStoryBugs(wsId, issueId);

  if (externalSource !== "tapd_story") return null;

  const handleClick = () => {
    if (pullMutation.isPending) return;
    pullMutation.mutateAsync().then(
      (res) => {
        if (res.created > 0) {
          toast.success(
            t(($) => $.tapd_pull_bugs.toast_created, {
              created: res.created,
              skipped: res.skipped,
            }),
          );
        } else if (res.skipped > 0) {
          toast.info(
            t(($) => $.tapd_pull_bugs.toast_all_existing, {
              skipped: res.skipped,
            }),
          );
        } else {
          toast.info(
            t(($) => $.tapd_pull_bugs.toast_empty, {
              owner: res.owner || "—",
            }),
          );
        }
      },
      (err: unknown) => {
        const message =
          err instanceof Error && err.message
            ? err.message
            : t(($) => $.tapd_pull_bugs.toast_error);
        toast.error(message);
      },
    );
  };

  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      disabled={pullMutation.isPending}
      onClick={handleClick}
      className="shrink-0"
      data-testid="tapd-pull-bugs-button"
    >
      {pullMutation.isPending ? (
        <Loader2 className="animate-spin" aria-hidden="true" />
      ) : (
        <Beetle aria-hidden="true" />
      )}
      {pullMutation.isPending
        ? t(($) => $.tapd_pull_bugs.loading)
        : t(($) => $.tapd_pull_bugs.button)}
    </Button>
  );
}
