// @vitest-environment node
import { describe, expect, it } from "vitest";
import {
  buildMobileConnectDeepLink,
  collectMobileServerUrlCandidates,
  isLoopbackServerUrl,
  normalizeMobileServerUrl,
  resolveDefaultMobileServerUrl,
} from "./mobile-connect-url";

describe("mobile-connect-url", () => {
  it("normalizes http(s) URLs and strips trailing slashes and /api suffix", () => {
    expect(normalizeMobileServerUrl("http://192.168.1.31:8080/")).toBe("http://192.168.1.31:8080");
    expect(normalizeMobileServerUrl("https://api.example.com/api/")).toBe("https://api.example.com");
    expect(normalizeMobileServerUrl("https://host.test/multica/api")).toBe("https://host.test/multica");
    expect(normalizeMobileServerUrl("ftp://example.com")).toBe("");
    expect(normalizeMobileServerUrl("not a url")).toBe("");
  });

  it("detects loopback URLs", () => {
    expect(isLoopbackServerUrl("http://localhost:3000")).toBe(true);
    expect(isLoopbackServerUrl("http://127.0.0.1:8080")).toBe(true);
    expect(isLoopbackServerUrl("http://192.168.1.31:8080")).toBe(false);
  });

  it("prefers LAN URL when web/desktop is running on localhost", () => {
    expect(
      resolveDefaultMobileServerUrl({
        apiBaseUrl: "http://localhost:8080",
        windowOrigin: "http://localhost:3000",
        session: {
          public_url: "",
          lan_urls: ["http://192.168.1.31:8080", "http://192.168.2.89:8080"],
        },
      }),
    ).toBe("http://192.168.1.31:8080");
  });

  it("prefers explicit non-loopback apiBaseUrl over LAN URLs", () => {
    expect(
      resolveDefaultMobileServerUrl({
        apiBaseUrl: "https://api.multica.ai",
        windowOrigin: "https://app.multica.ai",
        session: {
          public_url: "https://api.multica.ai",
          lan_urls: ["http://10.0.0.5:8080"],
        },
      }),
    ).toBe("https://api.multica.ai");
  });

  it("deduplicates non-loopback candidate URLs", () => {
    expect(
      collectMobileServerUrlCandidates({
        apiBaseUrl: "http://localhost:8080",
        windowOrigin: "http://localhost:3000",
        session: {
          public_url: "",
          lan_urls: ["http://192.168.1.31:8080/", "http://192.168.1.31:8080", "http://192.168.2.89:8080"],
        },
      }),
    ).toEqual(["http://192.168.1.31:8080", "http://192.168.2.89:8080"]);
  });

  it("builds a multica://auth/connect deep link", () => {
    const link = buildMobileConnectDeepLink({
      serverUrl: "http://192.168.1.31:8080/",
      code: "secret-code-123",
      workspaceSlug: "acme",
    });
    const parsed = new URL(link);
    expect(parsed.protocol).toBe("multica:");
    expect(parsed.host).toBe("auth");
    expect(parsed.pathname).toBe("/connect");
    expect(parsed.searchParams.get("api")).toBe("http://192.168.1.31:8080");
    expect(parsed.searchParams.get("code")).toBe("secret-code-123");
    expect(parsed.searchParams.get("ws")).toBe("acme");
  });
});
