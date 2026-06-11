package translation

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// TCParser parses thewakingsands/ffxiv-datamining-tc Item.csv.
//
// Format:
//   row 1 — position index (skip)
//   row 2 — column names (find "Name" index here)
//   row 3 — types (skip)
//   row 4+ — data: col 0 = ID, col[nameIdx] = TC name
//
// Rows where the "Singular" column is empty are placeholder rows; skip them.
type TCParser struct{}

func (TCParser) Parse(r io.Reader) (TranslationMap, error) {
	cr := csv.NewReader(r)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1

	// skip row 1 (position index)
	if _, err := cr.Read(); err != nil {
		return nil, fmt.Errorf("tc parser: read row1: %w", err)
	}

	// row 2: column names — find "Name" and "Singular" indices
	headers, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("tc parser: read headers: %w", err)
	}
	nameIdx := -1
	singularIdx := -1
	for i, h := range headers {
		switch h {
		case "Name":
			nameIdx = i
		case "Singular":
			singularIdx = i
		}
	}
	if nameIdx < 0 {
		return nil, fmt.Errorf("tc parser: column 'Name' not found in header row")
	}

	// skip row 3 (types)
	if _, err := cr.Read(); err != nil {
		return nil, fmt.Errorf("tc parser: read types row: %w", err)
	}

	result := make(TranslationMap)
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("tc parser: read row: %w", err)
		}
		if len(row) == 0 {
			continue
		}

		// skip empty placeholder rows (Singular == "")
		if singularIdx >= 0 && singularIdx < len(row) && row[singularIdx] == "" {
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
