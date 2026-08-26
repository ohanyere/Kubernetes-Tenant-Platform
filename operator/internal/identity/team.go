package identity

const teamGroupPrefix = "tenant-platform:team:"

// TeamGroup maps an API-validated Tenant team to its Kubernetes Group subject.
func TeamGroup(team string) string {
	return teamGroupPrefix + team
}
