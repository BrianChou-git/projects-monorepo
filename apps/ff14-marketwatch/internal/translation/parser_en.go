package translation

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// ENParser parses xivapi/ffxiv-datamining csv/en/Item.csv.
//
// Format:
//   row 1 — column names (find "Name" index here; ID column is "#")
//   row 2+ — data: col 0 = ID, col[nameIdx] = EN name
//
// Rows where Name == "" are placeholder rows; skip them.
type ENParser struct{}

func (ENParser) Parse(r io.Reader) (TranslationMap, error) {
	cr := csv.NewReader(r)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1

	// row 1: column names
	headers, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("en parser: read headers: %w", err)
	}
	nameIdx := -1
	for i, h := range headers {
		if h == "Name" {
			nameIdx = i
			break
		}
	}
	if nameIdx < 0 {
		return nil, fmt.Errorf("en parser: column 'Name' not found in header row")
	}

	result := make(TranslationMap)
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("en parser: read row: %w", err)
		}
		if len(row) == 0 {
			continue
		}

		idStr := row[0]
		id, err := strconv.Atoi(idStr)
		if err != nil {
			continue
		}
		if nameIdx >= len(row) {
			continue
		}
		name := row[nameIdx]
		if name == "" {
			continue
		}
		result[id] = name
	}
	return result, nil
}
