import { useEffect, useState } from "react";
import { toast } from "sonner";
import { api } from "@multica/core/api";
import { useAuthStore } from "@multica/core/auth";
import { useWorkspaceList } from "@multica/core/workspace";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@multica/ui/components/ui/alert-dialog";
import { useT } from "@multica/views/i18n";
import { parseIssueDeepLink } from "../../../shared/issue-deep-link";
import { routeIssueDeepLinkPath } from "./navigation";
import { useTabStore } from "@/stores/tab-store";

type TapdItemRef = { source: "tapd_story" | "tapd_bug"; externalId: string };

export function IssueDeepLinkBridge() {
  const { t } = useT("issues");
  const authenticated = useAuthStore((s) => s.status === "authenticated");
  const { workspaces, ready } = useWorkspaceList({ enabled: authenticated });
  const config = window.desktopAPI.runtimeConfig;
  // The TAPD item waiting for the user to confirm its import.
  const [pendingImport, setPendingImport] = useState<TapdItemRef | null>(null);
  const [importing, setImporting] = useState(false);

  // Workspaces to try for a TAPD item, the active one first.
  function orderedWorkspaces() {
    const active = useTabStore.getState().activeWorkspaceSlug;
    return [...workspaces].sort(
      (a, b) => Number(b.slug === active) - Number(a.slug === active),
    );
  }

  useEffect(() => {
    // Main keeps the link queued through cold start and sign-in until this
    // listener can resolve the destination against authoritative membership.
    if (!authenticated || !ready || !config.ok) return;
    return window.desktopAPI.onIssueOpen((url) => {
      const target = parseIssueDeepLink(url, config.config.appUrl);
      if (!target) return;
      if (target.kind === "tapd") {
        void openTapdItem({ source: target.source, externalId: target.externalId });
        return;
      }
      if (target.kind === "other-instance") {
        toast.error(t(($) => $.desktop.link_other_instance));
        return;
      }
      if (!workspaces.some((workspace) => workspace.slug === target.workspaceSlug)) {
        toast.error(t(($) => $.desktop.link_workspace_unavailable));
        return;
      }
      routeIssueDeepLinkPath(target.path);
    });

    // Opens the first issue imported from the TAPD item; when none exists,
    // asks whether to import it.
    async function openTapdItem(item: TapdItemRef) {
      let failed = false;
      for (const workspace of orderedWorkspaces()) {
        try {
          const found = await api.findIssueByExternalRef(workspace.id, item.source, item.externalId);
          if (found) {
            routeIssueDeepLinkPath(`/${workspace.slug}/issues/${encodeURIComponent(found.identifier)}`);
            return;
          }
        } catch {
          failed = true;
        }
      }
      if (failed) {
        toast.error(t(($) => $.desktop.tapd_lookup_failed));
        return;
      }
      setPendingImport(item);
    }
    // orderedWorkspaces only reads workspaces, which is already a dependency.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authenticated, ready, workspaces, config, t]);

  // Imports the pending item into the first workspace that links its TAPD
  // workspace, then opens it.
  async function confirmImport() {
    const item = pendingImport;
    if (!item || importing) return;
    setImporting(true);
    let failed = false;
    try {
      for (const workspace of orderedWorkspaces()) {
        try {
          const imported = await api.importTapdItem(workspace.id, item.source, item.externalId);
          if (imported) {
            setPendingImport(null);
            routeIssueDeepLinkPath(`/${workspace.slug}/issues/${encodeURIComponent(imported.identifier)}`);
            return;
          }
        } catch {
          // Not an admin there, or TAPD is not set up there: try the next one.
          failed = true;
        }
      }
      setPendingImport(null);
      toast.error(
        failed
          ? t(($) => $.desktop.tapd_import_failed)
          : t(($) => $.desktop.tapd_import_not_linked),
      );
    } finally {
      setImporting(false);
    }
  }

  return (
    <AlertDialog
      open={pendingImport !== null}
      onOpenChange={(open) => {
        if (!open && !importing) setPendingImport(null);
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t(($) => $.desktop.tapd_import_title)}</AlertDialogTitle>
          <AlertDialogDescription>{t(($) => $.desktop.tapd_import_description)}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={importing}>{t(($) => $.desktop.tapd_import_cancel)}</AlertDialogCancel>
          <AlertDialogAction disabled={importing} onClick={() => void confirmImport()}>
            {importing ? t(($) => $.desktop.tapd_importing) : t(($) => $.desktop.tapd_import_confirm)}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
