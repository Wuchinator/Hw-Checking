package entity

import (
	"fmt"
	"strings"
)

// Severity orders findings by how urgent they are.
type Severity string

// Severities, from most to least urgent.
const (
	SeverityCritical Severity = "critical"
	SeverityGain     Severity = "gain"    // free performance, a setting away
	SeverityUpgrade  Severity = "upgrade" // cheap hardware fix
	SeverityTip      Severity = "tip"
)

// Severities lists all severities in display order.
var Severities = []Severity{SeverityCritical, SeverityGain, SeverityUpgrade, SeverityTip}

// Rank is the sort order (0 = most urgent).
func (s Severity) Rank() int {
	for i, v := range Severities {
		if v == s {
			return i
		}
	}
	return len(Severities)
}

// Label is the human-readable name shown in the UI.
func (s Severity) Label() string {
	switch s {
	case SeverityCritical:
		return "Критично"
	case SeverityGain:
		return "Бесплатный прирост"
	case SeverityUpgrade:
		return "Недорогой апгрейд"
	case SeverityTip:
		return "Совет"
	}
	return string(s)
}

// Penalty is how many points the finding takes from the score.
func (s Severity) Penalty() int {
	switch s {
	case SeverityCritical:
		return 25
	case SeverityGain:
		return 12
	case SeverityUpgrade:
		return 8
	case SeverityTip:
		return 3
	}
	return 0
}

// Finding is one detected problem with a fix.
// Text fields may mark UI names with backticks, e.g. `Параметры → Дисплей`.
type Finding struct {
	ID       string   `json:"id"`
	Severity Severity `json:"severity"`
	Title    string   `json:"title"`
	Impact   string   `json:"impact"`
	Why      string   `json:"why"`
	Steps    []string `json:"steps"`
	Vendor   string   `json:"vendor,omitempty"` // whose BIOS the steps are written for
	Article  string   `json:"article"`          // knowledge base slug
}

// Check is a passed check, shown as "all good".
type Check struct {
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

// Spec is one row of the hardware summary.
type Spec struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Analysis is the result of running all checks over a report.
type Analysis struct {
	Score    int              `json:"score"`
	Verdict  string           `json:"verdict"`
	Summary  string           `json:"summary"`
	Counts   map[Severity]int `json:"counts"`
	Findings []Finding        `json:"findings"`
	Passed   []Check          `json:"passed"`
	Notes    []string         `json:"notes"`
	Specs    []Spec           `json:"specs"`
	Laptop   bool             `json:"laptop"`
}

// Text renders the analysis as plain text, e.g. for a forum post.
func (a Analysis) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "HardCheck: %d/100 — %s\n%s\n\n", a.Score, a.Verdict, a.Summary)
	for _, f := range a.Findings {
		fmt.Fprintf(&b, "[%s] %s — %s\n", f.Severity.Label(), f.Title, f.Impact)
	}
	if len(a.Passed) > 0 {
		b.WriteString("\nВ порядке:\n")
		for _, c := range a.Passed {
			if c.Detail != "" {
				fmt.Fprintf(&b, "+ %s (%s)\n", c.Title, c.Detail)
			} else {
				fmt.Fprintf(&b, "+ %s\n", c.Title)
			}
		}
	}
	b.WriteString("\nХарактеристики:\n")
	for _, s := range a.Specs {
		fmt.Fprintf(&b, "%s: %s\n", s.Name, s.Value)
	}
	return strings.TrimRight(b.String(), "\n")
}
