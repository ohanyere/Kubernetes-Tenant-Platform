package identity

import "testing"

func TestTeamGroup(t *testing.T) {
	for team, want := range map[string]string{
		"payments":      "tenant-platform:team:payments",
		"platform":      "tenant-platform:team:platform",
		"checkout-team": "tenant-platform:team:checkout-team",
	} {
		if got := TeamGroup(team); got != want {
			t.Errorf("TeamGroup(%q) = %q, want %q", team, got, want)
		}
	}
}
