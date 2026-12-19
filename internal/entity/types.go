package entity

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Num is a tolerant JSON number. Windows PowerShell 5.1 is not always consistent
// about numbers, so Num accepts numbers, numeric strings and null.
// Zero means "unknown" for hardware fields.
type Num float64

// UnmarshalJSON implements json.Unmarshaler.
func (n *Num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		*n = 0 // garbage in one field must not reject the whole report
		return nil
	}
	*n = Num(f)
	return nil
}

// Int rounds the number to the nearest int.
func (n Num) Int() int { return int(math.Round(float64(n))) }

// Float returns the number as float64.
func (n Num) Float() float64 { return float64(n) }

// Known reports whether the value is set (non-zero).
func (n Num) Known() bool { return n != 0 }

// Text is a tolerant JSON string: it also accepts numbers and booleans
// (for example disk MediaType can come as "SSD" or as 4).
type Text string

// UnmarshalJSON implements json.Unmarshaler.
func (t *Text) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	switch {
	case len(b) == 0 || string(b) == "null":
		*t = ""
	case b[0] == '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*t = Text(s)
	default:
		*t = Text(b)
	}
	return nil
}

// String implements fmt.Stringer.
func (t Text) String() string { return string(t) }

// List is a JSON array that also accepts a single object. ConvertTo-Json in
// PowerShell 5.1 collapses one-element arrays into objects in some cases.
type List[T any] []T

// UnmarshalJSON implements json.Unmarshaler.
func (l *List[T]) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*l = nil
		return nil
	}
	if b[0] == '[' {
		var items []T
		if err := json.Unmarshal(b, &items); err != nil {
			return err
		}
		*l = items
		return nil
	}
	var one T
	if err := json.Unmarshal(b, &one); err != nil {
		return err
	}
	*l = List[T]{one}
	return nil
}
