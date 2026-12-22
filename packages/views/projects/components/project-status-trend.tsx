"use client";

import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@multica/ui/components/ui/chart";
import { useWorkspaceId } from "@multica/core/hooks";
import { paletteColor } from "@multica/core/appearance";
import { isBuiltInIssueStatus, useIssueStatuses } from "@multica/core/issue-statuses";
import type { IssueStatusCategory, ProjectStatusTrendDay } from "@multica/core/types";
import { projectStatusTrendOptions } from "@multica/core/projects/queries";
import { useLocale, useT } from "../../i18n";

const TREND_DAYS = 7;

// Built-ins paint from their theme tokens. Backlog, todo and cancelled share
// the muted token, so two of them are faded to stay apart in one stack.
const BUILT_IN_FILL: Record<string, string> = {
  backlog: "color-mix(in oklab, var(--color-status-backlog) 45%, transparent)",
  todo: "var(--color-status-todo)",
  in_progress: "var(--color-status-in-progress)",
  in_review: "var(--color-status-in-review)",
  done: "var(--color-status-done)",
  blocked: "var(--color-status-blocked)",
  cancelled: "color-mix(in oklab, var(--color-status-cancelled) 20%, transparent)",
};

const CATEGORY_FILL: Partial<Record<IssueStatusCategory, string>> = {
  started: "var(--warning)",
  done: "var(--info)",
};

function browserTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

/** Stacked bars: one per day, one segment per status, for the last week. */
export function ProjectStatusTrend({ projectId }: { projectId: string }) {
  const wsId = useWorkspaceId();
  const tz = useMemo(browserTimeZone, []);
  const { data } = useQuery(projectStatusTrendOptions(wsId, projectId, TREND_DAYS, tz));
  if (!data) return <div className="aspect-[3/1] w-full" aria-hidden="true" />;
  return <StatusTrendChart days={data.days} />;
}

export function StatusTrendChart({ days }: { days: ProjectStatusTrendDay[] }) {
  const { t } = useT("projects");
  const locale = useLocale();
  const wsId = useWorkspaceId();
  const catalog = useIssueStatuses(wsId);

  const { config, rows, series } = useMemo(() => {
    const present = new Set<string>();
    for (const day of days) {
      for (const [key, n] of Object.entries(day.counts)) if (n > 0) present.add(key);
    }
    // Catalog display order first, then any key the catalog doesn't know.
    const ordered = catalog.statuses.map((s) => s.key).filter((key) => present.delete(key));
    ordered.push(...present);

    // Series ids are positional: a custom status key isn't guaranteed to be a
    // valid CSS custom-property name, and ChartContainer derives one from it.
    const series = ordered.map((key, i) => ({ id: `s${i}`, key }));
    const config: ChartConfig = {};
    for (const { id, key } of series) {
      const custom = isBuiltInIssueStatus(key) ? null : catalog.colorOf(key);
      config[id] = {
        label: catalog.labelOf(key),
        color: custom
          ? paletteColor(custom)
          : BUILT_IN_FILL[key] ?? CATEGORY_FILL[catalog.categoryOf(key)] ?? "var(--muted-foreground)",
      };
    }
    const format = new Intl.DateTimeFormat(locale, { month: "short", day: "numeric", timeZone: "UTC" });
    const rows = days.map((day) => {
      const row: Record<string, string | number> = {
        label: format.format(Date.parse(`${day.date}T00:00:00Z`)),
      };
      for (const { id, key } of series) row[id] = day.counts[key] ?? 0;
      return row;
    });
    return { config, rows, series };
  }, [days, catalog, locale]);

  if (series.length === 0) {
    return (
      <p className="py-6 text-center text-caption text-muted-foreground">
        {t(($) => $.detail.status_trend.empty)}
      </p>
    );
  }

  return (
    <ChartContainer config={config} className="aspect-[3/1] w-full">
      <BarChart data={rows} margin={{ left: 0, right: 0, top: 4, bottom: 0 }}>
        <CartesianGrid vertical={false} />
        <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} />
        <YAxis tickLine={false} axisLine={false} tickMargin={8} allowDecimals={false} width="auto" />
        <ChartTooltip
          content={
            <ChartTooltipContent
              footer={(payload) => {
                const total = payload.reduce(
                  (sum, item) => sum + (typeof item.value === "number" ? item.value : 0),
                  0,
                );
                return (
                  <div className="flex items-center justify-between gap-2 font-medium">
                    <span>{t(($) => $.detail.status_trend.total)}</span>
                    <span className="font-mono tabular-nums">{total.toLocaleString(locale)}</span>
                  </div>
                );
              }}
            />
          }
        />
        {series.map(({ id }, i) => (
          <Bar
            key={id}
            dataKey={id}
            stackId="status"
            fill={`var(--color-${id})`}
            radius={i === series.length - 1 ? [3, 3, 0, 0] : [0, 0, 0, 0]}
          />
        ))}
      </BarChart>
    </ChartContainer>
  );
}
