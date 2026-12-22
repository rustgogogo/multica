import type { ReactNode } from "react";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithI18n } from "../../test/i18n";

const roleRef = vi.hoisted(() => ({ current: "admin" }));

const apiMocks = vi.hoisted(() => ({
  getTapdIntegration: vi.fn(),
  saveTapdIntegration: vi.fn(),
  verifyTapdIntegration: vi.fn(),
  deleteTapdIntegration: vi.fn(),
  listTapdWorkspaces: vi.fn(),
  listTapdWorkspaceOptions: vi.fn(),
  bindTapdWorkspace: vi.fn(),
  unlinkTapdWorkspace: vi.fn(),
  runTapdSync: vi.fn(),
  listProjects: vi.fn(),
  listMembers: vi.fn(),
}));

vi.mock("@multica/core/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@multica/core/api")>();
  return { ...actual, api: apiMocks };
});

vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "ws-1" }));

vi.mock("@multica/core/permissions", () => ({
  useCurrentMember: () => ({
    role: roleRef.current,
    member: { role: roleRef.current },
    isLoading: false,
  }),
}));

vi.mock("@multica/core/paths", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@multica/core/paths")>();
  return {
    ...actual,
    useWorkspacePaths: () => ({ autopilotDetail: (id: string) => `/acme/autopilots/${id}` }),
  };
});

