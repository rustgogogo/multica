import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import type { IssueLinkInput } from "./link-schema";
import { issueKeys } from "./queries";

export {
  isValidIssueLinkUrl,
  parseIssueLinks,
  type IssueLink,
  type IssueLinkInput,
} from "./link-schema";

export const issueLinkKeys = {
  list: (wsId: string, issueId: string) => [...issueKeys.all(wsId), "links", issueId] as const,
};

export function issueLinksOptions(wsId: string, issueId: string) {
  return queryOptions({
    queryKey: issueLinkKeys.list(wsId, issueId),
    queryFn: () => api.listIssueLinks(issueId),
    enabled: !!wsId && !!issueId,
  });
}

export function useAddIssueLinks(wsId: string, issueId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (links: IssueLinkInput[]) => api.createIssueLinks(issueId, links),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: issueLinkKeys.list(wsId, issueId) });
    },
  });
}

export function useDeleteIssueLink(wsId: string, issueId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (linkId: string) => api.deleteIssueLink(issueId, linkId),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: issueLinkKeys.list(wsId, issueId) });
    },
  });
}
