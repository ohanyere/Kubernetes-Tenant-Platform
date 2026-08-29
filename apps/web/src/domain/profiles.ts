import type { ProfileCatalog } from "./platform";
export const profileCatalog: ProfileCatalog = {
  resource: [
    {
      id: "small",
      title: "Small",
      summary: "For lightweight services and development workloads.",
      detail:
        "A conservative capacity envelope for low-throughput applications and early testing.",
      limitations: "Not intended for sustained high CPU or memory demand.",
      recommendedFor: "Development, prototypes, small workers",
    },
    {
      id: "medium",
      title: "Medium",
      summary: "For typical team-owned services.",
      detail:
        "Balanced capacity for staging and moderate production workloads.",
      limitations:
        "Large data or compute-heavy workloads may need the large profile.",
      recommendedFor: "Staging, APIs, ordinary production services",
    },
    {
      id: "large",
      title: "Large",
      summary: "For high-demand services with a larger capacity envelope.",
      detail:
        "The platform reserves a higher workload class while continuing to enforce limits.",
      limitations:
        "Use only when workload evidence supports the additional capacity.",
      recommendedFor: "High-throughput and memory-intensive services",
    },
  ],
  network: [
    {
      id: "restricted",
      title: "Restricted",
      summary: "Only namespace-local traffic and DNS are allowed.",
      detail:
        "The safest default isolates workloads from other environments and external destinations.",
      limitations: "External APIs and ingress are unavailable.",
      recommendedFor: "Development, jobs, isolated processors",
    },
    {
      id: "internal",
      title: "Internal",
      summary: "Allows approved communication inside the organization.",
      detail:
        "Workloads can participate in internal service traffic while remaining unavailable publicly.",
      limitations: "No public ingress is enabled.",
      recommendedFor: "Internal APIs and staging services",
    },
    {
      id: "public-api",
      title: "Public API",
      summary: "Supports approved public-facing API connectivity.",
      detail:
        "Connectivity policy accommodates externally reachable services through platform-managed paths.",
      limitations:
        "Selection does not itself provision DNS, certificates, or ingress.",
      recommendedFor: "Reviewed internet-facing APIs",
    },
  ],
  access: [
    {
      id: "read-only",
      title: "Read only",
      summary: "Team members can inspect workloads but cannot change them.",
      detail: "Useful for audit, support, and tightly controlled environments.",
      limitations:
        "Deployments and operational changes require another authorized path.",
      recommendedFor: "Production visibility and observers",
    },
    {
      id: "standard",
      title: "Standard",
      summary: "Team members can operate ordinary application workloads.",
      detail:
        "The default engineering access needed for routine deployments and troubleshooting.",
      limitations: "Sensitive platform-level operations remain restricted.",
      recommendedFor: "Most engineering teams",
    },
    {
      id: "elevated-operations",
      title: "Elevated operations",
      summary: "Adds controlled permissions for advanced workload operations.",
      detail:
        "Intended for teams with an established operational need beyond the standard profile.",
      limitations:
        "This is not cluster administration and should be selected deliberately.",
      recommendedFor: "Specialized operators and platform-adjacent teams",
    },
  ],
};
export function profileDefinition(kind: keyof ProfileCatalog, id: string) {
  return profileCatalog[kind].find((profile) => profile.id === id);
}
