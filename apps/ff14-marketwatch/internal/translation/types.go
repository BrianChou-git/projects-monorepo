package translation

import "database/sql"

// TranslationMap maps FFXIV item ID to a display name string.
type TranslationMap map[int]string

// SyncResult holds the outcome of a FetchAndSync operation.
type SyncResult struct {
	Updated   int
	MissingTC int
	MissingEN int
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
