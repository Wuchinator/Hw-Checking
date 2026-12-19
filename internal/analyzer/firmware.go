package analyzer

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// Intel microcode milestones for the Raptor Lake Vmin Shift issue.
const (
	ucodeVminFix   = 0x12B // September 2024
	ucodeVminFinal = 0x12F // May 2025
)

var (
	// Desktop Raptor Lake: i5/i7/i9-13xxx/14xxx with K, KF, KS, F or no suffix.
	reRaptorLake = regexp.MustCompile(`i([3579])-1([34])(\d{3})([A-Z]{0,2})\b`)
	// Desktop AM5: Ryzen 7000/9000 and 8000G/F (mobile parts end with H/HS/U and are skipped).
	reAM5 = regexp.MustCompile(`Ryzen [3579] ([79]\d{3}(?:X3D|X|F)?|8\d{3}GE?|8\d{3}F)(?:\s|$)`)
)

// MicrocodeRevision decodes the registry "Update Revision" value (8 bytes, hex).
// Intel keeps the revision in the high DWORD.
func MicrocodeRevision(raw string) (uint32, bool) {
	b, err := hex.DecodeString(raw)
	if err != nil || len(b) != 8 {
		return 0, false
	}
	if hi := binary.LittleEndian.Uint32(b[4:]); hi != 0 {
		return hi, true
	}
	if lo := binary.LittleEndian.Uint32(b[:4]); lo != 0 {
		return lo, true
	}
	return 0, false
}

func checkIntelMicrocode(s *state) {
	m := reRaptorLake.FindStringSubmatch(s.r.CPU.Name)
	if !s.intel || m == nil || m[1] == "3" {
		return
	}
	switch m[4] {
	case "", "K", "KF", "KS", "F":
	default:
		return // T, H, HX, U, P: not the desktop 65 W+ parts
	}
	risky := m[1] == "7" || m[1] == "9" || (m[1] == "5" && len(m[4]) > 0 && m[4][0] == 'K')
	rev, ok := MicrocodeRevision(s.r.CPU.Microcode)
	if !ok {
		return
	}
	cpu := cleanCPU(s.r.CPU.Name)

	switch {
	case rev < ucodeVminFix:
		sev, impact := entity.SeverityCritical, "Процессор может необратимо деградировать и начать вылетать"
		if !risky {
			sev, impact = entity.SeverityTip, "Для этой модели риск ниже, но обновление всё равно рекомендуется"
		}
		why := fmt.Sprintf("Intel исправила проблему Vmin Shift микрокодом 0x12B (сентябрь 2024) и 0x12F (май 2025). Сейчас стоит %s", hexRev(rev))
		if s.r.BIOS.Date != "" {
			why += ", BIOS от " + formatDate(s.r.BIOS.Date)
		}
		board := or(joinNonEmpty(" ", s.r.Board.Vendor, s.r.Board.Model), "модель платы есть в отчёте ниже")
		s.add(entity.Finding{
			ID: "intel-ucode", Severity: sev, Article: "intel-ucode",
			Title:  fmt.Sprintf("Старый микрокод %s: %s в зоне риска деградации", hexRev(rev), cpu),
			Impact: impact,
			Why:    why + ".",
			Steps: []string{
				fmt.Sprintf("Найди на сайте производителя страницу своей платы (%s) → Support → BIOS.", board),
				"Скачай последнюю версию BIOS и прошей её по инструкции производителя (обычно через флешку и пункт M-Flash, EZ Flash или Q-Flash).",
				"После прошивки выбери профиль Intel Default Settings (если есть) и заново включи XMP.",
			},
		})
	case rev < ucodeVminFinal:
		s.add(entity.Finding{
			ID: "intel-ucode", Severity: entity.SeverityTip, Article: "intel-ucode",
			Title:  fmt.Sprintf("Микрокод %s — есть более новый 0x12F", hexRev(rev)),
			Impact: "Дополнительная защита от деградации",
			Why:    "Главное исправление (0x12B) уже стоит. В мае 2025 Intel выпустила 0x12F — он закрывает оставшийся сценарий деградации при долгой работе в простое.",
			Steps:  []string{"Обнови BIOS до последней версии с сайта производителя платы."},
		})
	default:
		s.ok("Микрокод "+hexRev(rev), "актуальный для 13/14 поколения")
	}
}

func checkAM5BIOS(s *state) {
	if !s.amd || !reAM5.MatchString(s.r.CPU.Name) || s.r.BIOS.Date == "" || s.r.BIOS.Date >= "2023-05-01" {
		return
	}
	s.add(entity.Finding{
		ID: "am5-bios", Severity: entity.SeverityCritical, Article: "am5-bios",
		Title:  "BIOS от " + formatDate(s.r.BIOS.Date) + " на платформе AM5",
		Impact: "Риск выхода процессора из строя при включённом EXPO",
		Why:    "На ранних прошивках AM5 завышалось напряжение SoC. Исправленные версии вышли в мае 2023 (AGESA 1.0.0.7b).",
		Steps:  []string{"Скачай последнюю версию BIOS с сайта производителя платы и прошей её.", "Только после этого включай EXPO."},
	})
}

func checkBIOSAge(s *state) {
	age := monthsSince(s.r.BIOS.Date, s.ref)
	if age < 0 || s.has("intel-ucode", "am5-bios") {
		return
	}
	if age <= 24 {
		s.ok("BIOS от "+formatDate(s.r.BIOS.Date), "")
		return
	}
	steps := []string{
		"Найди страницу своей платы на сайте производителя → Support → BIOS.",
		"Почитай список изменений: если там есть исправления стабильности или памяти — обновляйся.",
		"После прошивки заново включи XMP/EXPO.",
	}
	if s.laptop {
		steps = []string{"Обнови BIOS через фирменное приложение производителя ноутбука (MyASUS, Lenovo Vantage, HP Support Assistant и т.п.)."}
	}
	s.add(entity.Finding{
		ID: "bios-old", Severity: entity.SeverityTip, Article: "bios-old",
		Title:  "BIOS от " + formatDate(s.r.BIOS.Date),
		Impact: "Исправления стабильности, памяти и безопасности",
		Why:    fmt.Sprintf("Прошивке больше %s. Производители обычно выпускают несколько обновлений в год.", moreThanYears(age)),
		Steps:  steps,
	})
}
