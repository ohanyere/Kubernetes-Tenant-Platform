package pagination

import (
	"encoding/base64"
	"encoding/json"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
)

type cursor struct {
	Version     int    `json:"v"`
	Offset      int    `json:"o"`
	Fingerprint string `json:"f"`
}

func Encode(offset int, fingerprint string) string {
	b, _ := json.Marshal(cursor{1, offset, fingerprint})
	return base64.RawURLEncoding.EncodeToString(b)
}
func Decode(value, fingerprint string) (int, error) {
	if value == "" {
		return 0, nil
	}
	b, e := base64.RawURLEncoding.DecodeString(value)
	if e != nil {
		return 0, problem.Validation("The pagination cursor is malformed.")
	}
	var c cursor
	if json.Unmarshal(b, &c) != nil || c.Version != 1 || c.Offset < 0 || c.Fingerprint != fingerprint {
		return 0, problem.Validation("The pagination cursor is invalid for this query.")
	}
	return c.Offset, nil
}
