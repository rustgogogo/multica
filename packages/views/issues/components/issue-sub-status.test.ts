// @vitest-environment node
import { describe, expect, it } from "vitest";
import { deriveIssueSubStatus } from "./issue-sub-status";

const base = { id: "i1", status: "todo", assignee_type: "agent" } as const;
const idle = { hasActiveTask: false, agentSpokeLast: false };

describe("deriveIssueSubStatus", () => {
  it("is unassigned without an agent or squad", () => {
    expect(deriveIssueSubStatus({ ...base, assignee_type: null }, idle)).toBe("unassigned");
    expect(deriveIssueSubStatus({ ...base, assignee_type: "member" }, idle)).toBe("unassigned");
    expect(deriveIssueSubStatus({ ...base, assignee_type: "squad" }, idle)).toBe("processing");
  });

  it("is processing while a run is going, even in review", () => {
    expect(deriveIssueSubStatus({ ...base, status: "in_review" }, { hasActiveTask: true, agentSpokeLast: true })).toBe("processing");
  });

  it("awaits review once the agent moved the issue to In Review", () => {
    expect(deriveIssueSubStatus({ ...base, status: "in_review" }, { hasActiveTask: false, agentSpokeLast: true })).toBe("awaiting_review");
  });

  it("awaits a reply when the agent spoke last", () => {
    expect(deriveIssueSubStatus(base, { hasActiveTask: false, agentSpokeLast: true })).toBe("awaiting_reply");
  });

  it("has none once done or cancelled", () => {
    expect(deriveIssueSubStatus({ ...base, status: "done" }, idle)).toBeNull();
    expect(deriveIssueSubStatus({ ...base, status: "cancelled" }, idle)).toBeNull();
  });
});
