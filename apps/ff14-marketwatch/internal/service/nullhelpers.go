package service

import "database/sql"

func int32Null(v int32) sql.NullInt32 {
	return sql.NullInt32{Int32: v, Valid: true}
}

func stringNull(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
