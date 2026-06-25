package service

import (
	"database/sql"
	"testing"
)

func TestNullHelpers(t *testing.T) {
	t.Run("int32Null valid", func(t *testing.T) {
		n := int32Null(42)
		if !n.Valid || n.Int32 != 42 {
			t.Errorf("int32Null(42) = %v, want {42 true}", n)
		}
	})
	t.Run("int32Null zero is valid", func(t *testing.T) {
		n := int32Null(0)
		if !n.Valid || n.Int32 != 0 {
			t.Errorf("int32Null(0) = %v, want {0 true}", n)
		}
	})
	t.Run("stringNull non-empty", func(t *testing.T) {
		n := stringNull("hello")
		if !n.Valid || n.String != "hello" {
			t.Errorf("stringNull(hello) = %v, want {hello true}", n)
		}
	})
	t.Run("stringNull empty is null", func(t *testing.T) {
		n := stringNull("")
		if n.Valid {
			t.Errorf("stringNull('') should be invalid (null), got %v", n)
		}
	})
}

func TestNewScraperService(t *testing.T) {
	worlds := []string{"陸行鳥", "伊弗利特"}
	svc := NewScraperService(nil, nil, nil, nil, "tc-url", "en-url", worlds)
	if svc == nil {
		t.Fatal("expected non-nil ScraperService")
	}
	if svc.tcURL != "tc-url" {
		t.Errorf("tcURL = %q, want tc-url", svc.tcURL)
	}
	if len(svc.targetWorlds) != 2 {
		t.Fatalf("len(targetWorlds) = %d, want 2", len(svc.targetWorlds))
	}
	if svc.targetWorlds[0] != "陸行鳥" {
		t.Errorf("targetWorlds[0] = %q, want 陸行鳥", svc.targetWorlds[0])
	}
}

// Verify int32Null and stringNull return correct sql.Null* types.
func TestNullHelpers_types(t *testing.T) {
	var _ sql.NullInt32 = int32Null(1)
	var _ sql.NullString = stringNull("x")
}
