package collector

import (
	"strings"
	"testing"
)

func TestRaw(t *testing.T) {
	s := string(Raw())
	if !strings.HasPrefix(s, "& {") || !strings.Contains(s, "'"+Placeholder+"'") {
		t.Fatal("embedded script is not the collector")
	}
	for i, r := range s {
		if r > 127 {
			t.Fatalf("script must be ASCII-only (Windows PowerShell 5.1 reads files as ANSI), non-ASCII at byte %d", i)
		}
	}
}

func TestForServer(t *testing.T) {
	got, err := ForServer("https://hardcheck.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !strings.Contains(s, "$HCServer = 'https://hardcheck.example.com'") || strings.Contains(s, Placeholder) {
		t.Fatalf("server URL not substituted:\n%s", s[:300])
	}
	for _, bad := range []string{"", "ftp://x", "hardcheck.example.com", "javascript:alert(1)"} {
		if _, err := ForServer(bad); err == nil {
			t.Errorf("ForServer(%q) accepted", bad)
		}
	}
}
