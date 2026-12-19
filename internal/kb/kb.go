// Package kb is the knowledge base: one short article per check.
// Articles live in articles/*.md; the numeric prefix sets the order,
// the rest of the file name is the slug used in URLs and findings.
package kb

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed articles/*.md
var files embed.FS

// Article is a knowledge base entry.
type Article struct {
	Slug       string
	Title      string
	Paragraphs []string // plain text; `backticks` mark UI names
}

// Base is a loaded, ordered set of articles.
type Base struct {
	list   []Article
	bySlug map[string]int
}

// Load reads the embedded articles.
func Load() (*Base, error) { return LoadFS(files, "articles") }

// MustLoad is Load that panics; the articles are embedded, so failure is a build bug.
func MustLoad() *Base {
	b, err := Load()
	if err != nil {
		panic(err)
	}
	return b
}

// LoadFS reads articles from any fs.FS (used in tests).
func LoadFS(fsys fs.FS, dir string) (*Base, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	b := &Base{bySlug: make(map[string]int, len(names))}
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		a, err := parse(path.Base(name), string(raw))
		if err != nil {
			return nil, err
		}
		if _, dup := b.bySlug[a.Slug]; dup {
			return nil, fmt.Errorf("kb: duplicate slug %q", a.Slug)
		}
		b.bySlug[a.Slug] = len(b.list)
		b.list = append(b.list, a)
	}
	return b, nil
}

func parse(file, raw string) (Article, error) {
	slug := strings.TrimSuffix(file, ".md")
	if i := strings.IndexByte(slug, '-'); i > 0 && strings.Trim(slug[:i], "0123456789") == "" {
		slug = slug[i+1:]
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	title, body, _ := strings.Cut(raw, "\n")
	if !strings.HasPrefix(title, "# ") {
		return Article{}, fmt.Errorf("kb: %s must start with \"# Title\"", file)
	}
	a := Article{Slug: slug, Title: strings.TrimSpace(title[2:])}
	for _, p := range strings.Split(body, "\n\n") {
		if p = strings.TrimSpace(strings.ReplaceAll(p, "\n", " ")); p != "" {
			a.Paragraphs = append(a.Paragraphs, p)
		}
	}
	return a, nil
}

// All returns the articles in display order.
func (b *Base) All() []Article { return append([]Article(nil), b.list...) }

// Get finds an article by slug.
func (b *Base) Get(slug string) (Article, bool) {
	i, ok := b.bySlug[slug]
	if !ok {
		return Article{}, false
	}
	return b.list[i], true
}
