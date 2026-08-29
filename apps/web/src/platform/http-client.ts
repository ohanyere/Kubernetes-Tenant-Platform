import type {
  ActivityRecord,
  ActivityRequest,
  CreateTenantRequest,
  DeleteTenantRequest,
  ListTenantsRequest,
  PlatformHealth,
  ProfileCatalog,
  TenantDetail,
  TenantMutationResponse,
  UpdateTenantRequest,
  ViewerCapabilities,
} from "@/domain/platform";
import type { PlatformClient } from "./client";
import { PlatformApiError } from "./client";

type Fetch = typeof fetch;
export class HttpPlatformClient implements PlatformClient {
  constructor(
    private readonly baseURL: string,
    private readonly fetchImpl: Fetch = fetch,
    private readonly timeoutMs = 10_000,
  ) {}
  private async request<T>(path: string, init: RequestInit = {}): Promise<T> {
    const timeout = AbortSignal.timeout(this.timeoutMs);
    const signal = init.signal
      ? AbortSignal.any([init.signal, timeout])
      : timeout;
    const response = await this.fetchImpl(`${this.baseURL}${path}`, {
      ...init,
      signal,
      cache: "no-store",
      headers: {
        Accept: "application/json",
        ...(init.body ? { "Content-Type": "application/json" } : {}),
        ...init.headers,
      },
    });
    const body = (await response.json().catch(() => ({}))) as Record<
      string,
      unknown
    >;
    if (!response.ok)
      throw new PlatformApiError(
        response.status,
        String(body.code ?? "internal_error"),
        String(body.message ?? "The Platform API request failed."),
        body.requestId as string | undefined,
        body.fieldErrors as { field: string; message: string }[] | undefined,
      );
    return body as T;
  }
  getViewer() {
    return this.request<ViewerCapabilities>("/viewer");
  }
  listTenants(request: ListTenantsRequest) {
    const q = new URLSearchParams({
      pageSize: String(request.pageSize),
      sortField: request.sort.field,
      sortDirection: request.sort.direction,
    });
    const add = (k: string, v?: string) => {
      if (v) q.set(k, v);
    };
    const many = (k: string, v?: readonly string[]) =>
      v?.forEach((x) => q.append(k, x));
    add("search", request.search);
    add("team", request.team);
    add("environment", request.environment);
    add("cursor", request.cursor);
    many("phase", request.phases);
    many("resourceProfile", request.resourceProfiles);
    many("networkProfile", request.networkProfiles);
    many("accessProfile", request.accessProfiles);
    return this.request<Awaited<ReturnType<PlatformClient["listTenants"]>>>(
      `/tenants?${q}`,
    );
  }
  getTenant(id: string) {
    return this.request<TenantDetail>(`/tenants/${encodeURIComponent(id)}`);
  }
  createTenant(request: CreateTenantRequest) {
    return this.request<TenantMutationResponse>("/tenants", {
      method: "POST",
      headers: { "Idempotency-Key": crypto.randomUUID() },
      body: JSON.stringify(request),
    });
  }
  updateTenant(request: UpdateTenantRequest) {
    return this.request<TenantMutationResponse>(
      `/tenants/${encodeURIComponent(request.tenantId)}`,
      {
        method: "PATCH",
        headers: { "Idempotency-Key": crypto.randomUUID() },
        body: JSON.stringify({
          changes: request.changes,
          expectedGeneration: request.expectedGeneration,
          expectedDesiredRevision: request.expectedDesiredRevision,
        }),
      },
    );
  }
  deleteTenant(request: DeleteTenantRequest) {
    return this.request<TenantMutationResponse>(
      `/tenants/${encodeURIComponent(request.tenantId)}/deletion-requests`,
      {
        method: "POST",
        headers: { "Idempotency-Key": crypto.randomUUID() },
        body: JSON.stringify(request),
      },
    );
  }
  listActivity(request: ActivityRequest) {
    const q = new URLSearchParams({ pageSize: String(request.pageSize) });
    if (request.tenantId) q.set("tenantId", request.tenantId);
    if (request.team) q.set("team", request.team);
    if (request.environment) q.set("environment", request.environment);
    if (request.category) q.set("category", request.category);
    if (request.eventType) q.set("eventType", request.eventType);
    if (request.from) q.set("from", request.from);
    if (request.to) q.set("to", request.to);
    if (request.cursor) q.set("cursor", request.cursor);
    return this.request<{ items: ActivityRecord[]; nextCursor?: string }>(
      `/activity?${q}`,
    );
  }
  getProfiles() {
    return this.request<ProfileCatalog>("/profiles");
  }
  getPlatformHealth() {
    return this.request<PlatformHealth>("/platform-health");
  }
}
function apiBaseURL() {
  if (typeof window !== "undefined") return "/api/platform";
  const value = process.env.PLATFORM_API_URL;
  if (!value)
    throw new Error(
      "PLATFORM_API_URL is required for server-side Platform API requests",
    );
  return `${value.replace(/\/$/, "")}/api/v1`;
}
export const httpPlatformClient: PlatformClient = new HttpPlatformClient(
  "",
  async (input, init) => fetch(`${apiBaseURL()}${String(input)}`, init),
);
