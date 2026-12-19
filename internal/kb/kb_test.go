package kb

import (
	"testing"
	"testing/fstest"

	"github.com/hardcheck-dev/hardcheck/internal/analyzer"
	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

func TestEmbeddedArticles(t *testing.T) {
	b := MustLoad()
	all := b.All()
	if len(all) < 10 {
		t.Fatalf("expected the full knowledge base, got %d articles", len(all))
	}
	if all[0].Slug != "xmp" {
		t.Errorf("first article is %q, want xmp", all[0].Slug)
	}
	for _, a := range all {
		if a.Title == "" || len(a.Paragraphs) == 0 {
			t.Errorf("article %q is empty", a.Slug)
		}
	}
}

// Every finding must link to an existing article.
func TestFindingsLinkToArticles(t *testing.T) {
	b := MustLoad()
	a := analyzer.New().Analyze(analyzer.Sample())
	reports := []entity.Analysis{a}
	for _, an := range reports {
		for _, f := range an.Findings {
			if _, ok := b.Get(f.Article); !ok {
				t.Errorf("finding %q links to missing article %q", f.ID, f.Article)
			}
		}
	}
	for _, slug := range []string{"xmp", "channel", "slots", "monitor-hz", "monitor-cable", "igpu-cable", "pcie",
		"intel-ucode", "am5-bios", "bios-old", "power", "hvci", "ssd", "driver"} {
		if _, ok := b.Get(slug); !ok {
			t.Errorf("article %q is referenced by the analyzer but missing", slug)
		}
	}
}

func TestLoadFSErrors(t *testing.T) {
	bad := fstest.MapFS{"a/010-x.md": {Data: []byte("no title\n\ntext")}}
	if _, err := LoadFS(bad, "a"); err == nil {
		t.Error("article without a title was accepted")
	}
	dup := fstest.MapFS{
		"a/010-x.md": {Data: []byte("# X\n\none")},
		"a/020-x.md": {Data: []byte("# X again\n\ntwo")},
	}
	if _, err := LoadFS(dup, "a"); err == nil {
		t.Error("duplicate slug was accepted")
	}
	ok := fstest.MapFS{"a/010-x.md": {Data: []byte("# Title\r\n\r\nline one\r\nline two\r\n\r\nsecond")}}
	b, err := LoadFS(ok, "a")
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := b.Get("x"); a.Title != "Title" || len(a.Paragraphs) != 2 || a.Paragraphs[0] != "line one line two" {
		t.Errorf("parsed %+v", a)
	}
}
