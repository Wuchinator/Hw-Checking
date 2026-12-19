package analyzer

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	reTrademark = regexp.MustCompile(`(?i)\((R|TM)\)`)
	reCoreCount = regexp.MustCompile(`(?i)\s+\d+-Core Processor`)
	reCPUFreq   = regexp.MustCompile(`(?i)\s+CPU\s+@.*$`)
	reGenPrefix = regexp.MustCompile(`(?i)^\d+th Gen\s+`)
	reSpaces    = regexp.MustCompile(`\s+`)
	reNonDigit  = regexp.MustCompile(`\D`)
)

// cleanCPU turns "13th Gen Intel(R) Core(TM) i7-13700K" into "Intel Core i7-13700K".
func cleanCPU(s string) string {
	s = reTrademark.ReplaceAllString(s, "")
	s = reCoreCount.ReplaceAllString(s, "")
	s = reCPUFreq.ReplaceAllString(s, "")
	s = reGenPrefix.ReplaceAllString(strings.TrimSpace(s), "")
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

// cleanGPU removes trademark noise from an adapter name.
func cleanGPU(s string) string {
	s = reTrademark.ReplaceAllString(s, "")
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

var monthsGenitive = [...]string{"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря"}

func parseDate(s string) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s[:10])
	return t, err == nil
}

// formatDate renders "2024-12-05" as "5 декабря 2024".
func formatDate(s string) string {
	t, ok := parseDate(s)
	if !ok {
		if s == "" {
			return "—"
		}
		return s
	}
	return fmt.Sprintf("%d %s %d", t.Day(), monthsGenitive[t.Month()-1], t.Year())
}

// monthsSince returns the age of a yyyy-mm-dd date in months, or -1 if unknown.
func monthsSince(date string, ref time.Time) float64 {
	t, ok := parseDate(date)
	if !ok {
		return -1
	}
	return ref.Sub(t).Hours() / 24 / 30.44
}

// plural picks a Russian word form for n: plural(1, "год", "года", "лет").
func plural(n int, one, few, many string) string {
	a, b := n%10, n%100
	switch {
	case a == 1 && b != 11:
		return one
	case a >= 2 && a <= 4 && (b < 10 || b >= 20):
		return few
	default:
		return many
	}
}

// moreThanYears renders "больше 2 лет" style phrases.
func moreThanYears(months float64) string {
	y := int(months / 12)
	return fmt.Sprintf("%d %s", y, plural(y, "года", "лет", "лет"))
}

func hexRev(n uint32) string { return fmt.Sprintf("0x%X", n) }

// nvidiaVersion turns the Windows driver version 32.0.15.6614 into 566.14.
func nvidiaVersion(v string) string {
	d := reNonDigit.ReplaceAllString(v, "")
	if len(d) < 5 {
		return ""
	}
	d = d[len(d)-5:]
	return d[:3] + "." + d[3:]
}

func joinNonEmpty(sep string, parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
