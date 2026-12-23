// @vitest-environment node
import { describe, expect, it } from "vitest";
import {
  EMPTY_TAPD_INTEGRATION,
  EMPTY_TAPD_PULL_STORY_BUGS_RESULT,
  parseTapdIntegration,
  parseTapdPullStoryBugsResult,
  parseTapdSyncResult,
  parseTapdWorkspaceLink,
  parseTapdWorkspaceOptions,
  parseTapdWorkspaces,
} from "./schema";

describe("parseTapdIntegration", () => {
  it("maps a configured integration", () => {
    expect(
      parseTapdIntegration({
        configured: true,
        status: "connected",
        last_verified_at: "2026-01-01T00:00:00Z",
        last_error: null,
        autopilot_id: "ap-1",
      }),
    ).toEqual({
      configured: true,
      status: "connected",
      lastVerifiedAt: "2026-01-01T00:00:00Z",
      lastError: null,
      autopilotId: "ap-1",
    });
  });

  it("degrades unknown statuses and malformed fields", () => {
    const parsed = parseTapdIntegration({
      configured: true,
      status: "rate_limited",
      autopilot_id: { bad: true },
    });
    expect(parsed.status).toBe("unverified");
    expect(parsed.autopilotId).toBeNull();
  });

  it("falls back to the empty integration for non-objects", () => {
    expect(parseTapdIntegration("nope")).toEqual(EMPTY_TAPD_INTEGRATION);
  });
});

describe("parseTapdWorkspaces", () => {
  it("keeps valid links and drops malformed rows", () => {
    const parsed = parseTapdWorkspaces({
      links: [
        { tapd_workspace_id: "1001", tapd_workspace_name: "Alpha", project_id: "p1", last_synced_at: null },
        { tapd_workspace_id: 5 },
      ],
    });
    expect(parsed.links).toEqual([
      { tapdWorkspaceId: "1001", tapdWorkspaceName: "Alpha", projectId: "p1", lastSyncedAt: null },
    ]);
  });


  it("returns empty lists for garbage", () => {
    expect(parseTapdWorkspaces(null)).toEqual({ links: [] });
  });
});

describe("parseTapdWorkspaceLink", () => {
  it("returns null for an invalid link", () => {
    expect(parseTapdWorkspaceLink({})).toBeNull();
  });
});

describe("parseTapdSyncResult", () => {
  it("reads the run summary", () => {
    expect(
      parseTapdSyncResult({
        owner: "alice",
        created: 3,
        updated: 2,
        skipped: 1,
        workspaces: [{ tapd_workspace_id: "1", project_id: "p", created: 3, skipped: 1, error: "boom" }],
      }),
    ).toEqual({
      owner: "alice",
      created: 3,
      updated: 2,
      skipped: 1,
      workspaces: [
        {
          tapd_workspace_id: "1",
          tapd_workspace_name: "",
          project_id: "p",
          created: 3,
          skipped: 1,
          error: "boom",
        },
      ],
    });
  });

  it("returns null without a summary", () => {
    expect(parseTapdSyncResult(null)).toBeNull();
    expect(parseTapdSyncResult("x")).toBeNull();
  });
});

describe("parseTapdWorkspaceOptions", () => {
  it("keeps valid options and drops malformed rows", () => {
    expect(
      parseTapdWorkspaceOptions({ workspaces: [{ id: "1", name: "One" }, null, { name: "no id" }] }),
    ).toEqual([{ id: "1", name: "One" }]);
  });

  it("returns an empty list for garbage", () => {
    expect(parseTapdWorkspaceOptions("x")).toEqual([]);
  });
});

describe("parseTapdPullStoryBugsResult", () => {
  it("parses a valid pull summary", () => {
    expect(
      parseTapdPullStoryBugsResult({
        owner: "alice",
        total_related: 5,
        matched: 3,
        created: 2,
        skipped: 1,
      }),
    ).toEqual({
      owner: "alice",
      total_related: 5,
      matched: 3,
      created: 2,
      skipped: 1,
    });
  });

  it("falls back safely for malformed responses", () => {
    expect(parseTapdPullStoryBugsResult("bad")).toEqual(EMPTY_TAPD_PULL_STORY_BUGS_RESULT);
  });
});
