package translation

import "io"

// Parser parses a datamining CSV and returns a map of itemID → display name.
type Parser interface {
	Parse(r io.Reader) (TranslationMap, error)
}
