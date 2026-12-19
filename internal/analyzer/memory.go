package analyzer

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// partRule decodes the rated speed from a vendor part number.
type partRule struct {
	re   *regexp.Regexp
	mult int // multiplier for the captured digits; 0 = digits as is
}

var partRules = []partRule{
	{regexp.MustCompile(`^(?:KF|HX)\d(\d{2})C`), 100},                        // Kingston Fury / HyperX: KF436C17BB/16
	{regexp.MustCompile(`^CM\w*?X[345]M\d[A-Z](\d{4})C`), 1},                 // Corsair: CMK16GX4M2B3200C16
	{regexp.MustCompile(`^F[345]-(\d{4})`), 1},                               // G.Skill: F4-3600C16D-16GVKC
	{regexp.MustCompile(`^BL(?:\dK)?\d+G(\d{2})C`), 100},                     // Crucial Ballistix: BL8G32C16U4B
	{regexp.MustCompile(`^BLS(?:\dK)?\d+G4D(\d{2,3})`), 0},                   // Ballistix Sport: BLS8G4D30AESBK
	{regexp.MustCompile(`^CP(?:\dK)?\d+G(\d{2})C\d`), 100},                   // Crucial Pro DDR5: CP16G60C36U5B
	{regexp.MustCompile(`^PV\w*?\d+G(\d{3})C`), 10},                          // Patriot Viper: PVS416G320C6K
	{regexp.MustCompile(`^(?:TF|TD|TL|TT|FF|TED|TPD|TPR)\w*?G(\d{4})HC`), 1}, // TeamGroup: TF3D416G3200HC16F
	{regexp.MustCompile(`^AX[45]U(\d{4})`), 1},                               // ADATA XPG: AX4U32008G16A
	{regexp.MustCompile(`(?:^|\D)(\d{4})C\d{2}(?:\D|$)`), 1},                 // generic "3200C16"
}

var reGamingRAM = regexp.MustCompile(`(?i)^(KF|HX|CM[A-Z]|F[345]-|BLS?\d|CP\d+G\d\dC|PV|TF|TD|FF|AX[45]U)`)

// PartSpeed returns the rated speed in MT/s encoded in a memory part number,
// or 0 if the part number does not encode one (e.g. JEDEC-only modules).
func PartSpeed(part string) int {
	p := strings.ToUpper(strings.Join(strings.Fields(part), ""))
	if p == "" {
		return 0
	}
	for i, rule := range partRules {
		m := rule.re.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		switch {
		case rule.mult > 0:
			n *= rule.mult
		case len(m[1]) == 2: // BLS: D30 = 3000, D240 = 2400
			n *= 100
		default:
			n *= 10
		}
		if i == len(partRules)-1 && (n < 2400 || n > 9000) {
			return 0
		}
		return n
	}
	return 0
}

var (
	reChannel = []*regexp.Regexp{
		regexp.MustCompile(`CHANNEL\s*([A-H])\b`),
		regexp.MustCompile(`CHANNEL([A-H])`),
		regexp.MustCompile(`DIMM[_\s-]?([A-H])\d`),
		regexp.MustCompile(`(?:^|[\s_-])([A-H])\d(?:$|[\s_])`),
	}
	reSlot = []*regexp.Regexp{
		regexp.MustCompile(`DIMM[_\s-]?[A-H](\d)\b`),
		regexp.MustCompile(`(?:^|[\s_-])[A-H](\d)(?:$|[\s_])`),
	}
)

// ChannelOf guesses the memory channel letter from slot labels
// ("DIMM_A2", "ChannelB-DIMM0", "P0 CHANNEL A"), or "" if unknown.
func ChannelOf(m entity.MemoryModule) string {
	s := strings.ToUpper(m.Locator + " " + m.Bank)
	for _, re := range reChannel {
		if x := re.FindStringSubmatch(s); x != nil {
			return x[1]
		}
	}
	return ""
}

func slotNumber(m entity.MemoryModule) int {
	s := strings.ToUpper(m.Locator)
	for _, re := range reSlot {
		if x := re.FindStringSubmatch(s); x != nil {
			n, _ := strconv.Atoi(x[1])
			return n
		}
	}
	return 0
}

func checkMemory(s *state) {
	mods := s.modules
	if len(mods) == 0 {
		return
	}
	checkMemorySpeed(s)
	checkChannels(s)
	checkMixedKits(s)
	checkCapacity(s)
}

