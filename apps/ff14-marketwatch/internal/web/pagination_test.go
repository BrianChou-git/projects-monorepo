package web

import (
	"testing"
)

func TestBuildPageWindow_noPages(t *testing.T) {
	if got := buildPageWindow(1, 0); got != nil {
		t.Errorf("total=0: expected nil, got %v", got)
	}
	if got := buildPageWindow(1, 1); got != nil {
		t.Errorf("total=1: expected nil, got %v", got)
	}
}

func TestBuildPageWindow_fewPages(t *testing.T) {
	// total=3, current=2 → should show all 3, no ellipsis
	links := buildPageWindow(2, 3)
	if len(links) != 3 {
		t.Fatalf("total=3 current=2: expected 3 links, got %d: %v", len(links), links)
	}
	for _, l := range links {
		if l.IsEllipsis {
			t.Errorf("unexpected ellipsis for total=3")
		}
	}
	if !links[1].IsCurrent {
		t.Errorf("expected page 2 to be current")
	}
}

func TestBuildPageWindow_manyPages_middle(t *testing.T) {
	// current=7, total=40 → expect: 1 … 5 6 7 8 9 … 40
	links := buildPageWindow(7, 40)

	// First link: page 1
	if links[0].Page != 1 || links[0].IsCurrent {
		t.Errorf("first link should be page 1, got %+v", links[0])
	}
	// Second link: ellipsis
	if !links[1].IsEllipsis {
		t.Errorf("expected ellipsis after page 1, got %+v", links[1])
	}
	// Middle: pages 5..9
	midPages := []int{}
	for _, l := range links {
		if !l.IsEllipsis {
			midPages = append(midPages, l.Page)
		}
	}
	wantPages := []int{1, 5, 6, 7, 8, 9, 40}
	if len(midPages) != len(wantPages) {
		t.Fatalf("page numbers mismatch: got %v, want %v", midPages, wantPages)
	}
	for i, p := range midPages {
		if p != wantPages[i] {
			t.Errorf("index %d: got page %d, want %d", i, p, wantPages[i])
		}
	}
	// current=7 is marked
	found := false
	for _, l := range links {
		if l.Page == 7 && l.IsCurrent {
			found = true
		}
	}
	if !found {
		t.Error("page 7 should be marked current")
	}
}

func TestBuildPageWindow_manyPages_nearStart(t *testing.T) {
	// current=2, total=40 → 1 2 3 4 … 40 (no leading ellipsis)
	links := buildPageWindow(2, 40)
	if links[0].IsEllipsis {
		t.Error("should not have leading ellipsis when current=2")
	}
	if links[1].IsEllipsis {
		t.Error("should not have ellipsis at index 1 when current=2")
	}
	// last visible before tail ellipsis should be page 4
	pages := []int{}
	for _, l := range links {
		if !l.IsEllipsis {
			pages = append(pages, l.Page)
		}
	}
	wantPages := []int{1, 2, 3, 4, 40}
	if len(pages) != len(wantPages) {
		t.Fatalf("pages mismatch: got %v, want %v", pages, wantPages)
	}
}

func TestBuildPageWindow_manyPages_nearEnd(t *testing.T) {
	// current=39, total=40 → 1 … 37 38 39 40
	links := buildPageWindow(39, 40)
	pages := []int{}
	for _, l := range links {
		if !l.IsEllipsis {
			pages = append(pages, l.Page)
		}
	}
	wantPages := []int{1, 37, 38, 39, 40}
	if len(pages) != len(wantPages) {
		t.Fatalf("pages mismatch: got %v, want %v", pages, wantPages)
	}
	// No trailing ellipsis
	last := links[len(links)-1]
	if last.IsEllipsis {
		t.Error("should not have trailing ellipsis when current=39, total=40")
	}
}

func TestBuildPageWindow_clampsCurrent(t *testing.T) {
	links := buildPageWindow(-5, 10)
	if links[0].Page != 1 || !links[0].IsCurrent {
		t.Errorf("current<1 should clamp to 1, first link: %+v", links[0])
	}
	links2 := buildPageWindow(99, 10)
	last := links2[len(links2)-1]
	if last.Page != 10 || !last.IsCurrent {
		t.Errorf("current>total should clamp to total, last link: %+v", last)
	}
}
