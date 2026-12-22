/**
 * Status + Priority filter sheet — presented as a formSheet by the parent
 * Stack. Shared by My Issues and the workspace-wide Issues page; which
 * view-store to read/write is selected by the `scope` URL param.
 *
 * Routes that open this sheet:
 *   - /[workspace]/issues-filter?scope=my   →  useMyIssuesViewStore
 *   - /[workspace]/issues-filter?scope=all  →  useIssuesViewStore
 *
 * Self-contained: reads/writes the store directly, no callback passing.
 */
import { Pressable, ScrollView, View } from "react-native";
import { useLocalSearchParams } from "expo-router";
import { useQuery } from "@tanstack/react-query";
import type { IssuePriority, IssueStatus } from "@multica/core/types";
import { Text } from "@/components/ui/text";
import { StatusIcon } from "@/components/ui/status-icon";
import { PriorityIcon } from "@/components/ui/priority-icon";
import { useIssuesViewStore } from "@/data/stores/issues-view-store";
import {
  NO_PROJECT_FILTER,
  useMyIssuesViewStore,
} from "@/data/stores/my-issues-view-store";
import { projectListOptions } from "@/data/queries/projects";
import { useWorkspaceStore } from "@/data/workspace-store";
import { statusOptions } from "@/lib/issue-status";
import { useIssueStatuses } from "@/lib/use-issue-statuses";
import { useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";

// Mirrors PRIORITY_ORDER in packages/core/issues/config/priority.ts.
const PRIORITY_ORDER: IssuePriority[] = [
  "urgent",
  "high",
  "medium",
  "low",
  "none",
];

const PRIORITY_LABEL: Record<IssuePriority, string> = {
  urgent: "issues:priority.urgent",
  high: "issues:priority.high",
  medium: "issues:priority.medium",
  low: "issues:priority.low",
  none: "issues:priority.none",
};

type Scope = "my" | "all";

export default function IssuesFilterRoute() {
  const { scope } = useLocalSearchParams<{ scope?: string }>();
  const { t } = useT("issues");
  const resolvedScope: Scope = scope === "all" ? "all" : "my";

  const statusFilters = useScopedFilters(resolvedScope, "status");
  const priorityFilters = useScopedFilters(resolvedScope, "priority");
  const projectFilters = useMyIssuesViewStore((s) => s.projectFilters);
  const wsId = useWorkspaceStore((s) => s.currentWorkspaceId);
  const { data: projects } = useQuery({
    ...projectListOptions(wsId),
    enabled: !!wsId && resolvedScope === "my",
  });
  const projectChoices = (projects ?? []).filter(
    (p) => !p.archived_at || projectFilters.includes(p.id),
  );
  // Same option list the status picker offers, so every status a user can set
  // is also a status they can filter by. (MUL-6243)
  const catalog = useIssueStatuses();
  const statusChoices = statusOptions(catalog);

  const onToggleStatus = (s: IssueStatus) => {
    if (resolvedScope === "all") {
      useIssuesViewStore.getState().toggleStatusFilter(s);
    } else {
      useMyIssuesViewStore.getState().toggleStatusFilter(s);
    }
  };
  const onTogglePriority = (p: IssuePriority) => {
    if (resolvedScope === "all") {
      useIssuesViewStore.getState().togglePriorityFilter(p);
    } else {
      useMyIssuesViewStore.getState().togglePriorityFilter(p);
    }
  };
  const onClearFilters = () => {
    if (resolvedScope === "all") {
      useIssuesViewStore.getState().clearFilters();
    } else {
      useMyIssuesViewStore.getState().clearFilters();
    }
  };

  const hasActive = statusFilters.length > 0 || priorityFilters.length > 0 || (resolvedScope === "my" && projectFilters.length > 0);

  return (
    <View className="flex-1">
      <View className="flex-row items-center justify-between px-4 pt-4 pb-3">
        <Text className="text-base font-semibold text-foreground">
          {t("filters.title")}
        </Text>
        {hasActive ? (
          <Pressable
            onPress={onClearFilters}
            hitSlop={8}
            className="px-2 py-1 active:opacity-60"
          >
            <Text className="text-sm text-primary font-medium">
              {t("filters.clear")}
            </Text>
          </Pressable>
        ) : null}
      </View>
      <ScrollView className="flex-1" showsVerticalScrollIndicator={false}>
        {resolvedScope === "my" ? (
          <>
            <SectionLabel>{t("filters.project")}</SectionLabel>
            {[{ id: NO_PROJECT_FILTER, title: t("filters.no_project") }, ...projectChoices].map((project) => {
              const checked = projectFilters.includes(project.id);
              return (
                <Pressable
                  key={project.id}
                  onPress={() => useMyIssuesViewStore.getState().toggleProjectFilter(project.id)}
                  className={cn(
                    "flex-row items-center gap-3 px-4 py-2.5 active:bg-secondary",
                    checked && "bg-secondary/60",
                  )}
                >
                  <Text className="flex-1 text-sm text-foreground" numberOfLines={1}>
                    {project.title}
                  </Text>
                  <CheckMark checked={checked} />
                </Pressable>
              );
            })}
          </>
        ) : null}
        <SectionLabel>{t("filters.status")}</SectionLabel>
        {resolvedScope === "my" && statusFilters.length === 0 ? (
          <View className="px-4 pb-1.5">
            <Text className="text-xs text-muted-foreground">{t("filters.done_hidden_hint")}</Text>
          </View>
        ) : null}
        {statusChoices.map((option) => {
          const checked = statusFilters.includes(option.key);
          return (
            <Pressable
              key={option.key}
              onPress={() => onToggleStatus(option.key)}
              className={cn(
                "flex-row items-center gap-3 px-4 py-2.5 active:bg-secondary",
                checked && "bg-secondary/60",
              )}
            >
              <StatusIcon
                status={option.key}
                category={option.category}
                icon={option.icon} color={option.color}
                size={16}
              />
              <Text className="flex-1 text-sm text-foreground">
                {catalog.labelOf(option.key)}
              </Text>
              <CheckMark checked={checked} />
            </Pressable>
          );
        })}

        {resolvedScope === "all" ? <SectionLabel>{t("filters.priority")}</SectionLabel> : null}
        {(resolvedScope === "all" ? PRIORITY_ORDER : []).map((priority) => {
          const checked = priorityFilters.includes(priority);
          return (
            <Pressable
              key={priority}
              onPress={() => onTogglePriority(priority)}
              className={cn(
                "flex-row items-center gap-3 px-4 py-2.5 active:bg-secondary",
                checked && "bg-secondary/60",
              )}
            >
              <PriorityIcon priority={priority} />
              <Text className="flex-1 text-sm text-foreground">
                {t(PRIORITY_LABEL[priority])}
              </Text>
              <CheckMark checked={checked} />
            </Pressable>
          );
        })}
      </ScrollView>
    </View>
  );
}

function useScopedFilters(
  scope: Scope,
  kind: "status",
): IssueStatus[];
function useScopedFilters(
  scope: Scope,
  kind: "priority",
): IssuePriority[];
function useScopedFilters(
  scope: Scope,
  kind: "status" | "priority",
): IssueStatus[] | IssuePriority[] {
  const allStatus = useIssuesViewStore((s) => s.statusFilters);
  const allPriority = useIssuesViewStore((s) => s.priorityFilters);
  const myStatus = useMyIssuesViewStore((s) => s.statusFilters);
  const myPriority = useMyIssuesViewStore((s) => s.priorityFilters);
  if (scope === "all") {
    return kind === "status" ? allStatus : allPriority;
  }
  return kind === "status" ? myStatus : myPriority;
}

function SectionLabel({ children }: { children: string }) {
  return (
    <View className="px-4 pt-3 pb-1.5">
      <Text className="text-xs uppercase tracking-wider text-muted-foreground font-medium">
        {children}
      </Text>
    </View>
  );
}

function CheckMark({ checked }: { checked: boolean }) {
  if (!checked) return null;
  return <Text className="text-sm text-primary font-semibold">✓</Text>;
}
