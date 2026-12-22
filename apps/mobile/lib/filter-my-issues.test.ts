// @vitest-environment node
import { describe, expect, it } from "vitest";
import { NO_PROJECT_FILTER } from "@/data/stores/my-issues-view-store";
import { filterMyIssues } from "./filter-my-issues";

const issues = [
  { id: "1", status: "todo", project_id: "p1" },
  { id: "2", status: "in_progress", project_id: null },
  { id: "3", status: "done", project_id: "p1" },
  { id: "4", status: "cancelled", project_id: "p2" },
];
const isDoneStatus = (s: string) => s === "done";

describe("filterMyIssues", () => {
  it("hides done issues by default but keeps every other status", () => {
    const ids = filterMyIssues(issues, { statusFilters: [], projectFilters: [], isDoneStatus }).map((i) => i.id);
    expect(ids).toEqual(["1", "2", "4"]);
  });

  it("shows exactly the selected statuses, including done", () => {
    const ids = filterMyIssues(issues, { statusFilters: ["done"], projectFilters: [], isDoneStatus }).map((i) => i.id);
    expect(ids).toEqual(["3"]);
  });

  it("filters by project and no-project", () => {
    const ids = filterMyIssues(issues, {
      statusFilters: [],
      projectFilters: ["p1", NO_PROJECT_FILTER],
      isDoneStatus,
    }).map((i) => i.id);
    expect(ids).toEqual(["1", "2"]);
  });
});
