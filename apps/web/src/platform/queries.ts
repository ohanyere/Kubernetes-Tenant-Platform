import type { ListTenantsRequest, TenantPhase } from "@/domain/platform";
import { platformClient } from "./mock-client";

export function listRequestFromParams(params: Record<string, string | string[] | undefined>): ListTenantsRequest {
  const value = (key: string) => Array.isArray(params[key]) ? params[key]?.[0] : params[key];
  const phase = value("phase") as TenantPhase | undefined;
  return { search: value("q"), team: value("team"), environment: value("environment"), phases: phase ? [phase] : undefined, cursor: value("cursor"), pageSize: Math.min(100, Math.max(5, Number(value("pageSize")) || 10)), sort: { field: value("sort") === "name" ? "name" : "updatedAt", direction: value("direction") === "asc" ? "asc" : "desc" } };
}

export async function getOverview() {
  const [tenants, activity, health, viewer] = await Promise.all([platformClient.listTenants({ pageSize: 100, sort: { field: "updatedAt", direction: "desc" } }), platformClient.listActivity({ pageSize: 5 }), platformClient.getPlatformHealth(), platformClient.getViewer()]);
  return { tenants: tenants.items, total: tenants.page.total, activity: activity.items, health, viewer };
}
