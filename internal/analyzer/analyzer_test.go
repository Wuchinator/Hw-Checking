package analyzer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

func load(t *testing.T, name string) entity.Report {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := entity.ParseReport(b)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return r
}

func ids(a entity.Analysis) []string {
	out := make([]string, 0, len(a.Findings))
	for _, f := range a.Findings {
		out = append(out, f.ID)
	}
	return out
}

func finding(t *testing.T, a entity.Analysis, id string) entity.Finding {
	t.Helper()
	for _, f := range a.Findings {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("finding %q not found in %v", id, ids(a))
	return entity.Finding{}
}

func TestAnalyzeReports(t *testing.T) {
	cases := []struct {
		name    string
		report  entity.Report
		want    []string
		notWant []string
	}{
		{
			name:    "sample gaming pc",
			report:  Sample(),
			want:    []string{"intel-ucode", "xmp", "channel", "monitor-hz", "driver", "hvci"},
			notWant: []string{"igpu-cable", "pcie", "bios-old", "ssd"},
		},
		{
			name:    "am5 with cable in motherboard",
			report:  load(t, "amd_am5.json"),
			want:    []string{"igpu-cable", "am5-bios", "xmp", "pcie"},
			notWant: []string{"intel-ucode", "channel", "monitor-hz", "bios-old"},
		},
		{
			name:    "old office pc",
			report:  load(t, "old_pc.json"),
			want:    []string{"driver-missing", "power", "channel", "capacity", "ssd", "win10", "free", "bios-old"},
			notWant: []string{"xmp", "intel-ucode"},
		},
		{
			name:    "gaming laptop",
			report:  load(t, "laptop.json"),
			want:    []string{"monitor-hz"},
			notWant: []string{"xmp", "pcie", "igpu-cable", "channel"},
		},
	}
	an := New()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := an.Analyze(c.report)
			got := ids(a)
			for _, id := range c.want {
				if !slices.Contains(got, id) {
					t.Errorf("missing finding %q, got %v", id, got)
				}
			}
			for _, id := range c.notWant {
				if slices.Contains(got, id) {
					t.Errorf("unexpected finding %q", id)
				}
			}
			for i := 1; i < len(a.Findings); i++ {
				if a.Findings[i-1].Severity.Rank() > a.Findings[i].Severity.Rank() {
					t.Errorf("findings are not sorted by severity: %v", got)
				}
			}
			for _, f := range a.Findings {
				if f.Title == "" || f.Impact == "" || f.Why == "" || len(f.Steps) == 0 || f.Article == "" {
					t.Errorf("finding %q is incomplete: %+v", f.ID, f)
				}
			}
		})
	}
}

func TestSampleDetails(t *testing.T) {
	a := New().Analyze(Sample())
	if a.Score != 33 || a.Verdict != "Работает далеко не на полную" {
		t.Errorf("score %d %q", a.Score, a.Verdict)
	}
	if a.Summary != "Intel Core i7-13700K · NVIDIA GeForce RTX 4070 SUPER · 32 ГБ ОЗУ" {
		t.Errorf("summary %q", a.Summary)
	}
	xmp := finding(t, a, "xmp")
	if xmp.Title != "Память работает на 2133 МТ/с вместо 3600" || xmp.Vendor != "MSI" {
		t.Errorf("xmp: %q for %q", xmp.Title, xmp.Vendor)
	}
	if !strings.Contains(strings.Join(xmp.Steps, " "), "OC → Extreme Memory Profile (XMP)") {
		t.Errorf("xmp steps are not MSI/Intel specific: %v", xmp.Steps)
	}
	if f := finding(t, a, "intel-ucode"); f.Severity != entity.SeverityCritical || !strings.Contains(f.Title, "0x119") {
		t.Errorf("intel-ucode: %+v", f)
	}
	if f := finding(t, a, "monitor-hz"); f.Title != "«LG ULTRAGEAR» работает на 60 Гц, а умеет 165" {
		t.Errorf("monitor-hz: %q", f.Title)
	}
	if a.Counts[entity.SeverityCritical] != 1 || a.Counts[entity.SeverityGain] != 3 || a.Counts[entity.SeverityTip] != 2 {
		t.Errorf("counts: %v", a.Counts)
	}
	text := a.Text()
	for _, want := range []string{"HardCheck: 33/100", "[Критично]", "В порядке:", "Видеокарта: NVIDIA GeForce RTX 4070 SUPER, 12 ГБ, драйвер 566.14"} {
		if !strings.Contains(text, want) {
			t.Errorf("text export misses %q:\n%s", want, text)
		}
	}
}

func TestAM5UsesEXPOSteps(t *testing.T) {
	a := New().Analyze(load(t, "amd_am5.json"))
	xmp := finding(t, a, "xmp")
	if xmp.Vendor != "ASUS" || !strings.Contains(strings.Join(xmp.Steps, " "), "EXPO I") {
		t.Errorf("want ASUS EXPO steps, got %q %v", xmp.Vendor, xmp.Steps)
	}
	if f := finding(t, a, "igpu-cable"); f.Severity != entity.SeverityCritical {
		t.Errorf("igpu-cable severity %q", f.Severity)
	}
}

func TestMinimalReportDoesNotPanic(t *testing.T) {
	a := New(WithClock(func() time.Time { return time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC) })).
		Analyze(entity.Report{CPU: entity.CPU{Name: "x"}})
	if a.Score != 100 || a.Findings == nil || a.Passed == nil || a.Specs == nil {
		t.Errorf("minimal: %+v", a)
	}
}

func TestReferenceTimeFromReport(t *testing.T) {
	r := Sample()
	// The driver is from December 2024: old relative to the report date...
	if !slices.Contains(ids(New().Analyze(r)), "driver") {
		t.Fatal("driver should be old at report time")
	}
	// ...but fresh if the report was made in early 2025.
	r.Created = "2025-03-01 10:00"
	if slices.Contains(ids(New().Analyze(r)), "driver") {
		t.Fatal("driver should be fresh in March 2025")
	}
}
