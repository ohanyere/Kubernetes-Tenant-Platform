import { describe, expect, it } from "vitest";
import { DemoPlatformClient } from "./client";

const listRequest = { pageSize: 5, sort: { field: "name" as const, direction: "asc" as const } };

describe("DemoPlatformClient", () => {
  it("provides realistic deterministic list, search, pagination, detail, activity and health", async () => {
    const client = new DemoPlatformClient("mixed");
    const first = await client.listTenants(listRequest);
    expect(first.page.total).toBeGreaterThanOrEqual(12);
    expect(first.items).toHaveLength(5);
    expect(first.page.nextCursor).toBe("5");
    const searched = await client.listTenants({ ...listRequest, search: "payments", pageSize: 20 });
    expect(searched.items.some((tenant) => tenant.id === "payments-production")).toBe(true);
    const detail = await client.getTenant("payments-production");
    expect(detail.capabilities.map((condition) => condition.type)).toEqual(
      expect.arrayContaining(["NamespaceReady", "CapacityReady", "AccessReady", "NetworkReady", "Ready"]),
    );
    expect((await client.listActivity({ pageSize: 50 })).items.map((event) => event.eventType)).toEqual(
      expect.arrayContaining(["tenant.create.requested", "gitops.change.proposed", "gitops.change.merged", "tenant.observed", "tenant.ready"]),
    );
    expect((await client.getPlatformHealth()).status).toBe("Healthy");
  });

  it("supports validated create and mutable profile update while preserving identity", async () => {
    const client = new DemoPlatformClient();
    const created = await client.createTenant({ intent: { team: "growth", environment: "production", resourceProfile: "small", networkProfile: "restricted", accessProfile: "read-only", deletionPolicy: "retain" } });
    expect(created.change.state).toBe("awaiting-merge");
    const updated = await client.updateTenant({ tenantId: created.tenant!.id, expectedGeneration: 1, changes: { resourceProfile: "large", networkProfile: "public-api" } });
    expect(updated.tenant).toMatchObject({ team: "growth", environment: "production", resourceProfile: "large", networkProfile: "public-api" });
    expect((await client.listActivity({ tenantId: created.tenant!.id, pageSize: 20 })).items.map((event) => event.eventType)).toEqual(expect.arrayContaining(["tenant.create.requested", "tenant.update.requested"]));
  });

  it("keeps destructive deletion exact-instance safe and makes retain effects truthful", async () => {
    const client = new DemoPlatformClient("deletion");
    const tenant = await client.getTenant("search-production");
    await expect(client.deleteTenant({ tenantId: tenant.id, expectedUid: tenant.uid, policy: "delete" })).rejects.toThrow("Exact Tenant instance approval");
    const destructive = await client.deleteTenant({ tenantId: tenant.id, expectedUid: tenant.uid, policy: "delete", exactInstanceApproval: { tenantUid: tenant.uid, confirmation: tenant.name } });
    expect(destructive.change.message).toContain("Exact-instance approval recorded");
    const retained = await client.deleteTenant({ tenantId: "orders-staging", expectedUid: "tenant-uid-108", policy: "retain" });
    expect(retained.change.message).toContain("managed infrastructure will remain");
  });

  it("renders dependency failure scenarios through the same health contract", async () => {
    expect((await new DemoPlatformClient("gitops-degraded").getPlatformHealth()).status).toBe("Impaired");
    expect((await new DemoPlatformClient("event-store-degraded").getPlatformHealth()).eventStoreAvailable).toBe(false);
  });
});
