"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import { ExternalLink, Link2, RefreshCw, Square, Unplug } from "@multica/ui/icons";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { Label } from "@multica/ui/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@multica/ui/components/ui/select";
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
import { ApiError } from "@multica/core/api";
import { useWorkspaceId } from "@multica/core/hooks";
import { useCurrentMember } from "@multica/core/permissions";
import { useWorkspacePaths } from "@multica/core/paths";
import { projectListOptions } from "@multica/core/projects/queries";
import {
  parseTapdSyncResult,
  tapdIntegrationOptions,
  tapdWorkspaceOptionsQuery,
  tapdWorkspacesOptions,
  useBindTapdWorkspace,
  useDeleteTapdIntegration,
  useRunTapdSync,
  useSaveTapdIntegration,
  useStopTapdSync,
  useUnlinkTapdWorkspace,
  useVerifyTapdIntegration,
  type TapdIntegration,
} from "@multica/core/tapd";
import { AppLink } from "../../navigation";
import { useT } from "../../i18n";
import {
  SettingsCard,
  SettingsReadOnlyNotice,
  SettingsRow,
  SettingsSection,
  SettingsTab,
} from "./settings-layout";
import { HostMark, HostStatus } from "./code-host";

function errorMessage(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * TAPD integration: store an access token, bind TAPD workspaces to projects,
 * and import their stories and bugs as issues through a system autopilot.
 */
export function TapdTab() {
  const { t } = useT("settings");
  const wsId = useWorkspaceId();
  const { role, member } = useCurrentMember(wsId);
  const isManager = role === "owner" || role === "admin";

  const integrationQuery = useQuery({
    ...tapdIntegrationOptions(wsId),
    enabled: !!wsId && isManager,
  });
  const serverDisabled =
    integrationQuery.error instanceof ApiError && integrationQuery.error.status === 503;
  const integration = integrationQuery.data;

  return (
    <SettingsTab
      title={t(($) => $.page.tabs.tapd)}
      description={t(($) => $.tapd.description)}
      scope="workspace"
    >
      {member && !isManager ? <SettingsReadOnlyNotice wsId={wsId} /> : null}
      {!isManager ? null : serverDisabled ? (
        <SettingsSection>
          <SettingsCard>
            <SettingsRow
              label={t(($) => $.tapd.not_enabled_title)}
              description={
                <>
                  {t(($) => $.tapd.not_enabled_description)}{" "}
                  <code className="rounded-xs bg-muted px-1 py-0.5 text-micro">
                    MULTICA_TAPD_SECRET_KEY
                  </code>
                </>
              }
            >
              {null}
            </SettingsRow>
          </SettingsCard>
        </SettingsSection>
      ) : integrationQuery.isError ? (
        <p className="text-caption text-destructive">
          {errorMessage(integrationQuery.error, t(($) => $.tapd.load_failed))}
        </p>
      ) : integration ? (
        <>
          <CredentialsSection wsId={wsId} integration={integration} />
          {integration.configured ? (
            <WorkspacesSection wsId={wsId} integration={integration} />
          ) : null}
        </>
      ) : null}
    </SettingsTab>
  );
}

function CredentialsSection({
  wsId,
  integration,
}: {
  wsId: string;
  integration: TapdIntegration;
}) {
  const { t } = useT("settings");
  const save = useSaveTapdIntegration(wsId);
  const verify = useVerifyTapdIntegration(wsId);
  const disconnect = useDeleteTapdIntegration(wsId);
  const [accessToken, setAccessToken] = useState("");
  const [editing, setEditing] = useState(!integration.configured);
  const [disconnectOpen, setDisconnectOpen] = useState(false);

  const busy = save.isPending || verify.isPending;
  const canSave = accessToken.trim() !== "" && !busy;

  const status =
    integration.status === "connected"
      ? { tone: "success" as const, label: t(($) => $.tapd.status_connected) }
      : integration.status === "error"
        ? { tone: "muted" as const, label: t(($) => $.tapd.status_error) }
        : integration.status === "unverified"
          ? { tone: "muted" as const, label: t(($) => $.tapd.status_unverified) }
          : { tone: "muted" as const, label: t(($) => $.tapd.status_not_configured) };

  const runVerify = () =>
    verify.mutateAsync().then(
      (result) => {
        if (result.status === "connected") toast.success(t(($) => $.tapd.toast_verified));
        else toast.error(result.lastError ?? t(($) => $.tapd.toast_verify_failed));
      },
      (err: unknown) => toast.error(errorMessage(err, t(($) => $.tapd.toast_verify_failed))),
    );

  const handleSave = () => {
    if (!canSave) return;
    void save.mutateAsync({ accessToken: accessToken.trim() }).then(
      () => {
        setAccessToken("");
        setEditing(false);
        toast.success(t(($) => $.tapd.toast_saved));
        // Saving resets the status to unverified; check the new token
        // right away so admins see the outcome without another click.
        void runVerify();
      },
      (err: unknown) => toast.error(errorMessage(err, t(($) => $.tapd.toast_save_failed))),
    );
  };

  const handleDisconnect = () => {
    void disconnect.mutateAsync().then(
      () => {
        setDisconnectOpen(false);
        setEditing(true);
        toast.success(t(($) => $.tapd.toast_disconnected));
      },
      (err: unknown) => toast.error(errorMessage(err, t(($) => $.tapd.toast_disconnect_failed))),
    );
  };

  const statusDetail =
    integration.status === "error" && integration.lastError
      ? integration.lastError
      : integration.configured
        ? t(($) => $.tapd.configured_hint)
        : t(($) => $.tapd.token_hint);

  return (
    <SettingsSection title={t(($) => $.tapd.token_title)} anchor="tapd-access-token">
      <SettingsCard>
        <SettingsRow
          size="none"
          label={
            <span className="flex min-w-0 items-center gap-3">
              <HostMark>
                <span className="text-caption font-semibold">T</span>
              </HostMark>
              <span className="flex min-w-0 flex-wrap items-center gap-x-2">
                TAPD
                <HostStatus tone={status.tone} label={status.label} />
              </span>
            </span>
          }
          description={<span className="block break-words pl-12">{statusDetail}</span>}
        >
          {integration.configured ? (
            <span className="flex items-center gap-1">
              <Button variant="outline" size="sm" disabled={busy} onClick={() => void runVerify()}>
                {verify.isPending ? t(($) => $.tapd.verifying) : t(($) => $.tapd.verify)}
              </Button>
              {!editing ? (
                <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
                  {t(($) => $.tapd.update_token)}
                </Button>
              ) : null}
              <Button variant="ghost" size="sm" onClick={() => setDisconnectOpen(true)}>
                <Unplug />
                {t(($) => $.tapd.disconnect)}
              </Button>
            </span>
          ) : null}
        </SettingsRow>
        {editing ? (
          <form
            className="space-y-3 px-4 py-3.5"
            onSubmit={(event) => {
              event.preventDefault();
              handleSave();
            }}
          >
            <div className="space-y-1.5">
              <Label htmlFor="tapd-access-token">{t(($) => $.tapd.access_token_label)}</Label>
              <Input
                id="tapd-access-token"
                type="password"
                autoComplete="new-password"
                value={accessToken}
                onChange={(e) => setAccessToken(e.target.value)}
                disabled={busy}
              />
            </div>
            <div className="flex justify-end gap-2">
              {integration.configured ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={busy}
                  onClick={() => {
                    setEditing(false);
                    setAccessToken("");
                  }}
                >
                  {t(($) => $.tapd.cancel)}
                </Button>
              ) : null}
              <Button type="submit" size="sm" disabled={!canSave}>
                {save.isPending ? t(($) => $.tapd.saving) : t(($) => $.tapd.save)}
              </Button>
            </div>
          </form>
        ) : null}
      </SettingsCard>

      <AlertDialog open={disconnectOpen} onOpenChange={setDisconnectOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t(($) => $.tapd.disconnect_title)}</AlertDialogTitle>
            <AlertDialogDescription>{t(($) => $.tapd.disconnect_description)}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={disconnect.isPending}>
              {t(($) => $.tapd.cancel)}
            </AlertDialogCancel>
            <AlertDialogAction
              disabled={disconnect.isPending}
              onClick={(event) => {
                event.preventDefault();
                handleDisconnect();
              }}
            >
              {t(($) => $.tapd.disconnect)}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </SettingsSection>
  );
}

