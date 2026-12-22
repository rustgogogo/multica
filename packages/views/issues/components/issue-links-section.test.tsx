import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enIssues from "../../locales/en/issues.json";
import { IssueAddLinkButton, IssueLinksList } from "./issue-links-section";

const TEST_RESOURCES = { en: { common: enCommon, issues: enIssues } };

const apiMock = vi.hoisted(() => ({
  listIssueLinks: vi.fn(),
  createIssueLinks: vi.fn(),
  deleteIssueLink: vi.fn(),
}));
vi.mock("@multica/core/api", () => ({ api: apiMock }));
const openExternal = vi.hoisted(() => vi.fn());
vi.mock("../../platform/open-external", () => ({ openExternal }));

function renderWithProviders(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <I18nProvider resources={TEST_RESOURCES} locale="en">
        {ui}
      </I18nProvider>
    </QueryClientProvider>,
  );
}

const link = (id: string, url: string, title: string) => ({
  id,
  issueId: "issue-1",
  url,
  title,
  createdAt: "2026-01-01T00:00:00Z",
});

describe("IssueLinksList", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("shows titled links and opens them in the system browser", async () => {
    apiMock.listIssueLinks.mockResolvedValue([
      link("l1", "https://example.com/spec", "Spec"),
      link("l2", "https://example.com/raw", ""),
    ]);
    renderWithProviders(<IssueLinksList wsId="ws-1" issueId="issue-1" canEdit />);

    const titled = await screen.findByRole("link", { name: "Spec" });
    fireEvent.click(titled);
    expect(openExternal).toHaveBeenCalledWith("https://example.com/spec");
    expect(screen.getByRole("link", { name: "https://example.com/raw" })).toBeTruthy();
  });

  it("deletes a link", async () => {
    apiMock.listIssueLinks.mockResolvedValue([link("l1", "https://example.com/spec", "Spec")]);
    apiMock.deleteIssueLink.mockResolvedValue(undefined);
    renderWithProviders(<IssueLinksList wsId="ws-1" issueId="issue-1" canEdit />);

    fireEvent.click(await screen.findByRole("button", { name: "Remove link" }));
    await waitFor(() => expect(apiMock.deleteIssueLink).toHaveBeenCalledWith("issue-1", "l1"));
  });

  it("hides delete for read-only viewers", async () => {
    apiMock.listIssueLinks.mockResolvedValue([link("l1", "https://example.com/spec", "Spec")]);
    renderWithProviders(<IssueLinksList wsId="ws-1" issueId="issue-1" canEdit={false} />);

    await screen.findByRole("link", { name: "Spec" });
    expect(screen.queryByRole("button", { name: "Remove link" })).toBeNull();
  });
});

describe("IssueAddLinkButton", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("submits several titled links at once", async () => {
    apiMock.createIssueLinks.mockResolvedValue([]);
    renderWithProviders(<IssueAddLinkButton wsId="ws-1" issueId="issue-1" />);

    fireEvent.click(screen.getByRole("button", { name: "Add link" }));
    fireEvent.click(await screen.findByRole("button", { name: "Add another link" }));
    const titles = screen.getAllByRole("textbox", { name: "Title" });
    const urls = screen.getAllByRole("textbox", { name: "URL" });
    fireEvent.change(titles[0]!, { target: { value: "Design" } });
    fireEvent.change(urls[0]!, { target: { value: " https://example.com/design " } });
    fireEvent.change(urls[1]!, { target: { value: "https://example.com/plain" } });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));

    await waitFor(() =>
      expect(apiMock.createIssueLinks).toHaveBeenCalledWith("issue-1", [
        { url: "https://example.com/design", title: "Design" },
        { url: "https://example.com/plain", title: "" },
      ]),
    );
  });

  it("blocks non-http URLs", async () => {
    renderWithProviders(<IssueAddLinkButton wsId="ws-1" issueId="issue-1" />);

    fireEvent.click(screen.getByRole("button", { name: "Add link" }));
    fireEvent.change(await screen.findByRole("textbox", { name: "URL" }), {
      target: { value: "javascript:alert(1)" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));

    expect(await screen.findByText("Enter a full http(s) URL.")).toBeTruthy();
    expect(apiMock.createIssueLinks).not.toHaveBeenCalled();
  });
});
