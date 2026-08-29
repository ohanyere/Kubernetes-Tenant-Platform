import type { ListTenantsRequest, TenantPhase } from "@/domain/platform";
import { platformClient } from "./platform-client";

export function listRequestFromParams(
  params: Record<string, string | string[] | undefined>,
): ListTenantsRequest {
  const value = (key: string) =>
    Array.isArray(params[key]) ? params[key]?.[0] : params[key];
  const phase = value("phase") as TenantPhase | undefined;
  return {
    search: value("q"),
    team: value("team"),
    environment: value("environment"),
    phases: phase ? [phase] : undefined,
    cursor: value("cursor"),
    pageSize: Math.min(100, Math.max(5, Number(value("pageSize")) || 10)),
    sort: {
      field: value("sort") === "name" ? "name" : "updatedAt",
      direction: value("direction") === "asc" ? "asc" : "desc",
    },
  };
}

export async function getOverview() {
  const viewer = await platformClient.getViewer();
  const healthFallback = {
    status: "Impaired" as const,
    reconciliationSuccessPercent: 0,
    failuresLastHour: 0,
    ownershipConflicts: 0,
    mutationsLastHour: 0,
    queueDepth: 0,
    controllerAvailable: false,
    eventStoreAvailable: false,
    updatedAt: new Date(0).toISOString(),
  };
  const [tenants, activity, health] = await Promise.all([
    platformClient.listTenants({
      pageSize: 100,
      sort: { field: "updatedAt", direction: "desc" },
    }),
    platformClient.listActivity({ pageSize: 5 }),
    viewer.canViewPlatformHealth
      ? platformClient.getPlatformHealth().catch(() => healthFallback)
      : healthFallback,
  ]);
  return {
    tenants: tenants.items,
    total: tenants.page.total,
    activity: activity.items,
    health,
    viewer,
  };
}
