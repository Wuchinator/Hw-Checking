package pages

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"regexp"
	"sort"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// pageNames are the templates in web/templates; each is parsed together with
// layout.html and partials/*.html into its own set.
var pageNames = []string{"index", "report", "kb", "article", "privacy", "error"}

// Renderer executes page templates.
type Renderer struct {
	pages map[string]*template.Template
}

// NewRenderer parses templates from tplFS; staticFS is hashed for cache busting.
func NewRenderer(tplFS, staticFS fs.FS) (*Renderer, error) {
	version, err := hashFS(staticFS)
	if err != nil {
		return nil, err
	}
	funcs := template.FuncMap{
		"md":    inlineMarkup,
		"date":  russianDate,
		"asset": func(p string) string { return "/static/" + p + "?v=" + version },
		"item":  func(f entity.Finding, open bool) findingItem { return findingItem{F: f, Open: open} },
	}
	r := &Renderer{pages: make(map[string]*template.Template, len(pageNames))}
	for _, name := range pageNames {
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(tplFS, "layout.html", "partials/*.html", name+".html")
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		r.pages[name] = t
	}
	return r, nil
}

// Render writes a full page. It renders into a buffer first, so a template
// error never leaves a half-written page.
func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data any) error {
	t, ok := r.pages[page]
	if !ok {
		return fmt.Errorf("unknown page %q", page)
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		return fmt.Errorf("render %s: %w", page, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}

var reBackticks = regexp.MustCompile("`([^`]+)`")

// inlineMarkup escapes text and turns `UI names` into <code>.
func inlineMarkup(s string) template.HTML {
	esc := template.HTMLEscapeString(s)
	return template.HTML(reBackticks.ReplaceAllString(esc, "<code>$1</code>")) //nolint:gosec // input is escaped above
}

var months = [...]string{"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря"}

func russianDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

func hashFS(fsys fs.FS) (string, error) {
	var names []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, p)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return "", err
		}
		h.Write([]byte(n))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:10], nil
}

// Meta is shared by all pages (used by layout.html).
type Meta struct {
	Title       string
	Description string
	Nav         string // active menu item
	NoIndex     bool
}

// findingItem is the data of the "finding" partial.
type findingItem struct {
	F    entity.Finding
	Open bool
}

// Bar is one row of the severity histogram. Step is the width in tens of
// percent (CSS classes w0..w10), because the CSP forbids inline styles.
type Bar struct {
	Class, Label string
	Count, Step  int
}

// ScoreCard is the black score panel.
type ScoreCard struct {
	Source   string
	Score    int
	Bad      bool
	Verdict  string
	Summary  string
	Bars     []Bar
	Top      []entity.Finding
	Link     string
	LinkText string
}

func newScoreCard(a entity.Analysis, source, link, linkText string) ScoreCard {
	maxCount := 1
	for _, n := range a.Counts {
		maxCount = max(maxCount, n)
	}
	bars := make([]Bar, 0, len(entity.Severities))
	for _, s := range entity.Severities {
		bars = append(bars, Bar{Class: string(s), Label: s.Label(), Count: a.Counts[s], Step: (a.Counts[s]*10 + maxCount/2) / maxCount})
	}
	top := a.Findings
	if len(top) > 3 {
		top = top[:3]
	}
	return ScoreCard{
		Source: source, Score: a.Score, Bad: a.Score < 70, Verdict: a.Verdict, Summary: a.Summary,
		Bars: bars, Top: top, Link: link, LinkText: linkText,
	}
}
