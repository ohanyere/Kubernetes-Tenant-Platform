package pagination

import "testing"

func TestCursorRoundTripAndBinding(t *testing.T) {
	v := Encode(40, "query")
	n, err := Decode(v, "query")
	if err != nil || n != 40 {
		t.Fatalf("round trip = %d, %v", n, err)
	}
	if _, err = Decode(v, "another-query"); err == nil {
		t.Fatal("cursor must be bound to its query")
	}
	if _, err = Decode("%%%", "query"); err == nil {
		t.Fatal("malformed cursor must fail")
	}
}