function WorkspacesSection({
  wsId,
  integration,
}: {
  wsId: string;
  integration: TapdIntegration;
}) {
  const { t } = useT("settings");
  const wsPaths = useWorkspacePaths();
  const { data: workspaces } = useQuery(tapdWorkspacesOptions(wsId));
  const { data: projects = [] } = useQuery(projectListOptions(wsId));
  const optionsQuery = useQuery({
    ...tapdWorkspaceOptionsQuery(wsId),
    enabled: !!wsId && integration.configured,
  });
  const bind = useBindTapdWorkspace(wsId);
  const unlink = useUnlinkTapdWorkspace(wsId);
  const sync = useRunTapdSync(wsId);
  const stop = useStopTapdSync(wsId);
  const [tapdWorkspaceId, setTapdWorkspaceId] = useState<string | null>(null);
  // Bumped after each bind to remount the picker: the bound workspace drops
  // out of its items while it is the selected value, which can leave the
  // Base UI select unable to reopen.
  const [pickerKey, setPickerKey] = useState(0);

  const projectTitle = (id: string) =>
    projects.find((p) => p.id === id)?.title ?? t(($) => $.tapd.unknown_project);
  const links = workspaces?.links ?? [];
  // Already-bound TAPD workspaces are left out; unbind one to bind it again.
  const boundIds = new Set(links.map((l) => l.tapdWorkspaceId));
  const workspaceItems = (optionsQuery.data ?? [])
    .filter((o) => !boundIds.has(o.id))
    .map((o) => ({ value: o.id, label: o.name ? `${o.name} (${o.id})` : o.id }));
  const workspacePlaceholder = optionsQuery.isPending
    ? t(($) => $.tapd.workspace_loading)
    : workspaceItems.length === 0
      ? t(($) => $.tapd.workspace_none)
      : t(($) => $.tapd.workspace_placeholder);
  const canBind = !!tapdWorkspaceId && !bind.isPending;

  const handleBind = () => {
    if (!canBind || !tapdWorkspaceId) return;
    void bind.mutateAsync({ tapdWorkspaceId }).then(
      (link) => {
        setTapdWorkspaceId(null);
        setPickerKey((k) => k + 1);
        toast.success(
          t(($) => $.tapd.toast_bound, {
            name: link?.tapdWorkspaceName || link?.tapdWorkspaceId || tapdWorkspaceId,
          }),
        );
      },
      (err: unknown) => toast.error(errorMessage(err, t(($) => $.tapd.toast_bind_failed))),
    );
  };

  const handleSync = () => {
    void sync.mutateAsync().then(
      (run) => {
        const summary = parseTapdSyncResult(run.result);
        if (run.status === "failed") {
          toast.error(run.failure_reason ?? t(($) => $.tapd.toast_sync_failed));
          return;
        }
        const failed = summary?.workspaces.filter((w) => w.error).length ?? 0;
        const message = t(($) => $.tapd.toast_synced, {
          owner: summary?.owner || "-",
          created: summary?.created ?? 0,
          updated: summary?.updated ?? 0,
          skipped: summary?.skipped ?? 0,
        });
        if (failed > 0) {
          toast.warning(`${message} ${t(($) => $.tapd.toast_sync_partial, { failed })}`);
        } else {
          toast.success(message);
        }
      },
      (err: unknown) => toast.error(errorMessage(err, t(($) => $.tapd.toast_sync_failed))),
    );
  };

  const handleStop = () => {
    if (!integration.autopilotId) return;
    void stop.mutateAsync(integration.autopilotId).then(
      () => toast.success(t(($) => $.tapd.toast_stopping)),
      (err: unknown) => toast.error(errorMessage(err, t(($) => $.tapd.toast_stop_failed))),
    );
  };

  return (
    <SettingsSection
      title={t(($) => $.tapd.workspaces_title)}
      description={t(($) => $.tapd.workspaces_description)}
      anchor="tapd-workspaces"
      action={
        <span className="flex items-center gap-1">
          {integration.autopilotId ? (
            <Button
              variant="ghost"
              size="sm"
              render={<AppLink href={wsPaths.autopilotDetail(integration.autopilotId)} />}
              nativeButton={false}
            >
              <ExternalLink />
              {t(($) => $.tapd.schedule_and_logs)}
            </Button>
          ) : null}
          <Button
            variant="outline"
            size="sm"
            disabled={sync.isPending || links.length === 0}
            onClick={handleSync}
          >
            <RefreshCw className={sync.isPending ? "animate-spin motion-reduce:animate-none" : undefined} />
            {sync.isPending ? t(($) => $.tapd.syncing) : t(($) => $.tapd.sync_now)}
          </Button>
          {sync.isPending && integration.autopilotId ? (
            <Button variant="ghost" size="sm" disabled={stop.isPending} onClick={handleStop}>
              <Square className="size-3 fill-current" />
              {t(($) => $.tapd.stop_sync)}
            </Button>
          ) : null}
        </span>
      }
    >
      <SettingsCard>
        {links.length === 0 ? (
          <div className="px-4 py-3.5 text-caption text-muted-foreground">
            {t(($) => $.tapd.no_links)}
          </div>
        ) : (
          links.map((link) => (
            <SettingsRow
              key={link.tapdWorkspaceId}
              label={
                <span className="break-words">
                  {link.tapdWorkspaceName || link.tapdWorkspaceId}
                  <span className="text-muted-foreground">
                    {" → "}
                    {projectTitle(link.projectId)}
                  </span>
                </span>
              }
              description={
                link.lastSyncedAt
                  ? t(($) => $.tapd.last_synced, {
                      time: new Date(link.lastSyncedAt).toLocaleString(),
                    })
                  : t(($) => $.tapd.never_synced)
              }
            >
              <Button
                variant="ghost"
                size="sm"
                disabled={unlink.isPending}
                aria-label={t(($) => $.tapd.unlink_aria, {
                  name: link.tapdWorkspaceName || link.tapdWorkspaceId,
                })}
                onClick={() =>
                  void unlink.mutateAsync(link.tapdWorkspaceId).then(
                    () => toast.success(t(($) => $.tapd.toast_unlinked)),
                    (err: unknown) =>
                      toast.error(errorMessage(err, t(($) => $.tapd.toast_unlink_failed))),
                  )
                }
              >
                <Unplug />
                {t(($) => $.tapd.unlink)}
              </Button>
            </SettingsRow>
          ))
        )}
        <form
          className="flex flex-col gap-3 px-4 py-3.5 sm:flex-row sm:items-end"
          onSubmit={(event) => {
            event.preventDefault();
            handleBind();
          }}
        >
          <div className="min-w-0 flex-1 space-y-1.5">
            <Label htmlFor="tapd-workspace-id">{t(($) => $.tapd.workspace_id_label)}</Label>
            <Select
              key={pickerKey}
              items={workspaceItems}
              value={tapdWorkspaceId}
              onValueChange={(v) => setTapdWorkspaceId(v as string | null)}
            >
              <SelectTrigger
                id="tapd-workspace-id"
                className="w-full"
                disabled={bind.isPending || workspaceItems.length === 0}
              >
                <SelectValue placeholder={workspacePlaceholder} />
              </SelectTrigger>
              <SelectContent>
                {workspaceItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {optionsQuery.isError ? (
              <p className="flex flex-wrap items-center gap-x-2 text-caption text-destructive">
                {errorMessage(optionsQuery.error, t(($) => $.tapd.workspace_load_failed))}
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => void optionsQuery.refetch()}
                >
                  {t(($) => $.tapd.retry)}
                </Button>
              </p>
            ) : null}
          </div>
          <Button type="submit" size="sm" disabled={!canBind}>
            <Link2 />
            {bind.isPending ? t(($) => $.tapd.binding) : t(($) => $.tapd.bind)}
          </Button>
        </form>
      </SettingsCard>
    </SettingsSection>
  );
}
