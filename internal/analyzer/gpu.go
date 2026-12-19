package analyzer

import (
	"fmt"
	"regexp"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

var (
	reNvidia = regexp.MustCompile(`(?i)nvidia|geforce|rtx|gtx`)
	reRadeon = regexp.MustCompile(`(?i)radeon|amd`)
)

func checkGPUs(s *state) {
	hasBasic := false
	for _, g := range s.gpus {
		hasBasic = hasBasic || reBasic.MatchString(g.Name)
	}
	if hasBasic {
		f := entity.Finding{
			ID: "driver-missing", Severity: entity.SeverityCritical, Article: "driver",
			Title:  "Не установлен драйвер видеокарты",
			Impact: "Игры работают очень медленно или не запускаются",
			Why:    "Windows использует «Базовый видеоадаптер Microsoft» — заглушку без 3D-ускорения.",
			Steps:  []string{"Скачай драйвер с сайта NVIDIA, AMD или Intel для своей модели.", "Установи и перезагрузи ПК."},
		}
		if len(s.dgpus) > 0 {
			f.Severity = entity.SeverityTip
			f.Title = "Одно из видеоустройств без драйвера"
			f.Impact = "Обычно это встроенная графика, на игры не влияет"
		}
		s.add(f)
	}
	for _, g := range s.dgpus {
		checkPCIe(s, g)
		checkDriverAge(s, g)
	}
}

func checkPCIe(s *state, g entity.GPU) {
	cw, mw := g.PCIe.CurrentLinkWidth.Int(), g.PCIe.MaxLinkWidth.Int()
	cs, ms := g.PCIe.CurrentLinkSpeed.Int(), g.PCIe.MaxLinkSpeed.Int()
	if cw == 0 || mw == 0 || s.laptop {
		return
	}
	switch {
	case cw < mw && cw <= 4 && mw >= 8:
		s.add(entity.Finding{
			ID: "pcie", Severity: entity.SeverityGain, Article: "pcie",
			Title:  fmt.Sprintf("Видеокарта работает в режиме x%d вместо x%d", cw, mw),
			Impact: "От нескольких процентов до 20% и больше",
			Why: fmt.Sprintf("%s поддерживает x%d, но сейчас подключена по %d линиям. Обычно это значит, что карта стоит в нижнем слоте, который идёт через чипсет.",
				cleanGPU(g.Name), mw, cw),
			Steps: []string{
				"Выключи ПК, переставь видеокарту в верхний слот PCIe x16 (ближайший к процессору).",
				"Если карта уже в верхнем слоте — проверь в инструкции, не делит ли он линии с M.2, и не стоит ли карта через райзер.",
				"Запусти проверку ещё раз.",
			},
		})
	case cw < mw:
		s.add(entity.Finding{
			ID: "pcie", Severity: entity.SeverityTip, Article: "pcie",
			Title:  fmt.Sprintf("Видеокарта в режиме x%d вместо x%d", cw, mw),
			Impact: "Обычно 1–3%, на PCIe 3.0 бывает больше",
			Why:    "Часто так бывает, когда линии процессора делятся с занятым слотом M.2 или вторым слотом PCIe, либо карта подключена через райзер.",
			Steps: []string{
				"Посмотри в инструкции к плате, какие слоты M.2 и PCIe делят линии с основным слотом.",
				"Если накопитель можно перенести в другой слот M.2 — перенеси.",
			},
		})
	default:
		detail := ""
		if ms > 0 {
			detail = fmt.Sprintf("до PCIe %d.0", ms)
		}
		if cs > 0 && ms > 0 && cs < ms {
			detail += ", на простое скорость снижена — это нормально"
		}
		s.ok(fmt.Sprintf("Видеокарта в режиме PCIe x%d", cw), detail)
	}
}

func checkDriverAge(s *state, g entity.GPU) {
	age := monthsSince(g.DriverDate, s.ref)
	switch {
	case age < 0:
		return
	case age > 12:
		where := "Скачай свежий драйвер на intel.com."
		switch {
		case reNvidia.MatchString(g.Name):
			where = "Скачай свежий драйвер на nvidia.com или через NVIDIA App."
		case reRadeon.MatchString(g.Name):
			where = "Скачай свежий драйвер на amd.com или через AMD Software."
		}
		s.add(entity.Finding{
			ID: "driver", Severity: entity.SeverityTip, Article: "driver",
			Title:  "Драйвер видеокарты от " + formatDate(g.DriverDate),
			Impact: "Нет оптимизаций под новые игры",
			Why:    fmt.Sprintf("Драйверу %s больше %s.", cleanGPU(g.Name), moreThanYears(age)),
			Steps:  []string{where, "При установке выбери «чистую установку»."},
		})
	default:
		s.ok("Свежий драйвер видеокарты", formatDate(g.DriverDate))
	}
}

// checkDisplayCable catches the classic mistake: the monitor is plugged into
// the motherboard while a discrete card sits idle.
func checkDisplayCable(s *state) {
	if len(s.dgpus) == 0 || s.laptop {
		return
	}
	var onIGPU []entity.Display
	primaryOnIGPU := false
	for _, d := range s.displays {
		if !reDGPU.MatchString(d.Adapter) && reIGPU.MatchString(d.Adapter) {
			onIGPU = append(onIGPU, d)
			primaryOnIGPU = primaryOnIGPU || d.Primary
		}
	}
	// Without display data, fall back to which adapter has a resolution set.
	fallback := false
	if len(s.displays) == 0 {
		igpuActive, dgpuActive := false, false
		for _, g := range s.gpus {
			if g.CurW > 0 {
				if reDGPU.MatchString(g.Name) {
					dgpuActive = true
				} else {
					igpuActive = true
				}
			}
		}
		fallback = igpuActive && !dgpuActive
	}

	switch {
	case primaryOnIGPU || fallback || (len(onIGPU) > 0 && len(onIGPU) == len(s.displays)):
		adapter := "процессора"
		if len(onIGPU) > 0 {
			adapter = cleanGPU(onIGPU[0].Adapter)
		}
		s.add(entity.Finding{
			ID: "igpu-cable", Severity: entity.SeverityCritical, Article: "igpu-cable",
			Title:  "Монитор подключён к материнской плате, а не к видеокарте",
			Impact: "Видеокарта почти не используется: FPS в разы ниже",
			Why:    fmt.Sprintf("Изображение выводит встроенная графика (%s), хотя в ПК стоит %s.", adapter, cleanGPU(s.dgpus[0].Name)),
			Steps: []string{
				"Найди сзади корпуса разъёмы видеокарты — горизонтальный ряд ниже разъёмов материнской платы.",
				"Переключи кабель монитора туда.",
				"Запусти проверку ещё раз.",
			},
		})
	case len(onIGPU) > 0:
		s.add(entity.Finding{
			ID: "igpu-cable", Severity: entity.SeverityTip, Article: "igpu-cable",
			Title:  "Второй монитор подключён к материнской плате",
			Impact: "Игры на этом мониторе будут идти медленнее",
			Why:    fmt.Sprintf("Дополнительный монитор работает от встроенной графики (%s). Для второго экрана с браузером это нормально.", cleanGPU(onIGPU[0].Adapter)),
			Steps:  []string{"Если на этом мониторе играешь — подключи его к видеокарте."},
		})
	case len(s.displays) > 0:
		s.ok("Мониторы подключены к видеокарте", "")
	}
}
