// Package analyzer turns a hardware report into findings: what is wrong,
// what it costs and how to fix it. It is pure domain logic without I/O.
package analyzer

import (
	"regexp"
	"sort"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// Analyzer runs all checks over a report.
type Analyzer struct {
	now func() time.Time
}

// Option configures an Analyzer.
type Option func(*Analyzer)

// WithClock overrides the clock used when the report has no creation time.
func WithClock(now func() time.Time) Option { return func(a *Analyzer) { a.now = now } }

// New creates an Analyzer.
func New(opts ...Option) *Analyzer {
	a := &Analyzer{now: time.Now}
	for _, o := range opts {
		o(a)
	}
	return a
}

// check is a single rule. It reads the state and adds findings, passed checks or notes.
type check func(*state)

// checks run in this order; some rules look at findings of the earlier ones.
var checks = []check{
	checkMemory,
	checkGPUs,
	checkDisplayCable,
	checkDisplays,
	checkIntelMicrocode,
	checkAM5BIOS,
	checkBIOSAge,
	checkPowerPlan,
	checkHVCI,
	checkDisks,
	checkFreeSpace,
	checkWindows,
}

// Analyze runs every check and scores the report.
func (a *Analyzer) Analyze(r entity.Report) entity.Analysis {
	s := newState(r, a.referenceTime(r))
	for _, c := range checks {
		c(s)
	}
	return s.result()
}

// referenceTime is "now" for age-based checks: the moment the report was made,
// so that an old report keeps its original verdict.
func (a *Analyzer) referenceTime(r entity.Report) time.Time {
	if t, err := time.Parse("2006-01-02 15:04", r.Created); err == nil {
		return t
	}
	return a.now()
}

var (
	reVirtual = regexp.MustCompile(`(?i)remote display|virtual|parsec|spacedesk|citrix|vmware|virtualbox|hyper-v|dameware|meta |indirect display|\bidd\b`)
	reBasic   = regexp.MustCompile(`(?i)basic display|базовый видеоадаптер|basic render`)
	reDGPU    = regexp.MustCompile(`(?i)nvidia|geforce|quadro|rtx|gtx|radeon\s*(rx|pro|vii)|arc\(tm\)\s*[ab]\d|arc\s+[ab]\d{3}`)
	reIGPU    = regexp.MustCompile(`(?i)intel|radeon|amd`)
)

type platform int

const (
	platIntel platform = iota
	platAM4
	platAM5
)

// state is what checks share while one report is analyzed.
type state struct {
	r      entity.Report
	ref    time.Time
	laptop bool
	intel  bool
	amd    bool
	ddr5   bool
	plat   platform
	board  string // key in biosGuides, "oem" or "other"

	modules  []entity.MemoryModule
	gpus     []entity.GPU
	dgpus    []entity.GPU
	displays []entity.Display

	findings []entity.Finding
	passed   []entity.Check
	notes    []string
}

func newState(r entity.Report, ref time.Time) *state {
	s := &state{r: r, ref: ref, laptop: r.System.Laptop}
	cpu := r.CPU.Vendor + " " + r.CPU.Name
	s.intel = reIntel.MatchString(cpu)
	s.amd = reAMD.MatchString(cpu)

	for _, m := range r.RAM.Modules {
		if m.SizeGB > 0 {
			s.modules = append(s.modules, m)
		}
	}
	for _, m := range s.modules {
		if m.Type.Int() == 34 || m.Configured >= 4000 || PartSpeed(m.Part) >= 4800 {
			s.ddr5 = true
		}
	}
	switch {
	case s.intel:
		s.plat = platIntel
	case s.ddr5:
		s.plat = platAM5
	default:
		s.plat = platAM4
	}
	s.board = boardKey(r.Board.Vendor + " " + r.System.Vendor)

	for _, g := range r.GPUs {
		if g.Name != "" && !reVirtual.MatchString(g.Name) {
			s.gpus = append(s.gpus, g)
			if reDGPU.MatchString(g.Name) && !reBasic.MatchString(g.Name) {
				s.dgpus = append(s.dgpus, g)
			}
		}
	}
	for _, d := range r.Displays {
		if d.Adapter != "" && !reVirtual.MatchString(d.Adapter) && d.W > 0 {
			s.displays = append(s.displays, d)
		}
	}
	return s
}

var (
	reIntel = regexp.MustCompile(`(?i)intel`)
	reAMD   = regexp.MustCompile(`(?i)\bamd\b|authenticamd`)
)

func (s *state) add(f entity.Finding) { s.findings = append(s.findings, f) }
func (s *state) ok(title, detail string) {
	s.passed = append(s.passed, entity.Check{Title: title, Detail: detail})
}
func (s *state) note(text string)       { s.notes = append(s.notes, text) }
func (s *state) has(ids ...string) bool { return slicesContainsAny(s.findings, ids) }
func slicesContainsAny(fs []entity.Finding, ids []string) bool {
	for _, f := range fs {
		for _, id := range ids {
			if f.ID == id {
				return true
			}
		}
	}
	return false
}

func (s *state) result() entity.Analysis {
	sort.SliceStable(s.findings, func(i, j int) bool {
		return s.findings[i].Severity.Rank() < s.findings[j].Severity.Rank()
	})
	score := 100
	counts := make(map[entity.Severity]int, len(entity.Severities))
	for _, sev := range entity.Severities {
		counts[sev] = 0
	}
	for _, f := range s.findings {
		score -= f.Severity.Penalty()
		counts[f.Severity]++
	}
	score = max(5, min(100, score))

	return entity.Analysis{
		Score:    score,
		Verdict:  verdict(score),
		Summary:  s.summary(),
		Counts:   counts,
		Findings: nonNil(s.findings),
		Passed:   nonNil(s.passed),
		Notes:    nonNil(s.notes),
		Specs:    s.specs(),
		Laptop:   s.laptop,
	}
}

func verdict(score int) string {
	switch {
	case score >= 90:
		return "Отлично настроен"
	case score >= 70:
		return "Есть что подкрутить"
	case score >= 45:
		return "Теряет производительность"
	default:
		return "Работает далеко не на полную"
	}
}

// nonNil keeps JSON output stable: empty lists are [] rather than null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
