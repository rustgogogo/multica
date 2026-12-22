/**
 * "My Issues" tab. Shows every issue related to the user — assigned to
 * them, created by them, or assigned to their agents / squads — merged into
 * one list across all statuses (see `myAllIssuesOptions`).
 *
 * Filters: project + status. With no status selected, done issues are hidden;
 * picking statuses shows exactly those. Issues are grouped by concrete status
 * key; empty sections are omitted.
 *
 * Filter state lives in `useMyIssuesViewStore` and is cleared on workspace
 * change via the shared `useClearFiltersOnWorkspaceChange` hook.
 */
import { useMemo } from "react";
import { Pressable, SectionList, View } from "react-native";
import { useQuery } from "@tanstack/react-query";
import { router, useIsFocused } from "expo-router";
import { Ionicons } from "@expo/vector-icons";
import type { IssueStatus } from "@multica/core/types";
import { Text } from "@/components/ui/text";
import { Button } from "@/components/ui/button";
import { Header } from "@/components/ui/header";
import { HeaderActions } from "@/components/ui/app-header-actions";
import { StatusIcon } from "@/components/ui/status-icon";
import { IssueRow } from "@/components/issue/issue-row";
import { IssuesLoading } from "@/components/issue/issues-loading";
import { myAllIssuesOptions } from "@/data/queries/my-issues";
import { projectListOptions } from "@/data/queries/projects";
import { useAuthStore } from "@/data/auth-store";
import { useWorkspaceStore } from "@/data/workspace-store";
import {
  NO_PROJECT_FILTER,
  useMyIssuesViewStore,
} from "@/data/stores/my-issues-view-store";
import { useClearFiltersOnWorkspaceChange } from "@/lib/use-clear-filters-on-workspace-change";
import { useT } from "@/lib/i18n";
import { useIssueStatuses } from "@/lib/use-issue-statuses";
import { groupIssuesByStatus } from "@/lib/group-issues-by-status";
import { filterMyIssues } from "@/lib/filter-my-issues";
import { useColorScheme } from "@/lib/use-color-scheme";
import { THEME } from "@/lib/theme";

export default function MyIssues() {
  const isFocused = useIsFocused();
  const userId = useAuthStore((s) => s.user?.id ?? null);
  const wsId = useWorkspaceStore((s) => s.currentWorkspaceId);
  const wsSlug = useWorkspaceStore((s) => s.currentWorkspaceSlug);
  const { t } = useT("issues");

  const statusFilters = useMyIssuesViewStore((s) => s.statusFilters);
  const projectFilters = useMyIssuesViewStore((s) => s.projectFilters);

  const openFilter = () => {
    if (!wsSlug) return;
    router.push({
      pathname: "/[workspace]/issues-filter",
      params: { workspace: wsSlug, scope: "my" },
    });
  };

  useClearFiltersOnWorkspaceChange(
    useMyIssuesViewStore.getState().clearFilters,
    wsId,
  );

  const { data, isLoading, error, refetch, isRefetching } = useQuery(
    myAllIssuesOptions(wsId, userId),
  );
  const { data: projects } = useQuery(projectListOptions(wsId));

  // Catalog labels and ordering enhance exact-key sections without blocking rows.
  const catalog = useIssueStatuses();

  const filtered = useMemo(
    () =>
      filterMyIssues(data ?? [], {
        statusFilters,
        projectFilters,
        isDoneStatus: (s) => catalog.categoryOf(s) === "done",
      }),
    [data, statusFilters, projectFilters, catalog],
  );

  const sections = useMemo(() => groupIssuesByStatus(filtered, catalog.statuses), [filtered, catalog.statuses]);

  const hasActiveFilters =
    statusFilters.length > 0 || projectFilters.length > 0;
  const projectLabelOf = (id: string) =>
    id === NO_PROJECT_FILTER
      ? t("filters.no_project")
      : projects?.find((p) => p.id === id)?.title ?? id;

  const showEmptyState =
    !isLoading && !error && filtered.length === 0;

  return (
    <View className="flex-1 bg-background">
      <Header title={t("navigation:tabs.my_issues")} right={<HeaderActions />} />
      <FilterToolbar
        projectCount={projectFilters.length}
        statusCount={statusFilters.length}
        onOpenFilter={openFilter}
      />
      {hasActiveFilters ? (
        <ActiveFilterChips
          statusFilters={statusFilters}
          projectFilters={projectFilters}
          statusLabelOf={catalog.labelOf}
          projectLabelOf={projectLabelOf}
          onClearStatus={(s) =>
            useMyIssuesViewStore.getState().toggleStatusFilter(s)
          }
          onClearProject={(p) =>
            useMyIssuesViewStore.getState().toggleProjectFilter(p)
          }
        />
      ) : null}
      {isLoading ? (
        <IssuesLoading />
      ) : error ? (
        <View className="px-4 gap-3 pt-4">
          <Text className="text-sm text-destructive">
            {t("errors.load_failed", {
              message: error instanceof Error ? error.message : "unknown",
            })}
          </Text>
          <Button variant="outline" onPress={() => refetch()}>
            <Text>{t("common:actions.retry")}</Text>
          </Button>
        </View>
      ) : showEmptyState ? (
        <EmptyState
          message={
            hasActiveFilters
              ? t("empty.filtered")
              : t("empty.mine")
          }
        />
      ) : (
        <SectionList
          sections={sections}
          keyExtractor={(item) => item.id}
          stickySectionHeadersEnabled={false}
          ItemSeparatorComponent={() => (
            <View className="h-px bg-border ml-4" />
          )}
          renderSectionHeader={({ section }) => (
            <SectionHeader
              status={section.status}
              count={section.data.length}
            />
          )}
          contentContainerClassName="pb-6"
          renderItem={({ item }) => (
            <IssueRow
              issue={item}
              onPress={() => {
                if (wsSlug) router.push(`/${wsSlug}/issue/${item.id}`);
              }}
            />
          )}
          refreshing={isFocused && isRefetching}
          onRefresh={refetch}
        />
      )}

    </View>
  );
}

