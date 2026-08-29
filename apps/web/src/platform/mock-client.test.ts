import { describe, expect, it } from "vitest";
import { MockPlatformClient } from "./mock-client";
describe("MockPlatformClient", () => {
  it("filters and searches before server-style pagination", async () => {
    const client = new MockPlatformClient();
    const page = await client.listTenants({
      search: "production",
      pageSize: 2,
      sort: { field: "name", direction: "asc" },
    });
    expect(page.items).toHaveLength(2);
    expect(page.page.total).toBeGreaterThan(2);
    expect(page.page.nextCursor).toBe("2");
  });
  it("renders deterministic degraded readiness explanations", async () => {
    const tenant = await new MockPlatformClient().getTenant(
      "payments-production",
    );
    expect(tenant.phase).toBe("Degraded");
    expect(
      tenant.capabilities.find((item) => item.state === "False")?.explanation,
    ).toContain("left unchanged");
  });
  it("updates mutable intent with optimistic generation", async () => {
    const client = new MockPlatformClient();
    const original = await client.getTenant("checkout-development");
    const changed = await client.updateTenant({
      tenantId: original.id,
      expectedGeneration: original.generation,
      changes: { resourceProfile: "medium" },
    });
    expect(changed.tenant?.resourceProfile).toBe("medium");
    expect(changed.tenant?.phase).toBe("Provisioning");
    expect(changed.change.state).toBe("awaiting-merge");
  });
  it("requires exact-instance approval for destructive cleanup", async () => {
    const client = new MockPlatformClient();
    await expect(
      client.deleteTenant({
        tenantId: "payments-production",
        expectedUid: "tenant-uid-102",
        policy: "delete",
      }),
    ).rejects.toThrow("Exact Tenant instance");
    await expect(
      client.deleteTenant({
        tenantId: "payments-production",
        expectedUid: "tenant-uid-102",
        policy: "delete",
        exactInstanceApproval: {
          tenantUid: "tenant-uid-102",
          confirmation: "payments-production",
        },
      }),
    ).resolves.toMatchObject({ accepted: true });
  });
  it("returns pagination metadata rather than all records", async () => {
    const response = await new MockPlatformClient().listTenants({
      pageSize: 5,
      sort: { field: "updatedAt", direction: "desc" },
    });
    expect(response.items).toHaveLength(5);
    expect(response.page).toMatchObject({
      total: 12,
      pageSize: 5,
      nextCursor: "5",
    });
  });
});
