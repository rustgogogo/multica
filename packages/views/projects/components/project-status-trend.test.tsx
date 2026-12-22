import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { setApiInstance } from "@multica/core/api";
import type { ApiClient } from "@multica/core/api/client";
import { renderWithI18n } from "../../test/i18n";
import { ProjectStatusTrend } from "./project-status-trend";

vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "workspace-1" }));

const getProjectStatusTrend = vi.fn();
const listIssueStatuses = vi.fn().mockResolvedValue({ statuses: [] });

function renderTrend() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderWithI18n(
    <QueryClientProvider client={queryClient}>
      <ProjectStatusTrend projectId="project-1" />
    </QueryClientProvider>,
  );
}

describe("ProjectStatusTrend", () => {
  beforeEach(() => {
    getProjectStatusTrend.mockReset();
    setApiInstance({ getProjectStatusTrend, listIssueStatuses } as unknown as ApiClient);
  });

  it("asks for the last 7 days in the viewer's time zone", async () => {
    getProjectStatusTrend.mockResolvedValue({ days: [] });
    renderTrend();
    await waitFor(() => expect(getProjectStatusTrend).toHaveBeenCalled());
    expect(getProjectStatusTrend).toHaveBeenCalledWith("project-1", {
      days: 7,
      tz: Intl.DateTimeFormat().resolvedOptions().timeZone,
    });
  });

  it("shows the empty state when no day has an issue", async () => {
    getProjectStatusTrend.mockResolvedValue({
      days: [
        { date: "2026-12-13", counts: {} },
        { date: "2026-12-14", counts: { todo: 0 } },
      ],
    });
    renderTrend();
    expect(await screen.findByText("No issues in this project during these days.")).toBeInTheDocument();
  });

  it("draws the chart once any day has an issue", async () => {
    getProjectStatusTrend.mockResolvedValue({
      days: [{ date: "2026-12-14", counts: { done: 2, in_progress: 1 } }],
    });
    const { container } = renderTrend();
    await waitFor(() => expect(container.querySelector("[data-chart]")).not.toBeNull());
    expect(screen.queryByText("No issues in this project during these days.")).not.toBeInTheDocument();
  });
});
