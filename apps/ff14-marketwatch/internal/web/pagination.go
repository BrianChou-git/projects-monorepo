package web

// PageLink represents one entry in a pagination bar.
type PageLink struct {
	Page       int
	IsCurrent  bool
	IsEllipsis bool
}

// buildPageWindow returns a compact list of page links for a numbered
// pagination bar. The window includes: always first and last page, current±2,
// with ellipsis entries where there are gaps of more than 1.
//
// Returns nil when total <= 1 (no pagination needed).
func buildPageWindow(current, total int) []PageLink {
	if total <= 1 {
		return nil
	}
	if current < 1 {
		current = 1
	}
	if current > total {
		current = total
	}

	// Collect the set of page numbers to show (as a sorted slice).
	inWindow := make(map[int]bool)
	inWindow[1] = true
	inWindow[total] = true
	for d := -2; d <= 2; d++ {
		p := current + d
		if p >= 1 && p <= total {
			inWindow[p] = true
		}
	}

	// Build sorted unique list.
	pages := make([]int, 0, len(inWindow))
	for p := 1; p <= total; p++ {
		if inWindow[p] {
			pages = append(pages, p)
		}
	}

	links := make([]PageLink, 0, len(pages)*2)
	for i, p := range pages {
		if i > 0 && p > pages[i-1]+1 {
			links = append(links, PageLink{IsEllipsis: true})
		}
		links = append(links, PageLink{Page: p, IsCurrent: p == current})
	}
	return links
}