vi.mock("../../navigation", () => ({
  AppLink: ({ href, children, ...rest }: { href: string; children?: ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));

import { ApiError } from "@multica/core/api";
import {
  parseTapdIntegration,
  parseTapdWorkspaceLink,
  parseTapdWorkspaces,
} from "@multica/core/tapd";
import { TapdTab } from "./tapd-tab";

function renderTab() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderWithI18n(
    <QueryClientProvider client={qc}>
      <TapdTab />
    </QueryClientProvider>,
  );
}

const connected = {
  configured: true,
  status: "connected",
  last_verified_at: "2026-01-01T00:00:00Z",
  last_error: null,
  autopilot_id: "ap-1",
};

describe("TapdTab", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    roleRef.current = "admin";
    apiMocks.listProjects.mockResolvedValue({
      projects: [
        { id: "p1", title: "Alpha", archived_at: null },
        { id: "p2", title: "Old", archived_at: "2026-01-01T00:00:00Z" },
      ],
    });
    apiMocks.listMembers.mockResolvedValue([]);
    apiMocks.listTapdWorkspaces.mockResolvedValue(parseTapdWorkspaces({ links: [] }));
    apiMocks.listTapdWorkspaceOptions.mockResolvedValue([]);
  });

  it("explains how to enable the integration when the server has it off", async () => {
    apiMocks.getTapdIntegration.mockRejectedValue(
      new ApiError("TAPD integration is not enabled on this server", 503, "Service Unavailable"),
    );
    renderTab();
    expect(await screen.findByText("MULTICA_TAPD_SECRET_KEY")).toBeTruthy();
  });

  it("does not load credentials for members", () => {
    roleRef.current = "member";
    renderTab();
    expect(apiMocks.getTapdIntegration).not.toHaveBeenCalled();
  });

  it("saves the access token and verifies it right away", async () => {
    apiMocks.getTapdIntegration.mockResolvedValue(
      parseTapdIntegration({ configured: false, status: "not_configured" }),
    );
    apiMocks.saveTapdIntegration.mockResolvedValue(
      parseTapdIntegration({ ...connected, status: "unverified" }),
    );
    apiMocks.verifyTapdIntegration.mockResolvedValue(parseTapdIntegration(connected));
    renderTab();

    fireEvent.change(await screen.findByLabelText("Access token", { selector: "input" }), {
      target: { value: " secret " },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(apiMocks.saveTapdIntegration).toHaveBeenCalledWith("ws-1", { accessToken: "secret" }),
    );
    await waitFor(() => expect(apiMocks.verifyTapdIntegration).toHaveBeenCalledWith("ws-1"));
  });

  it("lists bindings and links to the sync autopilot", async () => {
    apiMocks.getTapdIntegration.mockResolvedValue(parseTapdIntegration(connected));
    apiMocks.listTapdWorkspaces.mockResolvedValue(
      parseTapdWorkspaces({
        links: [
          { tapd_workspace_id: "1001", tapd_workspace_name: "Team space", project_id: "p1", last_synced_at: null },
        ],
      }),
    );
    renderTab();

    expect(await screen.findByText("Team space")).toBeTruthy();
    expect(screen.getByText(/Alpha/)).toBeTruthy();
    const link = screen.getByText("Schedule & logs").closest("a");
    expect(link?.getAttribute("href")).toBe("/acme/autopilots/ap-1");
  });

  it("loads the TAPD workspaces the token can see", async () => {
    apiMocks.getTapdIntegration.mockResolvedValue(parseTapdIntegration(connected));
    apiMocks.listTapdWorkspaces.mockResolvedValue(
      parseTapdWorkspaces({
        links: [{ tapd_workspace_id: "1001", tapd_workspace_name: "Bound", project_id: "p1" }],
      }),
    );
    apiMocks.listTapdWorkspaceOptions.mockResolvedValue([
      { id: "1001", name: "Bound" },
      { id: "1002", name: "Free" },
    ]);
    renderTab();

    await waitFor(() => expect(apiMocks.listTapdWorkspaceOptions).toHaveBeenCalledWith("ws-1"));
    expect(await screen.findByText("Select a TAPD workspace")).toBeTruthy();
  });

  it("binds a TAPD workspace without asking for a project", async () => {
    apiMocks.getTapdIntegration.mockResolvedValue(parseTapdIntegration(connected));
    apiMocks.listTapdWorkspaceOptions.mockResolvedValue([{ id: "1002", name: "Free" }]);
    apiMocks.bindTapdWorkspace.mockResolvedValue(
      parseTapdWorkspaceLink({ tapd_workspace_id: "1002", tapd_workspace_name: "Free", project_id: "p9" }),
    );
    renderTab();

    fireEvent.click(await screen.findByText("Select a TAPD workspace"));
    fireEvent.click(await screen.findByRole("option", { name: "Free (1002)" }));
    expect(screen.queryByText("Select a project")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Bind" }));

    await waitFor(() =>
      expect(apiMocks.bindTapdWorkspace).toHaveBeenCalledWith("ws-1", { tapdWorkspaceId: "1002" }),
    );
  });

  it("keeps the workspace picker usable after a bind", async () => {
    apiMocks.getTapdIntegration.mockResolvedValue(parseTapdIntegration(connected));
    apiMocks.listTapdWorkspaceOptions.mockResolvedValue([
      { id: "1002", name: "Free" },
      { id: "1003", name: "Other" },
    ]);
    apiMocks.bindTapdWorkspace.mockImplementation(async () => {
      apiMocks.listTapdWorkspaces.mockResolvedValue(
        parseTapdWorkspaces({
          links: [{ tapd_workspace_id: "1002", tapd_workspace_name: "Free", project_id: "p9" }],
        }),
      );
      return parseTapdWorkspaceLink({ tapd_workspace_id: "1002", tapd_workspace_name: "Free", project_id: "p9" });
    });
    renderTab();

    fireEvent.click(await screen.findByText("Select a TAPD workspace"));
    fireEvent.click(await screen.findByRole("option", { name: "Free (1002)" }));
    fireEvent.click(screen.getByRole("button", { name: "Bind" }));
    await waitFor(() => expect(apiMocks.bindTapdWorkspace).toHaveBeenCalled());

    const trigger = await screen.findByText("Select a TAPD workspace");
    await waitFor(() => expect(trigger.closest("button")?.hasAttribute("disabled")).toBe(false));
    fireEvent.click(trigger);
    expect(await screen.findByRole("option", { name: "Other (1003)" })).toBeTruthy();
    expect(screen.queryByRole("option", { name: "Free (1002)" })).toBeNull();
  });

  it("does not list TAPD workspaces before a token is saved", async () => {
    apiMocks.getTapdIntegration.mockResolvedValue(
      parseTapdIntegration({ configured: false, status: "not_configured" }),
    );
    renderTab();

    expect(await screen.findByLabelText("Access token", { selector: "input" })).toBeTruthy();
    expect(apiMocks.listTapdWorkspaceOptions).not.toHaveBeenCalled();
  });
});