/**
 * Toolbar row: "Project" and "Status" filter triggers. Both open the shared
 * filter sheet; a count badge shows how many values are selected.
 */
function FilterToolbar({
  projectCount,
  statusCount,
  onOpenFilter,
}: {
  projectCount: number;
  statusCount: number;
  onOpenFilter: () => void;
}) {
  const { t } = useT("issues");
  return (
    <View className="flex-row items-center gap-2 px-4 pt-2 pb-2">
      <FilterTrigger
        icon="folder-outline"
        label={t("filters.project")}
        count={projectCount}
        onPress={onOpenFilter}
      />
      <FilterTrigger
        icon="ellipse-outline"
        label={t("filters.status")}
        count={statusCount}
        onPress={onOpenFilter}
      />
    </View>
  );
}

function FilterTrigger({
  icon,
  label,
  count,
  onPress,
}: {
  icon: "folder-outline" | "ellipse-outline";
  label: string;
  count: number;
  onPress: () => void;
}) {
  const { colorScheme } = useColorScheme();
  const active = count > 0;
  return (
    <Button
      variant="outline"
      size="sm"
      onPress={onPress}
      className={active ? "bg-accent" : ""}
      accessibilityState={{ selected: active }}
    >
      <View className="flex-row items-center gap-1.5">
        <Ionicons name={icon} size={14} color={THEME[colorScheme].mutedForeground} />
        <Text className={active ? "text-accent-foreground" : "text-muted-foreground"}>
          {active ? `${label} · ${count}` : label}
        </Text>
        <Ionicons name="chevron-down" size={12} color={THEME[colorScheme].mutedForeground} />
      </View>
    </Button>
  );
}

function ActiveFilterChips({
  statusFilters,
  projectFilters,
  statusLabelOf,
  projectLabelOf,
  onClearStatus,
  onClearProject,
}: {
  statusFilters: IssueStatus[];
  projectFilters: string[];
  /** Resolves a status KEY — which can be a custom one — to its label. */
  statusLabelOf: (statusKey: string) => string;
  projectLabelOf: (projectId: string) => string;
  onClearStatus: (s: IssueStatus) => void;
  onClearProject: (p: string) => void;
}) {
  return (
    <View className="flex-row flex-wrap gap-1.5 px-4 pb-2">
      {projectFilters.map((p) => (
        <Chip key={`p-${p}`} label={projectLabelOf(p)} onClear={() => onClearProject(p)} />
      ))}
      {statusFilters.map((s) => (
        <Chip key={`s-${s}`} label={statusLabelOf(s)} onClear={() => onClearStatus(s)} />
      ))}
    </View>
  );
}

function Chip({ label, onClear }: { label: string; onClear: () => void }) {
  const { colorScheme } = useColorScheme();
  return (
    <Pressable
      onPress={onClear}
      className="flex-row items-center gap-1 pl-2.5 pr-2 py-1 rounded-full border border-border bg-secondary/40 active:bg-secondary"
    >
      <Text className="text-xs text-foreground">{label}</Text>
      <Ionicons
        name="close"
        size={12}
        color={THEME[colorScheme].mutedForeground}
      />
    </Pressable>
  );
}

// The section header names its concrete built-in or custom status.
function SectionHeader({
  status,
  count,
}: {
  status: IssueStatus;
  count: number;
}) {
  const catalog = useIssueStatuses();
  return (
    <View className="flex-row items-center gap-2 px-4 py-2 bg-background">
      {/* Category keys resolve to their canonical lifecycle glyph. */}
      <StatusIcon status={status} category={catalog.categoryOf(status)} icon={catalog.iconOf(status)} color={catalog.colorOf(status)} size={14} />
      <Text className="text-xs uppercase tracking-wider text-muted-foreground font-medium">
        {catalog.labelOf(status)}
      </Text>
      <Text className="text-xs text-muted-foreground/60">{count}</Text>
    </View>
  );
}

function EmptyState({ message }: { message: string }) {
  return (
    <View className="flex-1 items-center justify-center px-6">
      <Text className="text-sm text-muted-foreground text-center">
        {message}
      </Text>
    </View>
  );
}
