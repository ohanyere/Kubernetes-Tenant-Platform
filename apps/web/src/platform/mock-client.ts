import { profileCatalog } from "@/domain/profiles";
import {
  tenantIntentSchema,
  type ListTenantsRequest,
  type PlatformHealth,
  type TenantDetail,
} from "@/domain/platform";
import type { PlatformClient } from "./client";
import { mockActivity, mockTenants } from "./mock-data";

const clone = <T>(value: T): T => structuredClone(value);

export class MockPlatformClient implements PlatformClient {
  private tenants = clone(mockTenants);
  private activity = clone(mockActivity);
  private sequence = 1;
  private readonly now = "2026-08-28T14:05:00.000Z";

  async getViewer() {
    return {
      role: "team-lead" as const,
      displayName: "Avery Morgan",
      teams: ["checkout", "payments", "catalog"],
      canCreateTenant: true,
      canEditTenant: true,
      canDeleteTenant: true,
      canViewAdvanced: true,
      canViewAudit: true,
      canViewPlatformHealth: true,
    };
  }

  async listTenants(request: ListTenantsRequest) {
    const needle = request.search?.trim().toLowerCase();
    const filtered = this.tenants.filter(
      (tenant) =>
        (!needle ||
          `${tenant.name} ${tenant.team} ${tenant.environment}`
            .toLowerCase()
            .includes(needle)) &&
        (!request.team || tenant.team === request.team) &&
        (!request.environment || tenant.environment === request.environment) &&
        (!request.phases?.length || request.phases.includes(tenant.phase)) &&
        (!request.resourceProfiles?.length ||
          request.resourceProfiles.includes(tenant.resourceProfile)) &&
        (!request.networkProfiles?.length ||
          request.networkProfiles.includes(tenant.networkProfile)) &&
        (!request.accessProfiles?.length ||
          request.accessProfiles.includes(tenant.accessProfile)),
    );
    filtered.sort(
      (a, b) =>
        String(a[request.sort.field]).localeCompare(
          String(b[request.sort.field]),
        ) * (request.sort.direction === "asc" ? 1 : -1),
    );
    const offset = Math.max(0, Number.parseInt(request.cursor ?? "0", 10) || 0);
    const items = filtered.slice(offset, offset + request.pageSize);
    return {
      items: clone(items),
      page: {
        total: filtered.length,
        pageSize: request.pageSize,
        nextCursor:
          offset + request.pageSize < filtered.length
            ? String(offset + request.pageSize)
            : undefined,
        previousCursor:
          offset > 0
            ? String(Math.max(0, offset - request.pageSize))
            : undefined,
      },
      facets: {
        teams: [...new Set(this.tenants.map((tenant) => tenant.team))].sort(),
        environments: [
          ...new Set(this.tenants.map((tenant) => tenant.environment)),
        ].sort(),
      },
    };
  }

  async getTenant(tenantId: string) {
    const tenant = this.tenants.find((item) => item.id === tenantId);
    if (!tenant) throw new Error("Tenant not found");
    return clone(tenant);
  }

  async createTenant(request: Parameters<PlatformClient["createTenant"]>[0]) {
    const intent = tenantIntentSchema.parse(request.intent);
    const id = `${intent.team}-${intent.environment}`;
    if (this.tenants.some((tenant) => tenant.id === id))
      throw new Error("A Tenant already exists for this team and environment");
    const tenant: TenantDetail = {
      ...intent,
      id,
      uid: `demo-tenant-${this.sequence++}`,
      name: id,
      phase: "Pending",
      ready: false,
      updatedAt: this.now,
      generation: 1,
      observedGeneration: 0,
      capabilities: [
        "NamespaceReady",
        "CapacityReady",
        "AccessReady",
        "NetworkReady",
        "Ready",
      ].map((type) => ({
        type: type as TenantDetail["capabilities"][number]["type"],
        state: "Unknown",
        reason: "Requested",
        explanation:
          "The mock platform accepted this request; no Kubernetes mutation occurred.",
        lastTransitionAt: this.now,
      })),
      managedCapabilities: [
        "Environment boundary",
        "Capacity guardrails",
        "Team access",
        "Connectivity policy",
      ],
    };
    this.tenants.unshift(tenant);
    this.record(id, "audit", "tenant.create.requested", "Tenant requested", "The demo accepted the validated Tenant intent.");
    this.record(id, "gitops", "gitops.change.proposed", "GitOps change proposed", "A simulated reviewable desired-state change was created.");
    this.record(id, "gitops", "gitops.change.awaiting_merge", "GitOps change awaiting merge", "The simulated change is waiting for approval.");
    return {
      accepted: true,
      tenant: clone(tenant),
      change: mockChange(
        id,
        "create",
        "The Tenant request is awaiting approval.",
      ),
    };
  }

