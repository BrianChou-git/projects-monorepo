package translation_test

import (
	"os"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
)

func TestTCParser_Parse(t *testing.T) {
	f, err := os.Open("testdata/sample_tc.csv")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer f.Close()

	p := translation.TCParser{}
	m, err := p.Parse(f)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// id=0 has empty Singular → should be filtered
	if _, ok := m[0]; ok {
		t.Error("expected id=0 (empty Singular) to be filtered out")
	}

	cases := []struct {
		id   int
		want string
	}{
		{1, "風之碎晶"},
		{4, "風之碎晶"},
		{5057, "鐵礦石"},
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

func TestTCParser_MissingNameColumn(t *testing.T) {
	const noNameCSV = "key,0,1\n#,Foo,Bar\nstr,str,str\n1,a,b\n"
	p := translation.TCParser{}
	_, err := p.Parse(stringReader(noNameCSV))
	if err == nil {
		t.Error("expected error when Name column is missing")
	}
}
