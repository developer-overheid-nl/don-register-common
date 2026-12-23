package shortid

import (
	"strings"
	"testing"
)

func TestNewFormat(t *testing.T) {
	for range 1000 {
		id := New()
		if len(id) != Length {
			t.Fatalf("len(%q) = %d, want %d", id, len(id), Length)
		}

		for _, r := range id {
			if !strings.ContainsRune(alphabet, r) {
				t.Fatalf("%q bevat ongeldig teken %q", id, r)
			}
		}
	}
}

func TestNewIsUnique(t *testing.T) {
	seen := make(map[string]struct{}, 100000)
	for range 100000 {
		id := New()
		if _, dup := seen[id]; dup {
			t.Fatalf("dubbel ID %q", id)
		}

		seen[id] = struct{}{}
	}
}

func TestAlphabetHas64UniqueChars(t *testing.T) {
	if len(alphabet) != 64 {
		t.Fatalf("len(alphabet) = %d, want 64", len(alphabet))
	}

	seen := map[rune]bool{}
	for _, r := range alphabet {
		if seen[r] {
			t.Fatalf("dubbel teken %q", r)
		}

		seen[r] = true
	}
}
