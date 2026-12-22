// @vitest-environment node
import { describe, expect, it } from "vitest";
import { parseWithFallback } from "./schema";
import { EMPTY_MOBILE_QR_SESSION, MobileQRSessionSchema } from "./schemas";

describe("MobileQRSessionSchema", () => {
  const endpoint = "POST /api/auth/mobile-qr";

  it("parses a full response and preserves unknown future fields", () => {
    const parsed = parseWithFallback(
      {
        code: "abc123",
        expires_at: "2026-12-17T08:40:00Z",
        public_url: "https://api.multica.ai",
        lan_urls: ["http://192.168.1.31:8080"],
        future_field: true,
      },
      MobileQRSessionSchema,
      EMPTY_MOBILE_QR_SESSION,
      { endpoint },
    );
    expect(parsed.code).toBe("abc123");
    expect(parsed.expires_at).toBe("2026-12-17T08:40:00Z");
    expect(parsed.public_url).toBe("https://api.multica.ai");
    expect(parsed.lan_urls).toEqual(["http://192.168.1.31:8080"]);
  });

  it("defaults optional fields and falls back on malformed shapes", () => {
    const partial = parseWithFallback(
      { code: "abc123", expires_at: "2026-12-17T08:40:00Z", lan_urls: "bad" },
      MobileQRSessionSchema,
      EMPTY_MOBILE_QR_SESSION,
      { endpoint },
    );
    expect(partial.code).toBe("abc123");
    expect(partial.public_url).toBe("");
    expect(partial.lan_urls).toEqual([]);

    const malformed = parseWithFallback(
      null,
      MobileQRSessionSchema,
      EMPTY_MOBILE_QR_SESSION,
      { endpoint },
    );
    expect(malformed).toEqual(EMPTY_MOBILE_QR_SESSION);
  });
});
