package wiki_test

import (
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
)

// loadFixture reads the CRP HTML fixture from testdata/.
func loadFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/junbei_junxupin_crp.html")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return string(data)
}

// --- Fixture-driven tests (real CRP sub-page HTML) ---

// 1. ParseJobPage returns no error on real fixture.
func TestParseJobPage_NoError(t *testing.T) {
	html := loadFixture(t)
	_, err := wiki.ParseJobPage(html, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 2. Result contains >= 200 items for CRP (confirmed 225 from Step 0).
func TestParseJobPage_ItemCount(t *testing.T) {
	html := loadFixture(t)
	items, err := wiki.ParseJobPage(html, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) < 200 {
		t.Errorf("got %d items, want >= 200", len(items))
	}
}

// 3. All items have Job == JobCRP.
func TestParseJobPage_AllSameJob(t *testing.T) {
	html := loadFixture(t)
	items, err := wiki.ParseJobPage(html, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, it := range items {
		if it.Job != wiki.JobCRP {
			t.Errorf("item %d: Job=%q, want %q", it.ItemID, it.Job, wiki.JobCRP)
		}
	}
}

// 4. All ItemIDs > 0.
func TestParseJobPage_AllItemIDsPositive(t *testing.T) {
	html := loadFixture(t)
	items, err := wiki.ParseJobPage(html, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, it := range items {
		if it.ItemID <= 0 {
			t.Errorf("item %+v: ItemID <= 0", it)
		}
	}
}

// 5. All levels in [1, 100] (the game's current crafting level cap).
func TestParseJobPage_LevelsInRange(t *testing.T) {
	html := loadFixture(t)
	items, err := wiki.ParseJobPage(html, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, it := range items {
		if it.Level <= 0 || it.Level > 100 {
			t.Errorf("item %+v: Level %d out of range [1,100]", it, it.Level)
		}
	}
}

// 6. Spot-check known items from Step 0 discovery.
func TestParseJobPage_KnownItems(t *testing.T) {
	html := loadFixture(t)
	items, err := wiki.ParseJobPage(html, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byID := make(map[int]wiki.Item)
	for _, it := range items {
		byID[it.ItemID] = it
	}

	cases := []struct {
		id    int
		name  string
		level int
	}{
		{3742, "枫木木拖鞋", 1},
		{1891, "枫木短弓", 2},
		{1820, "兽骨渔枪", 3},
		{3763, "枫木木鞋", 4},
		{2456, "业余纺车", 5},
	}
	for _, tc := range cases {
		it, ok := byID[tc.id]
		if !ok {
			t.Errorf("item id=%d (%s) not found in results", tc.id, tc.name)
			continue
		}
		if it.NameZH != tc.name {
			t.Errorf("item id=%d: NameZH=%q, want %q", tc.id, it.NameZH, tc.name)
		}
		if it.Level != tc.level {
			t.Errorf("item id=%d: Level=%d, want %d", tc.id, it.Level, tc.level)
		}
		if it.Category != wiki.CategoryCrafted {
			t.Errorf("item id=%d: Category=%q, want %q", tc.id, it.Category, wiki.CategoryCrafted)
		}
	}
}

// 7. All NameZH are non-empty.
func TestParseJobPage_AllNamesNonEmpty(t *testing.T) {
	html := loadFixture(t)
	items, err := wiki.ParseJobPage(html, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, it := range items {
		if it.NameZH == "" {
			t.Errorf("item %+v: empty NameZH", it)
		}
	}
}

// --- Unit-level tests (small literal HTML, no fixture) ---

const singleItemHTML = `<table><tbody>
<tr><th>等级</th><th>物品列表</th></tr>
<tr><td>42</td><td><span class="item-link size-20 huiji-tt" data-name="9999" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:测试物品" title="物品:测试物品">测试物品</a></span></span></span></span></td><td>exp</td><td>scrip</td></tr>
</tbody></table>`

// 8. Single item template parses correctly.
func TestParseJobPage_SingleItem(t *testing.T) {
	items, err := wiki.ParseJobPage(singleItemHTML, wiki.JobBSM)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	it := items[0]
	if it.ItemID != 9999 {
		t.Errorf("ItemID=%d, want 9999", it.ItemID)
	}
	if it.NameZH != "测试物品" {
		t.Errorf("NameZH=%q, want 测试物品", it.NameZH)
	}
	if it.Level != 42 {
		t.Errorf("Level=%d, want 42", it.Level)
	}
	if it.Job != wiki.JobBSM {
		t.Errorf("Job=%q, want %q", it.Job, wiki.JobBSM)
	}
}

// 9. Multiple items in one row are each returned.
const multiItemRowHTML = `<table><tbody>
<tr><td>6</td><td>
  <span class="item-link" data-name="1996" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:枫木牧杖">枫木牧杖</a></span></span></span></span>
  <span class="item-link" data-name="1821" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:兽骨短枪">兽骨短枪</a></span></span></span></span>
</td><td>exp</td><td>scrip</td></tr>
</tbody></table>`

func TestParseJobPage_MultipleItemsInRow(t *testing.T) {
	items, err := wiki.ParseJobPage(multiItemRowHTML, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	if items[0].ItemID != 1996 || items[1].ItemID != 1821 {
		t.Errorf("unexpected items: %+v", items)
	}
}

// 10. Row with invalid item ID is skipped (no panic, other rows still parsed).
const badIDHTML = `<table><tbody>
<tr><td>1</td><td><span class="item-link" data-name="3742" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:枫木木拖鞋">枫木木拖鞋</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>2</td><td><span class="item-link" data-name="abc" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:坏物品">坏物品</a></span></span></span></span></td><td></td><td></td></tr>
</tbody></table>`

func TestParseJobPage_BadIDSkipped(t *testing.T) {
	items, err := wiki.ParseJobPage(badIDHTML, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// "abc" is not a valid item ID, so only the first valid item is returned.
	// The second row's <span data-name="abc"> won't match itemRe (which requires digits).
	if len(items) != 1 {
		t.Errorf("got %d items, want 1 (bad ID skipped)", len(items))
	}
	if items[0].ItemID != 3742 {
		t.Errorf("ItemID=%d, want 3742", items[0].ItemID)
	}
}

// 11. Empty HTML returns error.
func TestParseJobPage_EmptyHTML(t *testing.T) {
	_, err := wiki.ParseJobPage("", wiki.JobCRP)
	if err == nil {
		t.Error("expected error for empty HTML, got nil")
	}
}

// 12. HTML with no table rows returns error.
func TestParseJobPage_NoRows(t *testing.T) {
	_, err := wiki.ParseJobPage("<div>no table here</div>", wiki.JobCRP)
	if err == nil {
		t.Error("expected error for HTML with no rows, got nil")
	}
}

// 13. Unrecognised job code still parses rows correctly (job code is passed through).
func TestParseJobPage_UnknownJobPassedThrough(t *testing.T) {
	items, err := wiki.ParseJobPage(singleItemHTML, "UNKNOWN_JOB")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || items[0].Job != "UNKNOWN_JOB" {
		t.Errorf("unexpected items: %+v", items)
	}
}

// 14. Captured slog handler verifies warning logged for item ID zero (matches regex but invalid).
func TestParseJobPage_LogsWarningForBadID(t *testing.T) {
	// data-name="0" matches the digit regex but itemID 0 is invalid → logs "invalid item ID"
	// Include 9 valid rows so overall success rate stays above 80%.
	const htmlWithBadID = `<table><tbody>
<tr><td>1</td><td><span class="item-link" data-name="101" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品1">物品1</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>2</td><td><span class="item-link" data-name="102" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品2">物品2</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>3</td><td><span class="item-link" data-name="103" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品3">物品3</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>4</td><td><span class="item-link" data-name="104" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品4">物品4</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>5</td><td><span class="item-link" data-name="105" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品5">物品5</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>6</td><td><span class="item-link" data-name="106" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品6">物品6</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>7</td><td><span class="item-link" data-name="107" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品7">物品7</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>8</td><td><span class="item-link" data-name="108" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品8">物品8</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>9</td><td><span class="item-link" data-name="109" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:物品9">物品9</a></span></span></span></span></td><td></td><td></td></tr>
<tr><td>10</td><td><span class="item-link" data-name="0" data-type="item"><span class="link-block"><span class="item-baseinfo"><span class="item-name"><a href="/wiki/物品:零号物品">零号物品</a></span></span></span></span></td><td></td><td></td></tr>
</tbody></table>`

	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil))) })

	items, err := wiki.ParseJobPage(htmlWithBadID, wiki.JobCRP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 9 {
		t.Errorf("got %d items, want 9 (item with id=0 skipped)", len(items))
	}
	if !strings.Contains(buf.String(), "invalid item ID") {
		t.Errorf("expected warning about invalid item ID in logs, got: %q", buf.String())
	}
}

