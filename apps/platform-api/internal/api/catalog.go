package api

func profileCatalog() ProfileCatalog {
	return ProfileCatalog{
		Resource: []ProfileDefinition{
			{ID: "small", Title: "Small", Summary: "Focused capacity for light workloads.", Detail: "2 requested CPU, 4 GiB requested memory, and 20 Pods.", Limitations: "Not intended for sustained high-throughput services.", RecommendedFor: "Development services and small workers."},
			{ID: "medium", Title: "Medium", Summary: "Balanced capacity for most services.", Detail: "8 requested CPU, 16 GiB requested memory, and 75 Pods.", Limitations: "Large data or compute workloads may need the large profile.", RecommendedFor: "Typical staging and production services."},
			{ID: "large", Title: "Large", Summary: "Higher bounded capacity for demanding services.", Detail: "24 requested CPU, 48 GiB requested memory, and 200 Pods.", Limitations: "Subject to platform capacity review.", RecommendedFor: "Established high-throughput workloads."},
		},
		Network: []ProfileDefinition{
			{ID: "restricted", Title: "Restricted", Summary: "No profile-added ingress or egress.", Detail: "Fail-closed connectivity baseline.", Limitations: "Workloads cannot communicate until platform policy permits it.", RecommendedFor: "Sensitive and isolated workloads."},
			{ID: "internal", Title: "Internal", Summary: "Connectivity within the same team and environment.", Detail: "Allows governed peer traffic in the matching organizational boundary.", Limitations: "No public ingress.", RecommendedFor: "Internal services."},
			{ID: "public-api", Title: "Public API", Summary: "Internal connectivity plus approved ingress.", Detail: "Allows traffic from platform-labelled ingress namespaces.", Limitations: "Does not itself provision DNS, certificates, or load balancers.", RecommendedFor: "Externally reachable APIs."},
		},
		Access: []ProfileDefinition{
			{ID: "read-only", Title: "Read only", Summary: "Inspect workloads without mutation.", Detail: "Read access to common workload resources and logs.", Limitations: "No workload changes.", RecommendedFor: "Observers and support teams."},
			{ID: "standard", Title: "Standard", Summary: "Routine workload operations.", Detail: "Manage standard application resources without RBAC administration.", Limitations: "No exec or Kubernetes permission management.", RecommendedFor: "Most engineering teams."},
			{ID: "elevated-operations", Title: "Elevated operations", Summary: "Standard access with bounded operational actions.", Detail: "Adds Pod exec and workload scale operations.", Limitations: "Still excludes Secrets and RBAC administration.", RecommendedFor: "Approved production operators."},
		},
	}
}
