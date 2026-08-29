package desiredstate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strings"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
)

type Operation string

const (
	Create Operation = "create"
	Update Operation = "update"
	Delete Operation = "delete"
)

type Request struct {
	Operation         Operation
	TenantName        string
	Intent            *api.TenantIntent
	IdempotencyDigest string
	ExpectedRevision  string
}
type Writer interface {
	Propose(context.Context, Request) (api.TenantChange, error)
}

var segmentPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func TenantPath(root string, intent api.TenantIntent, name string) (string, error) {
	if strings.HasPrefix(root, "/") {
		return "", problem.Validation("The GitOps Tenant root is invalid.")
	}
	root = strings.Trim(root, "/")
	if root == "" || strings.Contains(root, "..") || strings.ContainsAny(root, "\\") {
		return "", problem.Validation("The GitOps Tenant root is invalid.")
	}
	for field, value := range map[string]string{"team": intent.Team, "environment": intent.Environment, "name": name} {
		if !segmentPattern.MatchString(value) {
			return "", problem.Validation(fmt.Sprintf("The Tenant %s cannot form a safe Git path.", field))
		}
	}
	p := path.Join(root, "environments", intent.Environment, intent.Team, name+".yaml")
	if strings.HasPrefix(p, "/") || strings.Contains(p, "../") {
		return "", problem.Validation("The Tenant path is unsafe.")
	}
	return p, nil
}
func RenderManifest(intent api.TenantIntent, name string) ([]byte, error) {
	if !segmentPattern.MatchString(name) || !segmentPattern.MatchString(intent.Team) || !segmentPattern.MatchString(intent.Environment) {
		return nil, problem.Validation("Tenant identity is invalid.")
	}
	values := []string{intent.ResourceProfile, intent.NetworkProfile, intent.AccessProfile, intent.DeletionPolicy}
	for _, v := range values {
		if !segmentPattern.MatchString(v) {
			return nil, problem.Validation("Tenant profile intent is invalid.")
		}
	}
	return []byte(fmt.Sprintf("apiVersion: platform.example.io/v1alpha1\nkind: Tenant\nmetadata:\n  name: %s\nspec:\n  owner:\n    team: %s\n  environment: %s\n  resourceProfile: %s\n  networkProfile: %s\n  accessProfile: %s\n  deletionPolicy: %s\n", name, intent.Team, intent.Environment, intent.ResourceProfile, intent.NetworkProfile, intent.AccessProfile, intent.DeletionPolicy)), nil
}
func Digest(key string, operation Operation, name string, intent *api.TenantIntent) string {
	sum := sha256.Sum256([]byte(key + "\x00" + string(operation) + "\x00" + name + "\x00" + fmt.Sprintf("%v", intent)))
	return hex.EncodeToString(sum[:])
}
func Branch(operation Operation, name, digest string) string {
	suffix := digest
	if len(suffix) > 16 {
		suffix = suffix[:16]
	}
	return fmt.Sprintf("tenant/%s/%s/%s", operation, name, suffix)
}
