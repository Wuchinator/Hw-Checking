package analyzer

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// Built-in Windows power plans.
const (
	schemePowerSaver  = "a1841308-3541-4fab-bc81-f71556f20b4a"
	schemeBalanced    = "381b4222-f694-41f0-9685-ff5bb260df2e"
	schemeHighPerf    = "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c"
	schemeUltimate    = "e9a42b02-d5df-448d-aa00-03f14749eb61"
	windows11MinBuild = 22000
)

var schemeNames = map[string]string{
	schemeBalanced: "Сбалансированная",
	schemeHighPerf: "Высокая производительность",
	schemeUltimate: "Максимальная производительность",
}

func checkPowerPlan(s *state) {
	scheme := strings.ToLower(s.r.Power.Scheme)
	switch scheme {
	case "":
	case schemePowerSaver:
		sev, impact := entity.SeverityGain, "Процессор ограничен по частоте"
		if s.laptop {
			sev, impact = entity.SeverityTip, "Ноутбук работает заметно медленнее"
		}
		s.add(entity.Finding{
			ID: "power", Severity: sev, Article: "power",
			Title:  "Включён план «Экономия энергии»",
			Impact: impact,
			Why:    "В этом режиме Windows сдерживает частоту процессора ради экономии энергии.",
			Steps:  []string{"Нажми Win+R, введи `powercfg.cpl` и нажми Enter.", "Выбери «Сбалансированная» или «Высокая производительность»."},
		})
	default:
		s.ok("План электропитания", or(schemeNames[scheme], "не экономичный"))
	}
}

func checkHVCI(s *state) {
	if !s.r.Security.HVCI {
		return
	}
	s.add(entity.Finding{
		ID: "hvci", Severity: entity.SeverityTip, Article: "hvci",
		Title:  "Включена «Целостность памяти» (HVCI)",
		Impact: "В части игр минус несколько процентов FPS",
		Why:    "Это защита ядра Windows. Она полезна, но добавляет накладные расходы. Отключать или нет — компромисс между безопасностью и FPS.",
		Steps: []string{
			"Открой `Безопасность Windows → Безопасность устройства → Изоляция ядра`.",
			"Выключи «Целостность памяти» и перезагрузи ПК — только если понимаешь, что снижаешь защиту.",
		},
	})
}

var (
	reHDD     = regexp.MustCompile(`(?i)^3$|hdd`)
	reSSD     = regexp.MustCompile(`(?i)^4$|ssd`)
	reNVMe    = regexp.MustCompile(`(?i)^17$|nvme`)
	reSATA    = regexp.MustCompile(`(?i)^11$|sata`)
	reUSB     = regexp.MustCompile(`(?i)^7$|usb`)
	reHealthy = regexp.MustCompile(`(?i)^(0|healthy)?$`)
	reWarning = regexp.MustCompile(`(?i)^1$|warning`)
)

// diskKind normalizes MediaType/BusType, which come as names or enum numbers.
func diskKind(d entity.Disk) (media, bus string) {
	switch b := string(d.Bus); {
	case reNVMe.MatchString(b):
		bus = "NVMe"
	case reSATA.MatchString(b):
		bus = "SATA"
	case reUSB.MatchString(b):
		bus = "USB"
	default:
		bus = b
	}
	switch m := string(d.Media); {
	case reHDD.MatchString(m):
		media = "HDD"
	case reSSD.MatchString(m), bus == "NVMe":
		media = "SSD"
	}
	return media, bus
}

