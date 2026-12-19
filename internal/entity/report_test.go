package entity

import (
	"errors"
	"testing"
)

func TestParseReportTolerant(t *testing.T) {
	payload := "\xEF\xBB\xBFnoise before {" +
		`"cpu":{"name":"Intel(R) Core(TM) i5-12400F","cores":"6"},` +
		`"ram":{"modules":{"sizeGB":16,"speed":3200,"configured":null}},` +
		`"disks":[{"name":"WDC","media":3,"bus":"SATA","health":0,"wear":null,"temp":41}],` +
		`"gpus":null}` + " trailing text"

	r, compact, err := ParseReport([]byte(payload))
	if err != nil {
		t.Fatalf("ParseReport: %v", err)
	}
	if r.CPU.Cores.Int() != 6 {
		t.Errorf("cores from string: got %v", r.CPU.Cores)
	}
	if len(r.RAM.Modules) != 1 || r.RAM.Modules[0].SizeGB != 16 || r.RAM.Modules[0].Configured.Known() {
		t.Errorf("single module object: got %+v", r.RAM.Modules)
	}
	d := r.Disks[0]
	if d.Media != "3" || d.Health != "0" || d.Wear != nil || d.Temp == nil || *d.Temp != 41 {
		t.Errorf("disk: got %+v", d)
	}
	if compact[0] != '{' || compact[len(compact)-1] != '}' {
		t.Errorf("compact payload must be the bare object, got %q", compact)
	}
}

func TestParseReportRejects(t *testing.T) {
	for name, in := range map[string]string{
		"empty":       "",
		"not json":    "hello",
		"broken":      `{"cpu":`,
		"no hardware": `{"v":1,"os":{"build":26100}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := ParseReport([]byte(in)); !errors.Is(err, ErrInvalidReport) {
				t.Fatalf("want ErrInvalidReport, got %v", err)
			}
		})
	}
}

func TestSeverityOrder(t *testing.T) {
	order := []Severity{SeverityCritical, SeverityGain, SeverityUpgrade, SeverityTip}
	for i := 1; i < len(order); i++ {
		if order[i-1].Rank() >= order[i].Rank() {
			t.Fatalf("%s must rank before %s", order[i-1], order[i])
		}
	}
	for _, s := range Severities {
		if s.Label() == string(s) || s.Penalty() == 0 {
			t.Errorf("severity %q has no label or penalty", s)
		}
	}
}
