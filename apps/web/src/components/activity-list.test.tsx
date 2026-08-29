import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ActivityList } from "./activity-list";

describe("ActivityList", () => {
  it("renders empty durable history", () => {
    render(<ActivityList items={[]} />);
    expect(screen.getByText("No recent activity.")).toBeInTheDocument();
  });
  it("shows human presentation and authorized audit detail", () => {
    render(
      <ActivityList
        items={[
          {
            id: "evt-1",
            tenantId: "payments-staging",
            tenantName: "payments-staging",
            category: "audit",
            eventType: "tenant.update.requested",
            summary: "Tenant change requested",
            detail: "Resource profile changed from medium to large.",
            occurredAt: "2026-08-29T12:00:00Z",
            actor: "principal-123",
            actorId: "principal-123",
            requestId: "req-1",
            operationId: "op-1",
            source: "platform-api",
          },
        ]}
      />,
    );
    expect(screen.getByText("Tenant change requested")).toBeInTheDocument();
    expect(screen.getByText("Audit details")).toBeInTheDocument();
  });
});