func checkDisks(s *state) {
	for _, d := range s.r.Disks {
		media, bus := diskKind(d)
		if d.System {
			switch media {
			case "HDD":
				s.add(entity.Finding{
					ID: "ssd", Severity: entity.SeverityUpgrade, Article: "ssd",
					Title:  "Windows стоит на жёстком диске (HDD)",
					Impact: "Загрузка системы и игр в разы медленнее",
					Why:    fmt.Sprintf("Системный диск «%s» — механический HDD.", d.Name),
					Steps: []string{
						"Купи SSD (даже недорогой на 500 ГБ), лучше NVMe, если на плате есть слот M.2.",
						"Перенеси систему программой клонирования от производителя SSD, а HDD оставь под файлы.",
					},
				})
			case "SSD":
				prefix := ""
				if bus == "NVMe" {
					prefix = "NVMe "
				}
				s.ok("Системный диск — "+prefix+"SSD", d.Name)
			}
		}
		if h := string(d.Health); !reHealthy.MatchString(h) {
			state := "Unhealthy"
			if reWarning.MatchString(h) {
				state = "Warning"
			}
			s.add(entity.Finding{
				ID: "disk-health", Severity: entity.SeverityCritical, Article: "ssd",
				Title:  fmt.Sprintf("Диск «%s»: состояние %s", d.Name, state),
				Impact: "Риск потери данных",
				Why:    "Windows по данным SMART считает диск неисправным или близким к отказу.",
				Steps:  []string{"Сразу сделай резервную копию важных файлов.", "Планируй замену диска."},
			})
		}
		if d.Wear != nil && d.Wear.Int() >= 70 {
			sev := entity.SeverityTip
			if d.Wear.Int() >= 90 {
				sev = entity.SeverityCritical
			}
			s.add(entity.Finding{
				ID: "disk-wear", Severity: sev, Article: "ssd",
				Title:  fmt.Sprintf("SSD «%s» изношен на %d%%", d.Name, d.Wear.Int()),
				Impact: "Ресурс записи подходит к концу",
				Why:    "Производитель гарантирует определённый объём записи; после 100% диск может перейти в режим только для чтения.",
				Steps:  []string{"Держи резервные копии важных файлов.", "Запланируй замену диска."},
			})
		}
		if d.Temp != nil && d.Temp.Int() >= 70 {
			s.add(entity.Finding{
				ID: "disk-temp", Severity: entity.SeverityTip, Article: "ssd",
				Title:  fmt.Sprintf("Диск «%s» нагрет до %d °C", d.Name, d.Temp.Int()),
				Impact: "Возможен троттлинг и падение скорости",
				Why:    "NVMe-накопители при перегреве снижают скорость.",
				Steps:  []string{"Поставь радиатор на M.2 (часто идёт с платой) и сними с него защитную плёнку.", "Проверь продувку корпуса."},
			})
		}
	}
	if !s.r.Admin && len(s.r.Disks) > 0 {
		s.note("Износ и температура дисков (SMART) проверяются только при запуске от имени администратора.")
	}
}

func checkFreeSpace(s *state) {
	free, size := s.r.SysDrive.FreeGB.Float(), s.r.SysDrive.SizeGB.Float()
	if size == 0 || (free >= 15 && free/size >= 0.08) {
		return
	}
	letter := or(s.r.SysDrive.Letter, "C:")
	s.add(entity.Finding{
		ID: "free", Severity: entity.SeverityTip, Article: "ssd",
		Title:  fmt.Sprintf("На диске %s свободно %s ГБ из %s", letter, gb(s.r.SysDrive.FreeGB), gb(s.r.SysDrive.SizeGB)),
		Impact: "Обновления и игры могут не устанавливаться, SSD замедляется",
		Why:    "Windows нужен запас места под обновления, файл подкачки и временные файлы.",
		Steps:  []string{"Запусти `Параметры → Система → Память → Рекомендации по очистке`.", "Перенеси игры на другой диск или удали ненужные."},
	})
}

func checkWindows(s *state) {
	build := s.r.OS.Build.Int()
	if build == 0 || build >= windows11MinBuild {
		return
	}
	s.add(entity.Finding{
		ID: "win10", Severity: entity.SeverityTip, Article: "bios-old",
		Title:  "Windows 10 больше не получает обновлений",
		Impact: "Нет исправлений безопасности",
		Why:    "Основная поддержка Windows 10 закончилась 14 октября 2025 года, программа продлённых обновлений для домашних ПК — 13 октября 2026 года.",
		Steps:  []string{"Проверь совместимость с Windows 11 (`Параметры → Центр обновления Windows`).", "Обновись, если ПК поддерживается."},
	})
}
