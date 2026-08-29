package problem

import (
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"testing"
)

func TestKubernetesErrorTranslation(t *testing.T) {
	tests := []struct {
		err    error
		code   string
		status int
	}{{apierrors.NewNotFound(schema.GroupResource{Group: "platform.example.io", Resource: "tenants"}, "x"), "not_found", 404}, {apierrors.NewConflict(schema.GroupResource{Resource: "tenants"}, "x", nil), "conflict", 409}, {apierrors.NewForbidden(schema.GroupResource{Resource: "tenants"}, "x", nil), "forbidden", 403}}
	for _, tt := range tests {
		got := Translate(tt.err)
		if got.Problem.Code != tt.code || got.Status != tt.status {
			t.Errorf("got %#v", got)
		}
	}
}
