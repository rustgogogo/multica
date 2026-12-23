"use client";

import { useState } from "react";
import { Loader2, Trash2 } from "@multica/ui/icons";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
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
import { toast } from "sonner";
import { useAuthStore } from "@multica/core/auth";
import { api, ApiError } from "@multica/core/api";
import { useT } from "../../i18n";
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
  SettingsTab,
} from "./settings-layout";

export function TailscaleTab() {
  const { t } = useT("settings");
  const user = useAuthStore((s) => s.user);
  const refreshMe = useAuthStore((s) => s.refreshMe);

  const keySet = !!user?.tailscale_key_set;
  const tailscaleIPs = user?.tailscale_ips ?? [];

  const [authKey, setAuthKey] = useState("");
  const [saving, setSaving] = useState(false);
  const [fetching, setFetching] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const dirty = authKey.trim().length > 0;

  const handleSave = async () => {
    setSaving(true);
    try {
      await api.putMyTailscaleKey(authKey.trim());
      setAuthKey("");
      await refreshMe();
      toast.success(t(($) => $.tailscale.saved));
    } catch (err) {
      toast.error(t(($) => $.tailscale.save_error));
    } finally {
      setSaving(false);
    }
  };

  const handleFetch = async () => {
    setFetching(true);
    try {
      const res = await api.getMyTailscaleKey();
      if (res.auth_key) setAuthKey(res.auth_key);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) return;
      if (err instanceof ApiError && err.status === 503) {
        toast.error(t(($) => $.tailscale.disabled));
        return;
      }
      toast.error(t(($) => $.tailscale.fetch_error));
    } finally {
      setFetching(false);
    }
  };

  const handleDelete = async () => {
    setDeleting(true);
    try {
      await api.deleteMyTailscaleKey();
      await refreshMe();
      toast.success(t(($) => $.tailscale.deleted));
    } catch (err) {
      toast.error(t(($) => $.tailscale.delete_error));
    } finally {
      setDeleting(false);
      setDeleteOpen(false);
    }
  };

  return (
    <SettingsTab
      title={t(($) => $.page.tabs.tailscale)}
      description={t(($) => $.tailscale.description)}
      scope="account"
    >
      <SettingsSection>
        <SettingsCard>
          <SettingsRow
            label={t(($) => $.tailscale.status)}
            description={t(($) => $.tailscale.status_description)}
          >
            <span
              className={
                keySet
                  ? "text-caption font-medium text-success"
                  : "text-caption font-medium text-muted-foreground"
              }
            >
              {keySet
                ? t(($) => $.tailscale.configured)
                : t(($) => $.tailscale.not_configured)}
            </span>
          </SettingsRow>
          {keySet ? (
            <SettingsRow
              label={t(($) => $.tailscale.assigned_ip)}
              description={t(($) => $.tailscale.assigned_ip_description)}
            >
              {tailscaleIPs.length > 0 ? (
                <span className="text-caption font-mono font-medium text-success">
                  {tailscaleIPs.join(", ")}
                </span>
              ) : (
                <span className="text-caption font-medium text-muted-foreground">
                  {t(($) => $.tailscale.no_ip)}
                </span>
              )}
            </SettingsRow>
          ) : null}
        </SettingsCard>
      </SettingsSection>

      <SettingsSection title={t(($) => $.tailscale.auth_key_label)}>
        <SettingsCard>
          <SettingsRow
            label={t(($) => $.tailscale.auth_key_label)}
            description={t(($) => $.tailscale.auth_key_description)}
            size="text"
            align="start"
          >
            <Input
              type="password"
              value={authKey}
              onChange={(e) => setAuthKey(e.target.value)}
              // eslint-disable-next-line no-restricted-syntax -- technical token prefix, not user-visible copy
              placeholder="tskey-auth-..."
              disabled={saving || deleting}
            />
          </SettingsRow>
        </SettingsCard>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            onClick={handleSave}
            disabled={!dirty || saving || deleting}
          >
            {saving ? (
              <Loader2 className="size-4 animate-spin" />
            ) : null}
            {t(($) => $.tailscale.save)}
          </Button>

          {keySet ? (
            <Button
              variant="outline"
              onClick={handleFetch}
              disabled={fetching || saving || deleting}
            >
              {fetching ? (
                <Loader2 className="size-4 animate-spin" />
              ) : null}
              {t(($) => $.tailscale.fetch_key)}
            </Button>
          ) : null}

          {keySet ? (
            <Button
              variant="destructive"
              onClick={() => setDeleteOpen(true)}
              disabled={saving || deleting}
            >
              <Trash2 className="size-4" />
              {t(($) => $.tailscale.delete)}
            </Button>
          ) : null}
        </div>
      </SettingsSection>

      <AlertDialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t(($) => $.tailscale.delete_confirm_title)}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t(($) => $.tailscale.delete_confirm_description)}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deleting}>
              {t(($) => $.tailscale.cancel)}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={handleDelete}
              disabled={deleting}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleting ? (
                <Loader2 className="size-4 animate-spin" />
              ) : null}
              {t(($) => $.tailscale.delete)}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </SettingsTab>
  );
}
