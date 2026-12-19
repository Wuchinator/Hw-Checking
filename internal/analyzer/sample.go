package analyzer

import (
	_ "embed"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// sampleJSON is a made-up gaming PC with the typical problems:
// old Intel microcode, XMP off, both sticks in one channel, monitor at 60 Hz.
//
//go:embed sample.json
var sampleJSON []byte

// Sample returns the demo report shown on the landing page.
func Sample() entity.Report {
	r, _, err := entity.ParseReport(sampleJSON)
	if err != nil {
		panic("analyzer: embedded sample is invalid: " + err.Error())
	}
	return r
}
