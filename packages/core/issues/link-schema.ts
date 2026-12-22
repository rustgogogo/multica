import { z } from "zod";
import { parseWithFallback } from "../api/schema";

// Mirrors handler/issue_link.go. Rows without an id or URL are dropped so a
// newer server never breaks the list. Kept apart from ./links so the API
// client can import it without a cycle.

const linkSchema = z
  .object({
    id: z.string(),
    issue_id: z.string().catch(""),
    url: z.string(),
    title: z.string().catch(""),
    created_at: z.string().catch(""),
  })
  .transform((v) => ({
    id: v.id,
    issueId: v.issue_id,
    url: v.url,
    title: v.title,
    createdAt: v.created_at,
  }));

export type IssueLink = z.output<typeof linkSchema>;

const linksSchema = z.object({
  links: z
    .array(z.unknown())
    .catch([])
    .transform((rows) =>
      rows.flatMap((row) => {
        const parsed = linkSchema.safeParse(row);
        return parsed.success && parsed.data.id && parsed.data.url ? [parsed.data] : [];
      }),
    ),
});

export function parseIssueLinks(data: unknown): IssueLink[] {
  return parseWithFallback(data, linksSchema, { links: [] }, { endpoint: "issue links" }).links;
}

export interface IssueLinkInput {
  url: string;
  title: string;
}

/** Accepts absolute http(s) URLs, matching the server's rule. */
export function isValidIssueLinkUrl(value: string): boolean {
  try {
    const u = new URL(value.trim());
    return (u.protocol === "http:" || u.protocol === "https:") && !!u.host;
  } catch {
    return false;
  }
}
