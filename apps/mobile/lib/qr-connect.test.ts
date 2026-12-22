// @vitest-environment node
import { describe, expect, it } from "vitest";
import { parseConnectQRPayload } from "./qr-connect";

describe("parseConnectQRPayload", () => {
  it("parses a valid multica://auth/connect payload", () => {
    const res = parseConnectQRPayload(
      "multica://auth/connect?api=http%3A%2F%2F192.168.1.31%3A8080%2Fapi&code=abc123&ws=acme",
    );
    expect(res).toEqual({
      ok: true,
      apiUrl: "http://192.168.1.31:8080",
      code: "abc123",
      workspaceSlug: "acme",
    });
  });

  it("also accepts multica://connect without workspace slug", () => {
    const res = parseConnectQRPayload(
      "multica://connect?api=https%3A%2F%2Fapi.multica.ai&code=xyz789",
    );
    expect(res).toEqual({
      ok: true,
      apiUrl: "https://api.multica.ai",
      code: "xyz789",
      workspaceSlug: null,
    });
  });

  it("rejects non-multica URLs and missing code", () => {
    expect(parseConnectQRPayload("https://example.com")).toEqual({
      ok: false,
      reason: "invalid_qr",
    });
    expect(parseConnectQRPayload("multica://auth/connect?api=http://192.168.1.31:8080")).toEqual({
      ok: false,
      reason: "invalid_qr",
    });
  });

  it("rejects invalid api URLs", () => {
    expect(parseConnectQRPayload("multica://auth/connect?api=javascript:alert(1)&code=abc")).toEqual({
      ok: false,
      reason: "invalid_url",
    });
  });
});
