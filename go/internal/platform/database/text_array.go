package database

import (
	"errors"
	"fmt"
	"strings"
)

// TextArray represents a PostgreSQL text[] column value. It intentionally does
// not implement driver.Valuer: pgx encodes the underlying []string through the
// PostgreSQL array codec, while a Valuer returning text would change the
// encoding path.
type TextArray []string

var (
	errMalformedTextArray = errors.New("database: malformed text array")
	errNullTextArrayElem  = errors.New("database: text array NULL element is unsupported")
)

// Scan implements sql.Scanner for PostgreSQL text array text-format values.
// NULL elements are rejected because []string cannot preserve their nullness;
// api_keys.scopes forbids NULL elements by constraint.
func (array *TextArray) Scan(src any) error {
	var input string
	switch source := src.(type) {
	case nil:
		*array = nil
		return nil
	case string:
		input = source
	case []byte:
		input = string(source)
	default:
		return fmt.Errorf("database: cannot scan %T into TextArray", src)
	}
	parsed, err := parseTextArray(input)
	if err != nil {
		return err
	}
	*array = parsed
	return nil
}

func parseTextArray(input string) (TextArray, error) {
	i := skipArraySpaces(input, 0)
	if i >= len(input) || input[i] != '{' {
		return nil, errMalformedTextArray
	}
	i++
	i = skipArraySpaces(input, i)
	if i < len(input) && input[i] == '}' {
		i++
		if skipArraySpaces(input, i) != len(input) {
			return nil, errMalformedTextArray
		}
		return TextArray{}, nil
	}

	result := TextArray{}
	for {
		i = skipArraySpaces(input, i)
		if i >= len(input) || input[i] == ',' || input[i] == '}' {
			return nil, errMalformedTextArray
		}

		var (
			element string
			next    int
			err     error
		)
		if input[i] == '"' {
			element, next, err = parseQuotedArrayElement(input, i)
		} else {
			element, next, err = parseUnquotedArrayElement(input, i)
		}
		if err != nil {
			return nil, err
		}
		result = append(result, element)
		i = skipArraySpaces(input, next)
		if i >= len(input) {
			return nil, errMalformedTextArray
		}
		switch input[i] {
		case ',':
			i++
		case '}':
			i++
			if skipArraySpaces(input, i) != len(input) {
				return nil, errMalformedTextArray
			}
			return result, nil
		default:
			return nil, errMalformedTextArray
		}
	}
}

func parseQuotedArrayElement(input string, start int) (string, int, error) {
	var element []byte
	for i := start + 1; i < len(input); i++ {
		switch input[i] {
		case '\\':
			i++
			if i >= len(input) {
				return "", 0, errMalformedTextArray
			}
			element = append(element, input[i])
		case '"':
			return string(element), i + 1, nil
		default:
			element = append(element, input[i])
		}
	}
	return "", 0, errMalformedTextArray
}

func parseUnquotedArrayElement(input string, start int) (string, int, error) {
	var (
		element []byte
		pending []byte
		escaped bool
		i       = start
	)
	for ; i < len(input); i++ {
		switch c := input[i]; c {
		case ',', '}':
			if len(element) == 0 && !escaped {
				return "", 0, errMalformedTextArray
			}
			if !escaped && strings.EqualFold(string(element), "NULL") {
				return "", 0, errNullTextArrayElem
			}
			return string(element), i, nil
		case '\\':
			i++
			if i >= len(input) {
				return "", 0, errMalformedTextArray
			}
			element = append(element, pending...)
			pending = pending[:0]
			element = append(element, input[i])
			escaped = true
		case ' ', '\t', '\n', '\r', '\f', '\v':
			pending = append(pending, c)
		case '"', '{':
			return "", 0, errMalformedTextArray
		default:
			element = append(element, pending...)
			pending = pending[:0]
			element = append(element, c)
		}
	}
	return "", 0, errMalformedTextArray
}

func skipArraySpaces(input string, start int) int {
	for start < len(input) {
		switch input[start] {
		case ' ', '\t', '\n', '\r', '\f', '\v':
			start++
		default:
			return start
		}
	}
	return start
}