func checkMemorySpeed(s *state) {
	conf, spd, rated := 0, 0, 0
	var fromPart []int
	sodimm, gaming := false, false
	for _, m := range s.modules {
		c := m.Configured.Int()
		if c == 0 {
			c = m.Speed.Int()
		}
		if c > 0 && (conf == 0 || c < conf) {
			conf = c
		}
		spd = max(spd, m.Speed.Int())
		if ps := PartSpeed(m.Part); ps > 0 {
			fromPart = append(fromPart, ps)
			rated = max(rated, ps)
		}
		sodimm = sodimm || m.FormFactor.Int() == 12
		gaming = gaming || reGamingRAM.MatchString(m.Part)
	}
	rated = max(rated, spd)

	profile := "XMP"
	switch {
	case s.intel:
	case s.ddr5:
		profile = "EXPO"
	case s.board == "asus":
		profile = "D.O.C.P."
	}
	jedecBase := 2666
	if s.ddr5 {
		jedecBase = 4800
	}
	below := rated > 0 && conf > 0 && float64(conf) < float64(rated)*0.95

	if s.laptop || sodimm {
		if below {
			s.note(fmt.Sprintf("Память работает на %d МТ/с при заявленных %d. На ноутбуках частоту обычно задаёт производитель, и XMP недоступен.", conf, rated))
		}
		return
	}

	switch {
	case below:
		why := fmt.Sprintf("Планки рассчитаны на %d МТ/с", rated)
		if len(fromPart) > 0 {
			why += " (так указано в их маркировке)"
		}
		why += fmt.Sprintf(", но профиль %s в BIOS не включён, и плата запускает их на стандартной частоте.", profile)
		if len(s.modules) >= 4 && s.ddr5 {
			why += " С четырьмя планками DDR5 полную частоту держат не все процессоры — если с профилем нестабильно, это нормально."
		}
		s.add(s.xmpFinding(fmt.Sprintf("Память работает на %d МТ/с вместо %d", conf, rated),
			"Обычно +5–15% FPS, в процессорозависимых играх больше", why))
	case len(fromPart) == 0 && gaming && conf > 0 && conf <= jedecBase:
		s.add(s.xmpFinding(fmt.Sprintf("Похоже, %s выключен: память на %d МТ/с", profile, conf),
			"Обычно +5–15% FPS",
			fmt.Sprintf("Это игровая память, но работает на стандартной частоте %d МТ/с. Скорее всего, профиль %s не включён.", conf, profile)))
	case conf > 0:
		detail := ""
		switch {
		case rated > conf:
			detail = fmt.Sprintf("заявлено %d", rated)
		case rated > 0:
			detail = "соответствует заявленной"
		}
		s.ok(fmt.Sprintf("Память на %d МТ/с", conf), detail)
	}
}

// xmpFinding builds the memory profile finding with steps for this board.
func (s *state) xmpFinding(title, impact, why string) entity.Finding {
	path, enter, adv, vendor := genericBIOS, "Del или F2", "обычно F7", "твоей платы"
	if g, ok := guideFor(s.board); ok {
		path, enter, adv, vendor = g.path(s.plat), g.EnterKey, g.AdvancedKey, g.Name
	} else if s.board == "oem" {
		vendor = "готовых ПК"
	}
	save := "Сохрани и выйди: F10 → Yes."
	if s.ddr5 {
		save += " Первый запуск с DDR5 может идти 1–2 минуты с чёрным экраном — это тренировка памяти, не выключай."
	}
	return entity.Finding{
		ID: "xmp", Severity: entity.SeverityGain, Article: "xmp",
		Title: title, Impact: impact, Why: why, Vendor: vendor,
		Steps: []string{
			fmt.Sprintf("Перезагрузи ПК и сразу жми %s, чтобы попасть в BIOS.", enter),
			path.EZ,
			fmt.Sprintf("Если удобнее расширенный режим (%s): `%s`.", adv, path.Path),
			save,
			"Запусти проверку ещё раз: частота должна совпасть с заявленной.",
		},
	}
}

