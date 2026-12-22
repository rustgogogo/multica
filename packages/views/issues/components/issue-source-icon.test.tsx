import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enIssues from "../../locales/en/issues.json";
import { IssueSourceBadge, IssueSourceIcon, issueSourceKind } from "./issue-source-icon";

const TEST_RESOURCES = { en: { common: enCommon, issues: enIssues } };

function renderEn(ui: React.ReactNode) {
  return render(
    <I18nProvider resources={TEST_RESOURCES} locale="en">
      {ui}
    </I18nProvider>,
  );
}

describe("issueSourceKind", () => {
  it("maps TAPD sources and ignores the rest", () => {
    expect(issueSourceKind("tapd_story")).toBe("story");
    expect(issueSourceKind("tapd_bug")).toBe("bug");
    expect(issueSourceKind("github")).toBeNull();
    expect(issueSourceKind(null)).toBeNull();
    expect(issueSourceKind(undefined)).toBeNull();
  });
});

describe("IssueSourceIcon", () => {
  it("labels stories and bugs", () => {
    renderEn(
      <>
        <IssueSourceIcon source="tapd_story" />
        <IssueSourceIcon source="tapd_bug" />
      </>,
    );
    expect(screen.getByRole("img", { name: "Story" })).toBeTruthy();
    expect(screen.getByRole("img", { name: "Bug" })).toBeTruthy();
  });

  it("renders nothing for native issues", () => {
    const { container } = renderEn(<IssueSourceIcon source={null} />);
    expect(container.innerHTML).toBe("");
  });
});

describe("IssueSourceBadge", () => {
  it("shows the kind as text", () => {
    renderEn(<IssueSourceBadge source="tapd_bug" />);
    expect(screen.getByText("Bug")).toBeTruthy();
  });
});
