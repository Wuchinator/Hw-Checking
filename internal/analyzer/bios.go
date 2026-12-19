package analyzer

import (
	"regexp"
	"strings"
)

// BIOSPath tells where the memory profile is switched on.
type BIOSPath struct {
	EZ   string // simple mode
	Path string // advanced mode
}

// BIOSGuide is per-vendor knowledge about the setup utility.
type BIOSGuide struct {
	Key         string // internal key: asus, msi, ...
	Name        string
	EnterKey    string
	AdvancedKey string
	Intel       BIOSPath
	AM4         BIOSPath
	AM5         BIOSPath
}

func (g BIOSGuide) path(p platform) BIOSPath {
	switch p {
	case platAM4:
		return g.AM4
	case platAM5:
		return g.AM5
	default:
		return g.Intel
	}
}

var biosGuides = []BIOSGuide{
	{
		Key: "asus", Name: "ASUS", EnterKey: "Del или F2", AdvancedKey: "F7",
		Intel: BIOSPath{"В EZ Mode найди выпадающий список «X.M.P.» и выбери XMP I.", "Ai Tweaker → Ai Overclock Tuner → XMP I"},
		AM4:   BIOSPath{"В EZ Mode найди пункт «D.O.C.P.» и выбери профиль.", "Ai Tweaker → Ai Overclock Tuner → D.O.C.P."},
		AM5:   BIOSPath{"В EZ Mode найди пункт «EXPO» и выбери EXPO I.", "Ai Tweaker → Ai Overclock Tuner → EXPO I"},
	},
	{
		Key: "msi", Name: "MSI", EnterKey: "Del", AdvancedKey: "F7",
		Intel: BIOSPath{"В EZ Mode нажми кнопку «XMP» вверху экрана (рядом с Game Boost) и выбери Profile 1.", "OC → Extreme Memory Profile (XMP) → Profile 1"},
		AM4:   BIOSPath{"В EZ Mode нажми кнопку «A-XMP» вверху экрана и выбери Profile 1.", "OC → A-XMP → Profile 1"},
		AM5:   BIOSPath{"В EZ Mode нажми кнопку «EXPO» вверху экрана и выбери Profile 1.", "OC → AMD EXPO → Profile 1"},
	},
	{
		Key: "gigabyte", Name: "Gigabyte / AORUS", EnterKey: "Del", AdvancedKey: "F2",
		Intel: BIOSPath{"В Easy Mode переключи «X.M.P.» на Profile1.", "Tweaker → Extreme Memory Profile (X.M.P.) → Profile1"},
		AM4:   BIOSPath{"В Easy Mode переключи «X.M.P.» на Profile1.", "Tweaker → Extreme Memory Profile (X.M.P.) → Profile1"},
		AM5:   BIOSPath{"В Easy Mode переключи «X.M.P./EXPO» на EXPO Profile1.", "Tweaker → Extreme Memory Profile (X.M.P.) → EXPO Profile1"},
	},
	{
		Key: "asrock", Name: "ASRock", EnterKey: "F2 или Del", AdvancedKey: "F6",
		Intel: BIOSPath{"В Easy Mode найди пункт «XMP» и выбери профиль 1.", "OC Tweaker → DRAM Configuration → Load XMP Setting → XMP Profile 1"},
		AM4:   BIOSPath{"В Easy Mode найди пункт «XMP» и выбери профиль 1.", "OC Tweaker → DRAM Configuration → DRAM Profile Setting → XMP Profile 1"},
		AM5:   BIOSPath{"В Easy Mode найди пункт «EXPO» и выбери профиль 1.", "OC Tweaker → DRAM Configuration → Load EXPO Profile → Profile 1"},
	},
	{
		Key: "biostar", Name: "Biostar", EnterKey: "Del", AdvancedKey: "F7",
		Intel: BIOSPath{"Ищи пункт «XMP» или «Memory Profile» в разделе O.N.E. / Memory.", "O.N.E. → Memory → XMP Profile 1"},
		AM4:   BIOSPath{"Ищи пункт «XMP» или «Memory Profile» в разделе O.N.E. / Memory.", "O.N.E. → Memory → XMP Profile 1"},
		AM5:   BIOSPath{"Ищи пункт «EXPO» в разделе O.N.E. / Memory.", "O.N.E. → Memory → EXPO Profile 1"},
	},
}

var genericBIOS = BIOSPath{
	EZ:   "Ищи пункт XMP, EXPO или D.O.C.P. в разделе Overclocking, Tweaker или Memory и выбери первый профиль.",
	Path: "Overclocking / Tweaker → XMP (EXPO, D.O.C.P.) → Profile 1",
}

// BIOSGuides returns the vendor table for the knowledge base.
func BIOSGuides() []BIOSGuide { return append([]BIOSGuide(nil), biosGuides...) }

func guideFor(key string) (BIOSGuide, bool) {
	for _, g := range biosGuides {
		if g.Key == key {
			return g, true
		}
	}
	return BIOSGuide{}, false
}

var (
	reOEM     = regexp.MustCompile(`dell|hewlett|\bhp\b|lenovo|acer|huawei|honor|fujitsu|samsung|xiaomi|apple|microsoft`)
	reMSI     = regexp.MustCompile(`micro-star|\bmsi\b`)
	reGigabyt = regexp.MustCompile(`gigabyte|aorus`)
)

// boardKey maps a vendor string from SMBIOS to a guide key.
func boardKey(vendor string) string {
	v := strings.ToLower(vendor)
	switch {
	case strings.Contains(v, "asus"):
		return "asus"
	case reMSI.MatchString(v):
		return "msi"
	case reGigabyt.MatchString(v):
		return "gigabyte"
	case strings.Contains(v, "asrock"):
		return "asrock"
	case strings.Contains(v, "biostar"):
		return "biostar"
	case reOEM.MatchString(v):
		return "oem"
	default:
		return "other"
	}
}
