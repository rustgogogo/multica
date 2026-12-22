"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import {
  isValidIssueLinkUrl,
  issueLinksOptions,
  useAddIssueLinks,
  useDeleteIssueLink,
  type IssueLink,
} from "@multica/core/issues/links";
import { IconButton } from "@multica/ui/components/common/icon-button";
import { Button } from "@multica/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@multica/ui/components/ui/dialog";
import { Input } from "@multica/ui/components/ui/input";
import { Link2, Loader2, Plus, Trash2, X } from "@multica/ui/icons";
import { useT } from "../../i18n";
import { openExternal } from "../../platform/open-external";

const MAX_ROWS = 20;

interface DraftRow {
  key: number;
  title: string;
  url: string;
}

let nextRowKey = 0;
const emptyRow = (): DraftRow => ({ key: nextRowKey++, title: "", url: "" });

/** Opens the dialog that attaches one or more titled web links to an issue. */
export function IssueAddLinkButton({ wsId, issueId }: { wsId: string; issueId: string }) {
  const { t } = useT("issues");
  const [open, setOpen] = useState(false);
  return (
    <>
      <IconButton
        type="button"
        variant="ghost"
        size="icon-xs"
        label={t(($) => $.links.add)}
        className="text-muted-foreground"
        onClick={() => setOpen(true)}
      >
        <Link2 className="size-3.5" />
      </IconButton>
      {open && <AddLinksDialog wsId={wsId} issueId={issueId} onClose={() => setOpen(false)} />}
    </>
  );
}

function AddLinksDialog({
  wsId,
  issueId,
  onClose,
}: {
  wsId: string;
  issueId: string;
  onClose: () => void;
}) {
  const { t } = useT("issues");
  const [rows, setRows] = useState<DraftRow[]>(() => [emptyRow()]);
  const [submitted, setSubmitted] = useState(false);
  const add = useAddIssueLinks(wsId, issueId);

  const filled = rows.filter((r) => r.url.trim() || r.title.trim());
  const invalid = filled.some((r) => !isValidIssueLinkUrl(r.url));
  const canSave = filled.length > 0 && !invalid && !add.isPending;

  const update = (key: number, patch: Partial<DraftRow>) =>
    setRows((prev) => prev.map((r) => (r.key === key ? { ...r, ...patch } : r)));

  const save = () => {
    setSubmitted(true);
    if (!canSave) return;
    add
      .mutateAsync(filled.map((r) => ({ url: r.url.trim(), title: r.title.trim() })))
      .then(
        () => onClose(),
        () => toast.error(t(($) => $.links.add_failed)),
      );
  };

  return (
    <Dialog open onOpenChange={(next) => !next && !add.isPending && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t(($) => $.links.dialog_title)}</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-2"
          onSubmit={(e) => {
            e.preventDefault();
            save();
          }}
        >
          {rows.map((row, index) => {
            const showError = submitted && (row.url.trim() || row.title.trim()) && !isValidIssueLinkUrl(row.url);
            return (
              <div key={row.key} className="space-y-1">
                <div className="flex items-center gap-2">
                  <Input
                    className="w-2/5"
                    value={row.title}
                    maxLength={200}
                    placeholder={t(($) => $.links.title_placeholder)}
                    aria-label={t(($) => $.links.title_label)}
                    onChange={(e) => update(row.key, { title: e.target.value })}
                  />
                  <Input
                    className="flex-1"
                    value={row.url}
                    maxLength={2048}
                    placeholder="https://"
                    aria-label={t(($) => $.links.url_label)}
                    aria-invalid={showError || undefined}
                    autoFocus={index === rows.length - 1}
                    onChange={(e) => update(row.key, { url: e.target.value })}
                  />
                  <IconButton
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    label={t(($) => $.links.remove_row)}
                    disabled={rows.length === 1}
                    onClick={() => setRows((prev) => prev.filter((r) => r.key !== row.key))}
                  >
                    <X />
                  </IconButton>
                </div>
                {showError && (
                  <p className="text-caption text-destructive">{t(($) => $.links.invalid_url)}</p>
                )}
              </div>
            );
          })}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={rows.length >= MAX_ROWS}
            onClick={() => setRows((prev) => [...prev, emptyRow()])}
          >
            <Plus className="size-3.5" />
            {t(($) => $.links.add_row)}
          </Button>
          <DialogFooter>
            <Button type="button" variant="outline" size="sm" disabled={add.isPending} onClick={onClose}>
              {t(($) => $.links.cancel)}
            </Button>
            <Button type="submit" size="sm" disabled={filled.length === 0 || add.isPending}>
              {add.isPending && <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" />}
              {t(($) => $.links.save)}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** Lists an issue's web links; each opens in the system browser. */
export function IssueLinksList({
  wsId,
  issueId,
  canEdit,
}: {
  wsId: string;
  issueId: string;
  canEdit: boolean;
}) {
  const { t } = useT("issues");
  const { data: links = [] } = useQuery(issueLinksOptions(wsId, issueId));
  const remove = useDeleteIssueLink(wsId, issueId);

  if (links.length === 0) return null;

  const handleDelete = (link: IssueLink) => {
    remove.mutateAsync(link.id).then(undefined, () => toast.error(t(($) => $.links.delete_failed)));
  };

  return (
    <ul className="mt-2 space-y-0.5" aria-label={t(($) => $.links.list_label)}>
      {links.map((link) => (
        <li key={link.id} className="group flex items-center gap-1.5 rounded-md px-1 py-0.5 hover:bg-accent/50">
          <Link2 className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          <a
            href={link.url}
            target="_blank"
            rel="noopener noreferrer"
            title={link.url}
            className="min-w-0 truncate text-body text-foreground hover:underline"
            onClick={(e) => {
              e.preventDefault();
              openExternal(link.url);
            }}
          >
            {link.title || link.url}
          </a>
          {link.title && (
            <span className="min-w-0 flex-1 truncate text-caption text-muted-foreground">{link.url}</span>
          )}
          {canEdit && (
            <IconButton
              type="button"
              variant="ghost"
              size="icon-xs"
              label={t(($) => $.links.delete)}
              className="ml-auto shrink-0 text-muted-foreground opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
              disabled={remove.isPending && remove.variables === link.id}
              onClick={() => handleDelete(link)}
            >
              <Trash2 className="size-3.5" />
            </IconButton>
          )}
        </li>
      ))}
    </ul>
  );
}
