package shortid

import "testing"

func TestNew(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id, err := New(DefaultLength)
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != DefaultLength || !Valid(id) {
			t.Fatalf("bad id %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = true
	}
	if _, err := New(0); err == nil {
		t.Error("New(0) must fail")
	}
}

func TestValid(t *testing.T) {
	for s, want := range map[string]bool{
		"abcDEF123456":                      true,
		"short":                             false,
		"../../etc/passwd":                  false,
		"abc def 123":                       false,
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": false, // 33 chars
	} {
		if got := Valid(s); got != want {
			t.Errorf("Valid(%q) = %v, want %v", s, got, want)
		}
	}
}
