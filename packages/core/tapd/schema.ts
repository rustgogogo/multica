import { z } from "zod";
import { parseWithFallback } from "../api/schema";

// Mirrors handler/tapd_integration.go and handler/tapd_sync.go. Every field
// degrades to a safe default so an older or newer server never breaks the
// settings page.

export type TapdIntegrationStatus =
  | "not_configured"
  | "unverified"
  | "connected"
  | "error";

const KNOWN_STATUSES: readonly TapdIntegrationStatus[] = [
  "not_configured",
  "unverified",
  "connected",
  "error",
];

const integrationSchema = z
  .object({
    configured: z.boolean().catch(false),
    status: z.string().catch("not_configured"),
    last_verified_at: z.string().nullable().optional().catch(null),
    last_error: z.string().nullable().optional().catch(null),
    autopilot_id: z.string().nullable().optional().catch(null),
  })
  .transform((v) => ({
    configured: v.configured,
    // Unknown future statuses render as "unverified" rather than crashing an
    // exhaustive switch.
    status: (KNOWN_STATUSES as readonly string[]).includes(v.status)
      ? (v.status as TapdIntegrationStatus)
      : ("unverified" as TapdIntegrationStatus),
    lastVerifiedAt: v.last_verified_at ?? null,
    lastError: v.last_error ?? null,
    autopilotId: v.autopilot_id ?? null,
  }));

export type TapdIntegration = z.output<typeof integrationSchema>;

export const EMPTY_TAPD_INTEGRATION: TapdIntegration = {
  configured: false,
  status: "not_configured",
  lastVerifiedAt: null,
  lastError: null,
  autopilotId: null,
};

export function parseTapdIntegration(data: unknown): TapdIntegration {
  return parseWithFallback(data, integrationSchema, EMPTY_TAPD_INTEGRATION, {
    endpoint: "tapd-integration",
  });
}

const linkSchema = z
  .object({
    tapd_workspace_id: z.string(),
    tapd_workspace_name: z.string().catch(""),
    project_id: z.string(),
    last_synced_at: z.string().nullable().optional().catch(null),
  })
  .transform((v) => ({
    tapdWorkspaceId: v.tapd_workspace_id,
    tapdWorkspaceName: v.tapd_workspace_name,
    projectId: v.project_id,
    lastSyncedAt: v.last_synced_at ?? null,
  }));

export type TapdWorkspaceLink = z.output<typeof linkSchema>;

const optionSchema = z.object({ id: z.string(), name: z.string().catch("") });

export type TapdWorkspaceOption = z.output<typeof optionSchema>;

// Drop individual malformed rows instead of discarding the whole list.
function lenientRows<T extends z.ZodType>(row: T) {
  return z
    .array(z.unknown())
    .catch([])
    .transform((rows) =>
      rows.flatMap((item) => {
        const parsed = row.safeParse(item);
        return parsed.success ? [parsed.data as z.output<T>] : [];
      }),
    );
}

const workspacesSchema = z.object({ links: lenientRows(linkSchema) });

export type TapdWorkspaces = z.output<typeof workspacesSchema>;

export function parseTapdWorkspaces(data: unknown): TapdWorkspaces {
  return parseWithFallback(data, workspacesSchema, { links: [] }, { endpoint: "tapd-workspaces" });
}

const optionsSchema = z.object({ workspaces: lenientRows(optionSchema) });

export function parseTapdWorkspaceOptions(data: unknown): TapdWorkspaceOption[] {
  return parseWithFallback(
    data,
    optionsSchema,
    { workspaces: [] },
    { endpoint: "tapd-workspaces/options" },
  ).workspaces;
}

export function parseTapdWorkspaceLink(data: unknown): TapdWorkspaceLink | null {
  const parsed = linkSchema.safeParse(data);
  return parsed.success ? parsed.data : null;
}

const syncWorkspaceResultSchema = z.object({
  tapd_workspace_id: z.string().catch(""),
  tapd_workspace_name: z.string().catch(""),
  project_id: z.string().catch(""),
  created: z.number().int().nonnegative().catch(0),
  skipped: z.number().int().nonnegative().catch(0),
  error: z.string().optional().catch(undefined),
});

const syncResultSchema = z.object({
  // TAPD nick whose stories and bugs were synced.
  owner: z.string().catch(""),
  created: z.number().int().nonnegative().catch(0),
  // Imported issues moved to their TAPD item's new status.
  updated: z.number().int().nonnegative().catch(0),
  skipped: z.number().int().nonnegative().catch(0),
  workspaces: z.array(syncWorkspaceResultSchema).catch([]),
});

export type TapdSyncResult = z.output<typeof syncResultSchema>;

/**
 * Reads the summary a TAPD sync run stores in `autopilot_run.result`. Returns
 * null when the run carries no recognizable summary (failed runs, older
 * servers).
 */
export function parseTapdSyncResult(data: unknown): TapdSyncResult | null {
  if (!data || typeof data !== "object") return null;
  const parsed = syncResultSchema.safeParse(data);
  return parsed.success ? parsed.data : null;
}

const pullStoryBugsResultSchema = z.object({
  owner: z.string().catch(""),
  total_related: z.number().int().nonnegative().catch(0),
  matched: z.number().int().nonnegative().catch(0),
  created: z.number().int().nonnegative().catch(0),
  skipped: z.number().int().nonnegative().catch(0),
});

export type TapdPullStoryBugsResult = z.output<typeof pullStoryBugsResultSchema>;

export const EMPTY_TAPD_PULL_STORY_BUGS_RESULT: TapdPullStoryBugsResult = {
  owner: "",
  total_related: 0,
  matched: 0,
  created: 0,
  skipped: 0,
};

export function parseTapdPullStoryBugsResult(data: unknown): TapdPullStoryBugsResult {
  return parseWithFallback(data, pullStoryBugsResultSchema, EMPTY_TAPD_PULL_STORY_BUGS_RESULT, {
    endpoint: "POST /api/issues/:id/tapd-bugs/pull",
  });
}
