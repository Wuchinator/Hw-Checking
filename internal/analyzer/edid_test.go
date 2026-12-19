package analyzer

import "testing"

const lgUltragear = "AP///////wAebX9bAAAAAAEgAQQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVl4AoKCgKVAwIDUAVVAhAAAaAAAA/QAwpR7mPAogICAgICAgAAAA/ABMRyBVTFRSQUdFQVIKAAAAEAAAAAAAAAAAAAAAAAAAAJ0="

func TestParseEDID(t *testing.T) {
	e, ok := ParseEDID(lgUltragear)
	if !ok {
		t.Fatal("valid EDID rejected")
	}
	want := EDID{Manufacturer: "GSM", Name: "LG ULTRAGEAR", MinV: 48, MaxV: 165, NativeW: 2560, NativeH: 1440, NativeHz: 60}
	if e != want {
		t.Fatalf("got %+v, want %+v", e, want)
	}
}

func TestParseEDIDRejects(t *testing.T) {
	for _, in := range []string{"", "not base64!", "AAAA", "AQIDBAUGBwg="} {
		if _, ok := ParseEDID(in); ok {
			t.Errorf("ParseEDID(%q) accepted garbage", in)
		}
	}
}

func TestMicrocodeRevision(t *testing.T) {
	cases := map[string]uint32{
		"0000000019010000": 0x119,
		"000000002f010000": 0x12F,
		"2b01000000000000": 0x12B, // revision in the low DWORD
	}
	for raw, want := range cases {
		if got, ok := MicrocodeRevision(raw); !ok || got != want {
			t.Errorf("MicrocodeRevision(%q) = %#x, %v; want %#x", raw, got, ok, want)
		}
	}
	for _, bad := range []string{"", "zz", "0000000000000000", "00"} {
		if _, ok := MicrocodeRevision(bad); ok {
			t.Errorf("MicrocodeRevision(%q) accepted", bad)
		}
	}
}

func TestTextHelpers(t *testing.T) {
	if got := cleanCPU("13th Gen Intel(R) Core(TM) i7-13700K"); got != "Intel Core i7-13700K" {
		t.Errorf("cleanCPU: %q", got)
	}
	if got := cleanCPU("AMD Ryzen 7 7800X3D 8-Core Processor"); got != "AMD Ryzen 7 7800X3D" {
		t.Errorf("cleanCPU: %q", got)
	}
	if got := cleanCPU("Intel(R) Core(TM) i3-10100F CPU @ 3.60GHz"); got != "Intel Core i3-10100F" {
		t.Errorf("cleanCPU: %q", got)
	}
	if got := formatDate("2024-12-05"); got != "5 декабря 2024" {
		t.Errorf("formatDate: %q", got)
	}
	if got := nvidiaVersion("32.0.15.6614"); got != "566.14" {
		t.Errorf("nvidiaVersion: %q", got)
	}
	for n, want := range map[int]string{1: "год", 2: "года", 5: "лет", 11: "лет", 21: "год", 22: "года"} {
		if got := plural(n, "год", "года", "лет"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
}
