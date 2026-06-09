package wiki

import (
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
)

// rowRe matches a table row produced by the GCSupplyDuty Lua module.
// Group 1: level number; Group 2: inner <td> HTML (may contain multiple items).
var rowRe = regexp.MustCompile(`(?s)<tr><td>(\d+)</td>(.*?)</tr>`)

// itemRe finds individual item entries within a row's inner HTML.
// Group 1: item ID (data-name attribute); Group 2: item name (.item-name a text).
var itemRe = regexp.MustCompile(`data-name="(\d+)"[^>]*data-type="item".*?class="item-name"><a[^>]*>([^<]+)</a>`)

// ParseJobPage parses the rendered HTML of one job's supply-list sub-page.
// job must be a valid job code constant (e.g. JobCRP).
//
// The HTML is produced by action=parse&prop=text on a sub-page like
// 筹备军需品列表/刻木匠. Each table row has level in the first <td> and one or
// more item spans with data-name (item ID) and .item-name a (Chinese name).
//
// Items that cannot be parsed (missing ID or name) are skipped with a warning.
// Returns an error if the overall success rate is below 80%.
func ParseJobPage(html string, job string) ([]Item, error) {
	if html == "" {
		return nil, errors.New("ParseJobPage: empty HTML")
	}

	rows := rowRe.FindAllStringSubmatch(html, -1)
	if len(rows) == 0 {
		return nil, fmt.Errorf("ParseJobPage job=%s: no table rows found", job)
	}

	var items []Item
	skipped := 0

	for _, row := range rows {
		levelStr := row[1]
		level, err := strconv.Atoi(levelStr)
		if err != nil || level <= 0 || level >= 100 {
			slog.Warn("wiki parser: invalid level, skipping row", "job", job, "level", levelStr)
			skipped++
			continue
		}

		rowHTML := row[2]
		matches := itemRe.FindAllStringSubmatch(rowHTML, -1)
		if len(matches) == 0 {
			slog.Warn("wiki parser: no items in row, skipping", "job", job, "level", level)
			skipped++
			continue
		}

		for _, m := range matches {
			itemID, err := strconv.Atoi(m[1])
			if err != nil || itemID <= 0 {
				slog.Warn("wiki parser: invalid item ID, skipping", "job", job, "level", level, "raw", m[1])
				skipped++
				continue
			}
			name := m[2]
			if name == "" {
				slog.Warn("wiki parser: empty item name, skipping", "job", job, "level", level, "itemID", itemID)
				skipped++
				continue
			}
			items = append(items, Item{
				ItemID:   itemID,
				NameZH:   name,
				Level:    level,
				Job:      job,
				Category: CategoryCrafted,
			})
		}
	}

	total := len(items) + skipped
	if total > 0 {
		successRate := float64(len(items)) / float64(total)
		if successRate < 0.80 {
			return nil, fmt.Errorf("ParseJobPage job=%s: success rate %.0f%% < 80%% (%d/%d items parsed)",
				job, successRate*100, len(items), total)
		}
	}

	return items, nil
}
