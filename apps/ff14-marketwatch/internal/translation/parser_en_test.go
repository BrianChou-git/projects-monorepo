package translation_test

import (
	"os"
	"strings"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
)

func stringReader(s string) *strings.Reader {
	return strings.NewReader(s)
}

func TestENParser_Parse(t *testing.T) {
	f, err := os.Open("testdata/sample_en.csv")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer f.Close()

	p := translation.ENParser{}
	m, err := p.Parse(f)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// id=0 has empty Name → should be filtered
	if _, ok := m[0]; ok {
		t.Error("expected id=0 (empty Name) to be filtered out")
	}

	cases := []struct {
		id   int
		want string
	}{
		{1, "Wind Shard"},
		{4, "Wind Shard"},
		{5057, "Iron Ore"},
	}
	for _, c := range cases {
		got, ok := m[c.id]
		if !ok {
			t.Errorf("id=%d: not found in map", c.id)
			continue
		}
		if got != c.want {
			t.Errorf("id=%d: got %q, want %q", c.id, got, c.want)
		}
	}

	if len(m) != 3 {
		t.Errorf("expected 3 entries, got %d", len(m))
	}
}

func TestENParser_MissingNameColumn(t *testing.T) {
	const noNameCSV = "#,Foo,Bar\n1,a,b\n"
	p := translation.ENParser{}
	_, err := p.Parse(stringReader(noNameCSV))
	if err == nil {
		t.Error("expected error when Name column is missing")
	}
}
