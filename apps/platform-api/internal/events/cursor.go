package events

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

type cursor struct {
	Version     int    `json:"v"`
	Before      int64  `json:"b"`
	Fingerprint string `json:"f"`
}

func EncodeCursor(before int64, fingerprint string) string {
	if before == 0 {
		return ""
	}
	b, _ := json.Marshal(cursor{Version: 1, Before: before, Fingerprint: fingerprint})
	return base64.RawURLEncoding.EncodeToString(b)
}
func DecodeCursor(value, fingerprint string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return 0, fmt.Errorf("invalid cursor")
	}
	var c cursor
	if json.Unmarshal(b, &c) != nil || c.Version != 1 || c.Before < 1 || c.Fingerprint != fingerprint {
		return 0, fmt.Errorf("invalid cursor")
	}
	return c.Before, nil
}
