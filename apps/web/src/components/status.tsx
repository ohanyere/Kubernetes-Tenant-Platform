import type { CapabilityState, TenantPhase } from "@/domain/platform";
export function Status({
  value,
}: {
  value: TenantPhase | CapabilityState | "Healthy" | "Impaired";
}) {
  return (
    <span className={`status ${value.toLowerCase()}`}>
      {value === "True" ? "Ready" : value === "False" ? "Not ready" : value}
    </span>
  );
}
