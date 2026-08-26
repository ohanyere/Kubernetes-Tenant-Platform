// Command validate-tenant-api checks the generated Tenant CRD contract.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"

	extensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/yaml"
)

const crdPath = "config/crd/bases/platform.example.io_tenants.yaml"

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "Tenant API validation error: "+format+"\n", args...)
	os.Exit(1)
}

func require(ok bool, format string, args ...any) {
	if !ok {
		fail(format, args...)
	}
}

func property(schema *extensionsv1.JSONSchemaProps, name string) extensionsv1.JSONSchemaProps {
	value, ok := schema.Properties[name]
	require(ok, "schema property %q is missing", name)
	return value
}

func hasValidation(schema extensionsv1.JSONSchemaProps, rule string) bool {
	for _, validation := range schema.XValidations {
		if validation.Rule == rule {
			return true
		}
	}
	return false
}

func stringDefault(schema extensionsv1.JSONSchemaProps) string {
	if schema.Default == nil {
		return ""
	}
	var value string
	require(json.Unmarshal(schema.Default.Raw, &value) == nil, "default contains non-string value")
	return value
}

func enumStrings(schema extensionsv1.JSONSchemaProps) []string {
	values := make([]string, 0, len(schema.Enum))
	for _, value := range schema.Enum {
		var stringValue string
		require(json.Unmarshal(value.Raw, &stringValue) == nil, "enum contains non-string value")
		values = append(values, stringValue)
	}
	return values
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func main() {
	data, err := os.ReadFile(crdPath)
	if err != nil {
		fail("read %s: %v", crdPath, err)
	}

	crd := extensionsv1.CustomResourceDefinition{}
	if err := yaml.Unmarshal(data, &crd); err != nil {
		fail("decode %s: %v", crdPath, err)
	}

	require(crd.Spec.Group == "platform.example.io", "group = %q", crd.Spec.Group)
	require(crd.Spec.Names.Kind == "Tenant", "kind = %q", crd.Spec.Names.Kind)
	require(crd.Spec.Names.Plural == "tenants", "plural = %q", crd.Spec.Names.Plural)
	require(crd.Spec.Names.Singular == "tenant", "singular = %q", crd.Spec.Names.Singular)
	require(contains(crd.Spec.Names.ShortNames, "tnt"), "shortNames does not contain tnt")
	require(crd.Spec.Scope == extensionsv1.ClusterScoped, "scope = %q", crd.Spec.Scope)
	require(len(crd.Spec.Versions) == 1, "expected exactly one API version, got %d", len(crd.Spec.Versions))

	version := crd.Spec.Versions[0]
	require(version.Name == "v1alpha1" && version.Served && version.Storage,
		"version contract is name=%q served=%t storage=%t", version.Name, version.Served, version.Storage)
	require(version.Subresources != nil && version.Subresources.Status != nil, "status subresource is missing")
	require(version.Schema != nil && version.Schema.OpenAPIV3Schema != nil, "OpenAPI schema is missing")

	columnPaths := map[string]string{
		"Team": ".spec.owner.team", "Environment": ".spec.environment",
		"Profile": ".spec.resourceProfile", "Phase": ".status.phase",
		"Namespace": ".status.namespace", "Age": ".metadata.creationTimestamp",
	}
	for _, column := range version.AdditionalPrinterColumns {
		if path, ok := columnPaths[column.Name]; ok {
			require(column.JSONPath == path, "column %s path = %q", column.Name, column.JSONPath)
			delete(columnPaths, column.Name)
		}
	}
	require(len(columnPaths) == 0, "printer columns are missing: %v", columnPaths)

	root := version.Schema.OpenAPIV3Schema
	spec := property(root, "spec")
	require(contains(spec.Required, "owner") && contains(spec.Required, "environment"),
		"spec required fields = %v", spec.Required)
	owner := property(&spec, "owner")
	require(contains(owner.Required, "team"), "owner.team is not required")
	team := property(&owner, "team")
	require(team.MinLength != nil && *team.MinLength == 1, "owner.team minLength is not 1")
	require(team.MaxLength != nil && *team.MaxLength == 63, "owner.team maxLength is not 63")
	require(team.Pattern == `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`, "owner.team pattern = %q", team.Pattern)
	require(hasValidation(team, "self == oldSelf"), "owner.team immutability rule is missing")

	environment := property(&spec, "environment")
	require(reflect.DeepEqual(enumStrings(environment), []string{"development", "staging", "production"}),
		"environment enum = %v", enumStrings(environment))
	require(hasValidation(environment, "self == oldSelf"), "environment immutability rule is missing")

	profiles := []struct {
		name         string
		values       []string
		defaultValue string
	}{
		{"resourceProfile", []string{"small", "medium", "large"}, "small"},
		{"networkProfile", []string{"restricted", "internal", "public-api"}, "restricted"},
		{"accessProfile", []string{"standard", "read-only", "elevated-operations"}, "standard"},
	}
	for _, profile := range profiles {
		schema := property(&spec, profile.name)
		require(reflect.DeepEqual(enumStrings(schema), profile.values), "%s enum = %v", profile.name, enumStrings(schema))
		require(stringDefault(schema) == profile.defaultValue, "%s default = %q", profile.name, stringDefault(schema))
	}

	status := property(root, "status")
	for _, name := range []string{"observedGeneration", "phase", "namespace", "conditions"} {
		property(&status, name)
	}
	phase := property(&status, "phase")
	require(reflect.DeepEqual(enumStrings(phase), []string{"Pending", "Provisioning", "Ready", "Degraded", "Terminating"}),
		"phase enum = %v", enumStrings(phase))
	conditions := property(&status, "conditions")
	require(conditions.XListType != nil && *conditions.XListType == "map", "conditions list type is not map")
	require(reflect.DeepEqual(conditions.XListMapKeys, []string{"type"}), "conditions list-map keys = %v", conditions.XListMapKeys)

	fmt.Println("Tenant CRD schema validation passed.")
}
