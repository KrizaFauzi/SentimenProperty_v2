package dataset

import "testing"

func TestStorageKey(t *testing.T) {
	if got := StorageKey("abc"); got != "abc.csv" {
		t.Fatalf("StorageKey = %q, want abc.csv", got)
	}
}
