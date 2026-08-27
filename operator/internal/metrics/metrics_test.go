package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestCustomMetricLabelsAreBounded(t *testing.T) {
	tests := []struct {
		collector prometheus.Collector
		want      []string
	}{
		{reconcileFailures, []string{"component", "reason"}},
		{managedResourceMutations, []string{"operation", "resource_kind"}},
		{admissionRejections, []string{"reason"}},
	}
	for _, tt := range tests {
		ch := make(chan *prometheus.Desc, 1)
		tt.collector.Describe(ch)
		desc := <-ch
		got := desc.String()
		for _, label := range tt.want {
			if !containsLabel(got, label) {
				t.Fatalf("descriptor %s does not contain label %q", got, label)
			}
		}
		for _, prohibited := range []string{"tenant", "team", "namespace", "uid", "user", "email", "request_id", "trace_id", "resource_name"} {
			if containsLabel(got, prohibited) {
				t.Fatalf("descriptor %s contains prohibited label %q", got, prohibited)
			}
		}
	}
}

func containsLabel(desc, label string) bool {
	return len(desc) > 0 && stringContains(desc, "\""+label+"\"")
}

func stringContains(value, part string) bool {
	for i := 0; i+len(part) <= len(value); i++ {
		if value[i:i+len(part)] == part {
			return true
		}
	}
	return false
}
