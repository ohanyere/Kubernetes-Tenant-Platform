import { describe, expect, it } from "vitest";
import { tenantIntentSchema } from "./platform";
import { createTenantDefaults } from "@/components/create-tenant-form";
import { profileCatalog } from "./profiles";
describe("Tenant intent", () => {
  it("uses the CRD safe defaults", () => {
    expect(createTenantDefaults).toMatchObject({
      resourceProfile: "small",
      networkProfile: "restricted",
      accessProfile: "standard",
      deletionPolicy: "retain",
    });
  });
  it("rejects invalid environment names", () => {
    const result = tenantIntentSchema.safeParse({
      ...createTenantDefaults,
      team: "checkout",
      environment: "Staging Environment",
    });
    expect(result.success).toBe(false);
  });
  it("documents every profile", () => {
    expect(
      [
        ...profileCatalog.resource,
        ...profileCatalog.network,
        ...profileCatalog.access,
      ].every((profile) => profile.summary && profile.limitations),
    ).toBe(true);
  });
});
