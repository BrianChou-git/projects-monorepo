package shortcode

import (
	"strings"
	"testing"
)

func TestGenerate_Length(t *testing.T) {
	code, err := Generate()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(code) != codeLen {
		t.Errorf("expected length %d, got %d", codeLen, len(code))
	}
}

func TestGenerate_ValidChars(t *testing.T) {
	for range 100 {
		code, err := Generate()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, c := range code {
			if !strings.ContainsRune(charset, c) {
				t.Errorf("invalid character %q in code %q", c, code)
			}
		}
	}
}

func TestGenerate_Uniqueness(t *testing.T) {
	seen := make(map[string]bool)
	for range 1000 {
		code, err := Generate()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if seen[code] {
			t.Errorf("duplicate code generated: %q", code)
		}
		seen[code] = true
	}
}
