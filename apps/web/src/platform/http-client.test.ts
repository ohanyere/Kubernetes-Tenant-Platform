import { describe, expect, it, vi } from "vitest";
import { HttpPlatformClient } from "./http-client";

type FetchCall = (
  input: RequestInfo | URL,
  init?: RequestInit,
) => Promise<Response>;
const json = (body: unknown, status = 200) =>
  Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
describe("HttpPlatformClient", () => {
  it("sends list filtering and pagination to the API", async () => {
    const fetcher = vi.fn<FetchCall>(() =>
      json({
        items: [],
        page: { total: 0, pageSize: 10 },
        facets: { teams: [], environments: [] },
      }),
    );
    const client = new HttpPlatformClient(
      "https://platform.invalid/api/v1",
      fetcher,
    );
    await client.listTenants({
      search: "checkout",
      team: "checkout",
      phases: ["Ready"],
      pageSize: 10,
      sort: { field: "updatedAt", direction: "desc" },
    });
    expect(String(fetcher.mock.calls[0][0])).toContain("search=checkout");
    expect(String(fetcher.mock.calls[0][0])).toContain("phase=Ready");
  });
  it("uses explicit idempotency for create", async () => {
    const fetcher = vi.fn<FetchCall>(() =>
      json({ name: "checkout-development" }, 201),
    );
    const client = new HttpPlatformClient("/api/v1", fetcher);
    await client.createTenant({
      intent: {
        team: "checkout",
        environment: "development",
        resourceProfile: "small",
        networkProfile: "restricted",
        accessProfile: "standard",
        deletionPolicy: "retain",
      },
    });
    expect(
      new Headers(fetcher.mock.calls[0][1]?.headers).get("Idempotency-Key"),
    ).toBeTruthy();
  });
  it("sends optimistic generation and exact UID deletion intent", async () => {
    const fetcher = vi.fn<FetchCall>(() =>
      json({ accepted: true, message: "accepted" }, 202),
    );
    const client = new HttpPlatformClient("/api/v1", fetcher);
    await client.updateTenant({
      tenantId: "checkout-development",
      expectedGeneration: 7,
      changes: { resourceProfile: "large" },
    });
    expect(String(fetcher.mock.calls[0][1]?.body)).toContain(
      '"expectedGeneration":7',
    );
    expect(
      new Headers(fetcher.mock.calls[0][1]?.headers).get("Idempotency-Key"),
    ).toBeTruthy();
    await client.deleteTenant({
      tenantId: "checkout-development",
      expectedUid: "uid-1",
      policy: "delete",
      exactInstanceApproval: {
        tenantUid: "uid-1",
        confirmation: "checkout-development",
      },
    });
    expect(String(fetcher.mock.calls[1][1]?.body)).toContain(
      '"expectedUid":"uid-1"',
    );
    expect(
      new Headers(fetcher.mock.calls[1][1]?.headers).get("Idempotency-Key"),
    ).toBeTruthy();
  });
  it("exposes stable validation and unavailable errors", async () => {
    for (const status of [400, 503]) {
      const fetcher = vi.fn<FetchCall>(() =>
        json(
          {
            code:
              status === 400 ? "validation_error" : "dependency_unavailable",
            message: "safe",
            requestId: "req-1",
          },
          status,
        ),
      );
      const client = new HttpPlatformClient("/api/v1", fetcher);
      await expect(client.getTenant("x")).rejects.toMatchObject({
        status,
        requestId: "req-1",
      });
    }
  });
  it("sends bounded durable activity filters and cursor", async () => {
    const fetcher = vi.fn<FetchCall>(() =>
      json({ items: [], nextCursor: "next" }),
    );
    const client = new HttpPlatformClient("/api/v1", fetcher);
    await client.listActivity({
      team: "payments",
      environment: "staging",
      category: "lifecycle",
      eventType: "tenant.ready",
      cursor: "opaque",
      pageSize: 25,
    });
    const url = String(fetcher.mock.calls[0][0]);
    expect(url).toContain("team=payments");
    expect(url).toContain("category=lifecycle");
    expect(url).toContain("cursor=opaque");
  });
});
