package analyzer

import (
	"testing"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

func TestPartSpeed(t *testing.T) {
	cases := map[string]int{
		"KF436C18BB/16":            3600,
		"KF560C36BBEK2-32":         6000,
		"HX432C16FB3/8":            3200,
		"CMK16GX4M2B3200C16":       3200,
		"CMK32GX5M2B6000C36":       6000,
		"F4-3600C16D-32GTZNC":      3600,
		"F5-6000J3038F16GX2-TZ5RK": 6000,
		"BL8G32C16U4B.M8FE1":       3200,
		"BL2K8G36C16U4B":           3600,
		"BLS8G4D30AESBK":           3000,
		"BLS8G4D240FSB":            2400,
		"CP16G60C36U5B.M8D1":       6000,
		"PVS416G320C6K":            3200,
		"TF3D416G3200HC16F01":      3200,
		"FF3D532G6000HC38ADC01":    6000,
		"AX4U32008G16A-SB10":       3200,
		"AX5U6000C3016G-B":         6000,
		"  kf432c16bb/8  ":         3200,
		// JEDEC-only modules do not encode an XMP speed.
		"M378A1K43CB2-CTD":    0,
		"KVR32N22S8/8":        0,
		"HMA81GU6CJR8N-XN":    0,
		"CT16G4DFRA32A.C16FP": 0,
		"":                    0,
	}
	for part, want := range cases {
		if got := PartSpeed(part); got != want {
			t.Errorf("PartSpeed(%q) = %d, want %d", part, got, want)
		}
	}
}

func TestChannelOf(t *testing.T) {
	cases := []struct{ locator, bank, want string }{
		{"DIMMA1", "P0 CHANNEL A", "A"},
		{"DIMM_B2", "BANK 1", "B"},
		{"ChannelA-DIMM1", "BANK 0", "A"},
		{"Controller0-ChannelB-DIMM0", "BANK 0", "B"},
		{"DDR4_A1", "", "A"},
		{"A2", "", "A"},
		{"DIMM 0", "BANK 0", ""},
	}
	for _, c := range cases {
		m := entity.MemoryModule{Locator: c.locator, Bank: c.bank}
		if got := ChannelOf(m); got != c.want {
			t.Errorf("ChannelOf(%q, %q) = %q, want %q", c.locator, c.bank, got, c.want)
		}
	}
}

func TestSlotNumber(t *testing.T) {
	for loc, want := range map[string]int{"DIMM_A1": 1, "DIMMB2": 2, "ChannelA-DIMM0": 0, "A2": 2} {
		if got := slotNumber(entity.MemoryModule{Locator: loc}); got != want {
			t.Errorf("slotNumber(%q) = %d, want %d", loc, got, want)
		}
	}
}