func checkChannels(s *state) {
	mods := s.modules
	slots := s.r.RAM.Slots.Int()
	if len(mods) == 1 {
		if slots != 0 && slots < 2 {
			return
		}
		impact := "До 20–30% в процессорозависимых играх, со встроенной графикой — почти вдвое"
		if s.laptop {
			impact = "Встроенная графика может потерять до половины скорости"
		}
		part := mods[0].Part
		if part == "" {
			part = "та же модель"
		}
		s.add(entity.Finding{
			ID: "channel", Severity: entity.SeverityUpgrade, Article: "channel",
			Title:  "Одна планка памяти — одноканальный режим",
			Impact: impact,
			Why:    fmt.Sprintf("Стоит один модуль на %s ГБ, поэтому работает только один канал памяти из двух.", gb(mods[0].SizeGB)),
			Steps: []string{
				fmt.Sprintf("Купи вторую такую же планку (%s, %s ГБ) или комплект из двух.", part, gb(mods[0].SizeGB)),
				"Поставь планки в слоты A2 и B2 (второй и четвёртый от процессора), если в инструкции к плате не сказано иное.",
			},
		})
		return
	}

	channels := make([]string, 0, len(mods))
	for _, m := range mods {
		if c := ChannelOf(m); c != "" {
			channels = append(channels, c)
		}
	}
	if len(channels) != len(mods) {
		s.note("Не удалось точно определить каналы памяти по подписям слотов.")
		return
	}
	set := uniq(channels)
	if len(set) == 1 {
		locs := make([]string, 0, len(mods))
		for _, m := range mods {
			locs = append(locs, or(m.Locator, "?"))
		}
		s.add(entity.Finding{
			ID: "channel", Severity: entity.SeverityGain, Article: "slots",
			Title:  fmt.Sprintf("Обе планки в одном канале (%s) — работает одноканальный режим", set[0]),
			Impact: "До 20–30% в процессорозависимых играх",
			Why:    fmt.Sprintf("Планки стоят в слотах %s. Они относятся к одному каналу, поэтому второй канал простаивает.", strings.Join(locs, " и ")),
			Steps: []string{
				"Выключи ПК и отключи питание кнопкой на блоке.",
				"Переставь планки в слоты A2 и B2 (второй и четвёртый от процессора). Точная схема — в инструкции к плате, подписи есть возле слотов.",
				"Запусти проверку ещё раз.",
			},
		})
		return
	}
	s.ok("Двухканальный режим", "каналы "+strings.Join(set, " и "))

	if len(mods) == 2 && slots == 4 && slotNumber(mods[0]) == 1 && slotNumber(mods[1]) == 1 {
		s.add(entity.Finding{
			ID: "slots", Severity: entity.SeverityTip, Article: "slots",
			Title:  "Планки в слотах A1 и B1, обычно рекомендуют A2 и B2",
			Impact: "Стабильнее на высоких частотах XMP/EXPO",
			Why:    "На большинстве плат с четырьмя слотами для двух планок рекомендованы A2 и B2. В A1/B1 память тоже работает в двух каналах, но может хуже держать высокую частоту.",
			Steps:  []string{"Сверься со схемой в инструкции к своей плате.", "Если рекомендованы A2/B2 — переставь планки."},
		})
	}
}

func checkMixedKits(s *state) {
	if len(s.modules) < 2 {
		return
	}
	kinds, names := map[string]bool{}, []string{}
	for _, m := range s.modules {
		key := m.Part + "|" + gb(m.SizeGB)
		if !kinds[key] {
			kinds[key] = true
			names = append(names, fmt.Sprintf("%s (%s ГБ)", or(m.Part, or(m.Vendor, "?")), gb(m.SizeGB)))
		}
	}
	if len(kinds) < 2 {
		return
	}
	s.add(entity.Finding{
		ID: "mixed", Severity: entity.SeverityTip, Article: "xmp",
		Title:  "Планки из разных комплектов",
		Impact: "Возможны нестабильность и пониженная частота",
		Why:    fmt.Sprintf("Установлены разные модули: %s. Они работают по самой медленной планке и хуже заводятся с профилем XMP/EXPO.", strings.Join(names, ", ")),
		Steps: []string{
			"Если с профилем XMP/EXPO есть вылеты — попробуй снизить частоту на одну ступень.",
			"При следующем апгрейде бери комплект из двух одинаковых планок.",
		},
	})
}

func checkCapacity(s *state) {
	total := 0.0
	for _, m := range s.modules {
		total += m.SizeGB.Float()
	}
	if total == 0 {
		return
	}
	gbTotal := int(math.Round(total))
	if total < 15.5 {
		kind := "DDR4"
		if s.ddr5 {
			kind = "DDR5"
		}
		s.add(entity.Finding{
			ID: "capacity", Severity: entity.SeverityUpgrade, Article: "channel",
			Title:  fmt.Sprintf("Всего %d ГБ оперативной памяти", gbTotal),
			Impact: "Фризы и подгрузки в современных играх и браузере",
			Why:    "Для игр в 2026 году минимум — 16 ГБ, комфортно — 32 ГБ. При нехватке Windows сбрасывает данные на диск, и появляются статтеры.",
			Steps: []string{
				"Докупи память до 16–32 ГБ, лучше комплектом из двух одинаковых планок.",
				fmt.Sprintf("Тип памяти: %s, проверь совместимость в списке QVL на сайте платы.", kind),
			},
		})
		return
	}
	s.ok(fmt.Sprintf("%d ГБ оперативной памяти", gbTotal), "")
}

func gb(n entity.Num) string { return strconv.FormatFloat(n.Float(), 'f', -1, 64) }

func or(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
