package entity

import "errors"

var (
	// ErrNotFound is returned when a report does not exist or has expired.
	ErrNotFound = errors.New("report not found")
	// ErrInvalidReport is returned when the payload is not a HardCheck report.
	ErrInvalidReport = errors.New("invalid report")
)
