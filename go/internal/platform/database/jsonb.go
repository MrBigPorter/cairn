package database

import "fmt"

// JSONB represents a PostgreSQL jsonb column value. It intentionally does not
// implement driver.Valuer: pgx encodes the underlying []byte as jsonb, while a
// Valuer returning a string would force a string encode path.
type JSONB []byte

// Scan implements sql.Scanner for jsonb values delivered as bytes or text.
// The scanned bytes are copied so callers do not alias driver buffers.
func (value *JSONB) Scan(src any) error {
	switch source := src.(type) {
	case nil:
		*value = nil
		return nil
	case []byte:
		cloned := make([]byte, len(source))
		copy(cloned, source)
		*value = JSONB(cloned)
		return nil
	case string:
		cloned := make([]byte, len(source))
		copy(cloned, source)
		*value = JSONB(cloned)
		return nil
	default:
		return fmt.Errorf("database: cannot scan %T into JSONB", src)
	}
}
