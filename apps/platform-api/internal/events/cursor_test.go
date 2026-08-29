package events

import "testing"

func TestCursorIsOpaqueAndQueryBound(t *testing.T) {
	cursor := EncodeCursor(42, "filter-a")
	if cursor == "" || cursor == "42" {
		t.Fatal("cursor is not opaque")
	}
	before, err := DecodeCursor(cursor, "filter-a")
	if err != nil || before != 42 {
		t.Fatalf("before=%d err=%v", before, err)
	}
	for _, test := range []struct{ value, fingerprint string }{{"malformed", "filter-a"}, {cursor, "filter-b"}} {
		if _, err = DecodeCursor(test.value, test.fingerprint); err == nil {
			t.Fatalf("invalid cursor accepted: %#v", test)
		}
	}
	if value, err := DecodeCursor("", "filter-a"); err != nil || value != 0 {
		t.Fatalf("empty cursor=%d %v", value, err)
	}
}
