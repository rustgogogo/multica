// @vitest-environment node
import { describe, expect, it } from "vitest";
import { isValidIssueLinkUrl, parseIssueLinks } from "./link-schema";

describe("parseIssueLinks", () => {
  it("maps rows and drops malformed ones", () => {
    const links = parseIssueLinks({
      links: [
        { id: "l1", issue_id: "i1", url: "https://example.com", title: "Docs", created_at: "t" },
        { id: "l2", url: "https://example.com/b" },
        { id: "", url: "https://example.com/c" },
        { title: "no url" },
        "garbage",
      ],
    });
    expect(links).toEqual([
      { id: "l1", issueId: "i1", url: "https://example.com", title: "Docs", createdAt: "t" },
      { id: "l2", issueId: "", url: "https://example.com/b", title: "", createdAt: "" },
    ]);
  });

  it("falls back to an empty list", () => {
    expect(parseIssueLinks(null)).toEqual([]);
    expect(parseIssueLinks({ links: "nope" })).toEqual([]);
  });
});

describe("isValidIssueLinkUrl", () => {
  it("accepts only absolute http(s) URLs", () => {
    expect(isValidIssueLinkUrl("https://example.com/a")).toBe(true);
    expect(isValidIssueLinkUrl(" http://example.com ")).toBe(true);
    expect(isValidIssueLinkUrl("javascript:alert(1)")).toBe(false);
    expect(isValidIssueLinkUrl("example.com")).toBe(false);
    expect(isValidIssueLinkUrl("")).toBe(false);
  });
});
