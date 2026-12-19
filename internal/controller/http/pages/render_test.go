package pages

import (
	"testing"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

func TestInlineMarkup(t *testing.T) {
	got := string(inlineMarkup("Открой `Параметры → Дисплей` <b>сейчас</b>"))
	want := "Открой <code>Параметры → Дисплей</code> &lt;b&gt;сейчас&lt;/b&gt;"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRussianDate(t *testing.T) {
	if got := russianDate(time.Date(2027, 1, 17, 0, 0, 0, 0, time.UTC)); got != "17 января 2027" {
		t.Errorf("got %q", got)
	}
	if russianDate(time.Time{}) != "" {
		t.Error("zero time must render empty")
	}
}

func TestScoreCardBars(t *testing.T) {
	a := entity.Analysis{Score: 40, Counts: map[entity.Severity]int{
		entity.SeverityCritical: 1, entity.SeverityGain: 4, entity.SeverityTip: 2,
	}}
	for i := 0; i < 5; i++ {
		a.Findings = append(a.Findings, entity.Finding{Title: "x"})
	}
	c := newScoreCard(a, "src", "", "")
	steps := map[string]int{}
	for _, b := range c.Bars {
		steps[b.Class] = b.Step
	}
	if steps["gain"] != 10 || steps["critical"] != 3 || steps["tip"] != 5 || steps["upgrade"] != 0 {
		t.Errorf("steps %v", steps)
	}
	if !c.Bad || len(c.Top) != 3 {
		t.Errorf("card %+v", c)
	}
}
