import type { PlatformHealth } from "@/domain/platform";

export const demoScenarios = ["mixed", "healthy", "gitops-degraded", "event-store-degraded", "ownership-conflict", "deletion"] as const;
export type DemoScenario = (typeof demoScenarios)[number];

export function demoHealth(scenario: DemoScenario): PlatformHealth {
  const degraded = scenario !== "healthy" && scenario !== "mixed";
  return {
    status: degraded ? "Impaired" : "Healthy",
    reconciliationSuccessPercent: degraded ? 91.4 : 99.4,
    failuresLastHour: degraded ? 5 : 1,
    ownershipConflicts: scenario === "ownership-conflict" ? 2 : 1,
    mutationsLastHour: 38,
    queueDepth: scenario === "gitops-degraded" ? 9 : 3,
    controllerAvailable: true,
    eventStoreAvailable: scenario !== "event-store-degraded",
    updatedAt: "2026-08-28T14:00:00.000Z",
  };
}

export function parseDemoScenario(value?: string): DemoScenario {
  return demoScenarios.includes(value as DemoScenario) ? value as DemoScenario : "mixed";
}
