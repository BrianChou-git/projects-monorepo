package handler

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

type cursorPayload struct {
	ID int64 `json:"id"`
}

func encodeCursor(id int64) string {
	b, _ := json.Marshal(cursorPayload{ID: id})
	return base64.URLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	b, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return 0, fmt.Errorf("invalid cursor: %w", err)
	}
	var p cursorPayload
	if err := json.Unmarshal(b, &p); err != nil {
		return 0, fmt.Errorf("invalid cursor: %w", err)
	}
	return p.ID, nil
}