  async updateTenant(request: Parameters<PlatformClient["updateTenant"]>[0]) {
    const tenant = this.tenants.find((item) => item.id === request.tenantId);
    if (!tenant) throw new Error("Tenant not found");
    if (tenant.generation !== request.expectedGeneration)
      throw new Error("Tenant changed; refresh before trying again");
    const validated = tenantIntentSchema.parse({
      team: tenant.team,
      environment: tenant.environment,
      resourceProfile: request.changes.resourceProfile ?? tenant.resourceProfile,
      networkProfile: request.changes.networkProfile ?? tenant.networkProfile,
      accessProfile: request.changes.accessProfile ?? tenant.accessProfile,
      deletionPolicy: request.changes.deletionPolicy ?? tenant.deletionPolicy,
    });
    Object.assign(tenant, validated, {
      generation: tenant.generation + 1,
      phase: "Provisioning",
      ready: false,
      updatedAt: this.now,
    });
    this.record(tenant.id, "audit", "tenant.update.requested", "Tenant change requested", "The demo accepted the mutable profile changes.");
    this.record(tenant.id, "gitops", "gitops.change.proposed", "GitOps change proposed", "A simulated profile change was proposed.");
    return {
      accepted: true,
      tenant: clone(tenant),
      change: mockChange(
        tenant.id,
        "update",
        "The profile change is awaiting approval.",
      ),
    };
  }
  async deleteTenant(request: Parameters<PlatformClient["deleteTenant"]>[0]) {
    const tenant = await this.getTenant(request.tenantId);
    if (
      request.policy === "delete" &&
      (request.exactInstanceApproval?.tenantUid !== tenant.uid ||
        request.exactInstanceApproval.confirmation !== tenant.name)
    )
      throw new Error(
        "Exact Tenant instance approval is required for destructive cleanup",
      );
    const stored = this.tenants.find((item) => item.id === tenant.id)!;
    stored.phase = "Terminating";
    stored.ready = false;
    stored.updatedAt = this.now;
    this.record(tenant.id, "audit", "tenant.delete.requested", "Tenant retirement requested", request.policy === "retain" ? "Managed infrastructure will remain." : "Destructive cleanup requires this exact-instance approval.");
    if (request.policy === "delete") this.record(tenant.id, "audit", "tenant.delete.approved", "Destructive deletion approved", "Approval matched the exact simulated Tenant UID and name.");
    return {
      accepted: true,
      change: mockChange(
        tenant.id,
        "delete",
        request.policy === "retain"
          ? "Tenant removal is awaiting approval; managed infrastructure will remain."
          : "Exact-instance approval recorded; desired-state removal is awaiting approval.",
      ),
    };
  }
  async listActivity(request: Parameters<PlatformClient["listActivity"]>[0]) {
    const filtered = request.tenantId
      ? this.activity.filter((item) => item.tenantId === request.tenantId)
      : this.activity;
    const offset = Number.parseInt(request.cursor ?? "0", 10) || 0;
    return {
      items: clone(filtered.slice(offset, offset + request.pageSize)),
      nextCursor:
        offset + request.pageSize < filtered.length
          ? String(offset + request.pageSize)
          : undefined,
    };
  }

  private record(tenantId: string, category: "audit" | "gitops" | "lifecycle", eventType: string, summary: string, detail: string) {
    this.activity.unshift({
      id: `demo-event-${this.sequence++}`,
      tenantId,
      tenantName: tenantId,
      category,
      eventType,
      summary,
      detail,
      occurredAt: this.now,
      actor: category === "audit" ? "Avery Morgan" : "GitOps observer",
      operationId: `demo-operation-${this.sequence}`,
      source: category === "audit" ? "platform-api" : "git-provider",
    });
  }
  async getProfiles() {
    return clone(profileCatalog);
  }
  async getPlatformHealth(): Promise<PlatformHealth> {
    return {
      status: "Impaired" as const,
      reconciliationSuccessPercent: 98.7,
      failuresLastHour: 4,
      ownershipConflicts: 1,
      mutationsLastHour: 38,
      queueDepth: 3,
      controllerAvailable: true,
      eventStoreAvailable: true,
      updatedAt: "2026-08-28T14:00:00.000Z",
    };
  }
}

export const platformClient: PlatformClient = new MockPlatformClient();

function mockChange(
  tenantId: string,
  operation: "create" | "update" | "delete",
  message: string,
) {
  return {
    id: `mock-${operation}-${tenantId}`,
    tenantId,
    operation,
    state: "awaiting-merge" as const,
    message,
    submittedAt: "2026-08-28T14:05:00.000Z",
  };
}
