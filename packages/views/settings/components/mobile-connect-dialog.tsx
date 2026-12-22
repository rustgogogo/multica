"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { QRCode } from "react-qr-code";
import { toast } from "sonner";
import { api, type MobileQRSession } from "@multica/core/api";
import { useWorkspaceSlug } from "@multica/core/paths";
import { Button } from "@multica/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@multica/ui/components/ui/dialog";
import { Input } from "@multica/ui/components/ui/input";
import { Label } from "@multica/ui/components/ui/label";
import { AlertTriangle, Check, Copy, Loader2, RefreshCw } from "@multica/ui/icons";
import { copyText } from "@multica/ui/lib/clipboard";
import { cn } from "@multica/ui/lib/utils";
import { useT } from "../../i18n";
import {
  buildMobileConnectDeepLink,
  collectMobileServerUrlCandidates,
  isLoopbackServerUrl,
  normalizeMobileServerUrl,
  resolveDefaultMobileServerUrl,
} from "./mobile-connect-url";

interface MobileConnectDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function formatCountdown(seconds: number): string {
  const clamped = Math.max(0, seconds);
  const mins = Math.floor(clamped / 60);
  const secs = clamped % 60;
  return `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
}

export function MobileConnectDialog({ open, onOpenChange }: MobileConnectDialogProps) {
  const { t } = useT("settings");
  const workspaceSlug = useWorkspaceSlug();
  const [session, setSession] = useState<MobileQRSession | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [serverUrl, setServerUrl] = useState("");
  const [remainingSeconds, setRemainingSeconds] = useState(0);
  const [copied, setCopied] = useState(false);
  const userEditedUrlRef = useRef(false);
  const copiedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const windowOrigin = typeof window !== "undefined" ? window.location.origin : "";
  const apiBaseUrl = api.getBaseUrl?.() ?? "";

  const loadSession = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const next = await api.createMobileQRSession();
      setSession(next);
      const expiresMs = Date.parse(next.expires_at);
      setRemainingSeconds(
        Number.isNaN(expiresMs) ? 120 : Math.max(0, Math.ceil((expiresMs - Date.now()) / 1000)),
      );
      if (!userEditedUrlRef.current) {
        setServerUrl(
          resolveDefaultMobileServerUrl({
            apiBaseUrl,
            windowOrigin,
            session: next,
          }),
        );
      }
    } catch (err) {
      setError(
        err instanceof Error && err.message
          ? err.message
          : t(($) => $.account.mobile_connect.generate_failed),
      );
    } finally {
      setLoading(false);
    }
  }, [apiBaseUrl, t, windowOrigin]);

  const handleOpenChange = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen) {
        userEditedUrlRef.current = false;
        setSession(null);
        setError(null);
        setCopied(false);
      }
      onOpenChange(nextOpen);
    },
    [onOpenChange],
  );

  useEffect(() => {
    if (!open) return;
    void loadSession();
  }, [open, loadSession]);

  useEffect(() => {
    if (!open || !session?.expires_at) return;
    const expiresMs = Date.parse(session.expires_at);
    if (Number.isNaN(expiresMs)) return;

    const tick = () => {
      setRemainingSeconds(Math.max(0, Math.ceil((expiresMs - Date.now()) / 1000)));
    };
    tick();
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [open, session?.expires_at]);

  useEffect(() => {
    return () => {
      if (copiedTimerRef.current) clearTimeout(copiedTimerRef.current);
    };
  }, []);

  const candidates = useMemo(
    () =>
      collectMobileServerUrlCandidates({
        apiBaseUrl,
        windowOrigin,
        session,
      }),
    [apiBaseUrl, session, windowOrigin],
  );

  const normalizedUrl = normalizeMobileServerUrl(serverUrl);
  const urlInvalid = serverUrl.trim().length > 0 && !normalizedUrl;
  const isLoopback = !!normalizedUrl && isLoopbackServerUrl(normalizedUrl);
  const isExpired = !!session && remainingSeconds <= 0;

  const deepLink = useMemo(() => {
    if (!session?.code || !normalizedUrl || isExpired) return "";
    return buildMobileConnectDeepLink({
      serverUrl: normalizedUrl,
      code: session.code,
      workspaceSlug,
    });
  }, [isExpired, normalizedUrl, session?.code, workspaceSlug]);

  const handleCopyLink = async () => {
    if (!deepLink) return;
    const ok = await copyText(deepLink);
    if (!ok) {
      toast.error(t(($) => $.account.mobile_connect.copy_failed));
      return;
    }
    setCopied(true);
    toast.success(t(($) => $.account.mobile_connect.copied));
    if (copiedTimerRef.current) clearTimeout(copiedTimerRef.current);
    copiedTimerRef.current = setTimeout(() => setCopied(false), 2000);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t(($) => $.account.mobile_connect.dialog_title)}</DialogTitle>
          <DialogDescription>
            {t(($) => $.account.mobile_connect.dialog_description)}
          </DialogDescription>
        </DialogHeader>

        <div className="flex flex-col items-center gap-4 py-2">
          <div className="relative flex size-56 items-center justify-center rounded-xl border bg-background p-4">
            {loading && !session ? (
              <Loader2 className="size-6 animate-spin text-muted-foreground" />
            ) : error ? (
              <div className="flex flex-col items-center gap-2 text-center">
                <p className="text-caption text-destructive">{error}</p>
                <Button variant="outline" size="sm" onClick={() => void loadSession()}>
                  <RefreshCw className="size-3.5" />
                  {t(($) => $.account.mobile_connect.retry)}
                </Button>
              </div>
            ) : deepLink ? (
              <div className="rounded-lg bg-white p-3">
                <QRCode value={deepLink} size={176} level="M" />
              </div>
            ) : (
              <div className="flex flex-col items-center gap-2 text-center px-3">
                <p className="text-caption text-muted-foreground">
                  {isExpired
                    ? t(($) => $.account.mobile_connect.expired)
                    : t(($) => $.account.mobile_connect.invalid_url)}
                </p>
                {isExpired ? (
                  <Button variant="outline" size="sm" onClick={() => void loadSession()} disabled={loading}>
                    <RefreshCw className={cn("size-3.5", loading && "animate-spin")} />
                    {t(($) => $.account.mobile_connect.refresh)}
                  </Button>
                ) : null}
              </div>
            )}
          </div>

          <div className="flex w-full items-center justify-between text-caption text-muted-foreground">
            <span>
              {session
                ? isExpired
                  ? t(($) => $.account.mobile_connect.expired)
                  : t(($) => $.account.mobile_connect.expires_in, {
                      time: formatCountdown(remainingSeconds),
                    })
                : ""}
            </span>
            <div className="flex items-center gap-1.5">
              {deepLink ? (
                <Button variant="ghost" size="sm" onClick={() => void handleCopyLink()}>
                  {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
                  {copied
                    ? t(($) => $.account.mobile_connect.copied)
                    : t(($) => $.account.mobile_connect.copy_link)}
                </Button>
              ) : null}
              <Button
                variant="ghost"
                size="sm"
                onClick={() => void loadSession()}
                disabled={loading}
              >
                <RefreshCw className={cn("size-3.5", loading && "animate-spin")} />
                {t(($) => $.account.mobile_connect.refresh)}
              </Button>
            </div>
          </div>

          <div className="w-full space-y-2 border-t pt-3">
            <Label htmlFor="mobile-connect-server-url" className="text-caption text-muted-foreground">
              {t(($) => $.account.mobile_connect.server_url_label)}
            </Label>
            <Input
              id="mobile-connect-server-url"
              type="url"
              value={serverUrl}
              onChange={(event) => {
                userEditedUrlRef.current = true;
                setServerUrl(event.target.value);
              }}
              placeholder="http://192.168.1.10:8080"
              aria-invalid={urlInvalid}
              className="font-mono text-caption"
            />
            {candidates.length > 1 ? (
              <div className="flex flex-wrap gap-1.5">
                {candidates.map((candidate) => {
                  const active = normalizedUrl === candidate;
                  return (
                    <Button
                      key={candidate}
                      type="button"
                      variant={active ? "secondary" : "outline"}
                      size="xs"
                      className="font-mono"
                      onClick={() => {
                        userEditedUrlRef.current = true;
                        setServerUrl(candidate);
                      }}
                    >
                      {candidate.replace(/^https?:\/\//, "")}
                    </Button>
                  );
                })}
              </div>
            ) : null}
            {urlInvalid ? (
              <p className="text-caption text-destructive">
                {t(($) => $.account.mobile_connect.invalid_url)}
              </p>
            ) : isLoopback ? (
              <p className="flex items-start gap-1.5 text-caption text-muted-foreground">
                <AlertTriangle className="mt-0.5 size-3.5 shrink-0" />
                <span>{t(($) => $.account.mobile_connect.localhost_warning)}</span>
              </p>
            ) : null}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
