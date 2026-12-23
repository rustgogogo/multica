import {
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../api";
import { autopilotKeys } from "../autopilots/queries";
import { issueKeys } from "../issues/queries";
import { projectKeys } from "../projects/queries";
import type { TapdIntegration } from "./schema";

export const tapdKeys = {
  all: (wsId: string) => ["tapd", wsId] as const,
  integration: (wsId: string) => [...tapdKeys.all(wsId), "integration"] as const,
  workspaces: (wsId: string) => [...tapdKeys.all(wsId), "workspaces"] as const,
  options: (wsId: string) => [...tapdKeys.all(wsId), "options"] as const,
};

export const tapdIntegrationOptions = (wsId: string) =>
  queryOptions({
    queryKey: tapdKeys.integration(wsId),
    queryFn: () => api.getTapdIntegration(wsId),
    enabled: !!wsId,
    // A 503 (feature disabled on this server) or 403 will not fix itself.
    retry: false,
  });

export const tapdWorkspacesOptions = (wsId: string) =>
  queryOptions({
    queryKey: tapdKeys.workspaces(wsId),
    queryFn: () => api.listTapdWorkspaces(wsId),
    enabled: !!wsId,
    retry: false,
  });

export const tapdWorkspaceOptionsQuery = (wsId: string) =>
  queryOptions({
    queryKey: tapdKeys.options(wsId),
    queryFn: () => api.listTapdWorkspaceOptions(wsId),
    enabled: !!wsId,
    retry: false,
    staleTime: 60_000,
  });

function useSetIntegration(wsId: string) {
  const qc = useQueryClient();
  return (data: TapdIntegration) => {
    qc.setQueryData(tapdKeys.integration(wsId), data);
  };
}

export function useSaveTapdIntegration(wsId: string) {
  const qc = useQueryClient();
  const setIntegration = useSetIntegration(wsId);
  return useMutation({
    mutationFn: (input: { accessToken: string }) => api.saveTapdIntegration(wsId, input),
    onSuccess: (data) => {
      setIntegration(data);
      // A new token may act as a different TAPD user with other workspaces.
      void qc.invalidateQueries({ queryKey: tapdKeys.options(wsId) });
    },
  });
}

export function useVerifyTapdIntegration(wsId: string) {
  const setIntegration = useSetIntegration(wsId);
  return useMutation({
    mutationFn: () => api.verifyTapdIntegration(wsId),
    onSuccess: setIntegration,
  });
}

export function useDeleteTapdIntegration(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteTapdIntegration(wsId),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: tapdKeys.all(wsId) });
      // Disconnecting pauses the TAPD sync autopilot.
      void qc.invalidateQueries({ queryKey: autopilotKeys.all(wsId) });
    },
  });
}

export function useBindTapdWorkspace(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { tapdWorkspaceId: string }) => api.bindTapdWorkspace(wsId, input),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: tapdKeys.all(wsId) });
      // Binding creates a project named after the TAPD workspace.
      void qc.invalidateQueries({ queryKey: projectKeys.all(wsId) });
      // The first binding creates (or resumes) the TAPD sync autopilot.
      void qc.invalidateQueries({ queryKey: autopilotKeys.all(wsId) });
    },
  });
}

export function useUnlinkTapdWorkspace(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (tapdWorkspaceId: string) => api.unlinkTapdWorkspace(wsId, tapdWorkspaceId),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: tapdKeys.workspaces(wsId) });
    },
  });
}

// Stops every running run of the TAPD sync autopilot. "Sync now" waits for
// its run to finish, so the caller does not know the run ID while it syncs.
export function useStopTapdSync(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (autopilotId: string) => {
      const { runs } = await api.listAutopilotRuns(autopilotId, { limit: 20 });
      const running = (runs ?? []).filter((r) => r.status === "running");
      await Promise.all(running.map((r) => api.stopAutopilotRun(autopilotId, r.id)));
      return running.length;
    },
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: autopilotKeys.all(wsId) });
    },
  });
}

export function useRunTapdSync(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.runTapdSync(wsId),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: tapdKeys.workspaces(wsId) });
      void qc.invalidateQueries({ queryKey: autopilotKeys.all(wsId) });
    },
  });
}

export function usePullTapdStoryBugs(wsId: string, issueId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.pullTapdStoryBugs(issueId),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: issueKeys.children(wsId, issueId) });
      void qc.invalidateQueries({ queryKey: issueKeys.childProgress(wsId) });
      void qc.invalidateQueries({ queryKey: issueKeys.list(wsId) });
    },
  });
}
