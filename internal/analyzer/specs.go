package analyzer

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

var rePlaceholderVendor = regexp.MustCompile(`(?i)to be filled|system manufacturer|default string`)

// summary is the one-line "CPU · GPU · RAM" description.
func (s *state) summary() string {
	parts := []string{cleanCPU(s.r.CPU.Name)}
	switch {
	case len(s.dgpus) > 0:
		parts = append(parts, cleanGPU(s.dgpus[0].Name))
	case len(s.gpus) > 0:
		parts = append(parts, cleanGPU(s.gpus[0].Name))
	}
	if total := s.totalRAM(); total > 0 {
		parts = append(parts, fmt.Sprintf("%d ГБ ОЗУ", total))
	}
	return joinNonEmpty(" · ", parts...)
}

func (s *state) totalRAM() int {
	total := 0.0
	for _, m := range s.modules {
		total += m.SizeGB.Float()
	}
	return int(math.Round(total))
}

// specs is the hardware table shown under the findings.
func (s *state) specs() []entity.Spec {
	r := s.r
	var rows []entity.Spec
	add := func(name, value string) {
		if strings.TrimSpace(value) != "" {
			rows = append(rows, entity.Spec{Name: name, Value: value})
		}
	}

	cores := ""
	if r.CPU.Cores > 0 {
		cores = fmt.Sprintf("ядер: %d, потоков: %d", r.CPU.Cores.Int(), r.CPU.Threads.Int())
	}
	add("Процессор", joinNonEmpty(", ", cleanCPU(r.CPU.Name), cores))
	if rev, ok := MicrocodeRevision(r.CPU.Microcode); ok && s.intel {
		add("Микрокод", hexRev(rev))
	}
	add("Материнская плата", joinNonEmpty(" ", r.Board.Vendor, r.Board.Model))
	if r.BIOS.Version != "" || r.BIOS.Date != "" {
		date := ""
		if r.BIOS.Date != "" {
			date = "от " + formatDate(r.BIOS.Date)
		}
		add("BIOS", joinNonEmpty(" ", r.BIOS.Version, date))
	}
	if r.System.Laptop || (r.System.Vendor != r.Board.Vendor && !rePlaceholderVendor.MatchString(r.System.Vendor)) {
		pc := joinNonEmpty(" ", r.System.Vendor, r.System.Model)
		if r.System.Laptop && pc != "" {
			pc += " (ноутбук)"
		}
		add("Компьютер", pc)
	}
	if len(s.modules) > 0 {
		sticks := make([]string, 0, len(s.modules))
		for _, m := range s.modules {
			speed := m.Configured.Int()
			if speed == 0 {
				speed = m.Speed.Int()
			}
			sticks = append(sticks, fmt.Sprintf("%s ГБ %s в %s, %d МТ/с", gb(m.SizeGB), or(m.Part, m.Vendor), or(m.Locator, "?"), speed))
		}
		v := fmt.Sprintf("%d ГБ: %s", s.totalRAM(), strings.Join(sticks, "; "))
		if r.RAM.Slots > 0 {
			v += fmt.Sprintf(". Слотов: %d", r.RAM.Slots.Int())
		}
		add("Память", v)
	}
	for _, g := range s.gpus {
		driver := g.Driver
		if reNvidia.MatchString(g.Name) {
			if v := nvidiaVersion(g.Driver); v != "" {
				driver = v
			}
		}
		driver = "драйвер " + or(driver, "—")
		if g.DriverDate != "" {
			driver += " от " + formatDate(g.DriverDate)
		}
		vram, link := "", ""
		if g.VRAMGB > 0 {
			vram = gb(g.VRAMGB) + " ГБ"
		}
		if w := g.PCIe.CurrentLinkWidth.Int(); w > 0 {
			link = fmt.Sprintf("PCIe x%d", w)
			if gen := g.PCIe.MaxLinkSpeed.Int(); gen > 0 {
				link += fmt.Sprintf(" %d.0", gen)
			}
		}
		add("Видеокарта", joinNonEmpty(", ", cleanGPU(g.Name), vram, driver, link))
	}
	for _, d := range s.displays {
		e, _ := ParseEDID(d.EDID)
		v := fmt.Sprintf("%s: %d×%d при %d Гц", or(e.Name, or(d.Monitor, "Монитор")), d.W.Int(), d.H.Int(), d.Hz.Int())
		if e.MaxV > 0 {
			v += fmt.Sprintf(", до %d Гц", e.MaxV)
		}
		add("Монитор", v+", подключён к "+cleanGPU(d.Adapter))
	}
	for _, d := range r.Disks {
		media, bus := diskKind(d)
		v := d.Name
		if d.SizeGB > 0 {
			v += ", " + gb(d.SizeGB) + " ГБ"
		}
		if kind := joinNonEmpty(" ", bus, media); kind != "" {
			v += ", " + kind
		}
		if d.System {
			v += ", системный"
		}
		if d.Wear != nil {
			v += fmt.Sprintf(", износ %d%%", d.Wear.Int())
		}
		if d.Temp != nil {
			v += fmt.Sprintf(", %d °C", d.Temp.Int())
		}
		add("Диск", v)
	}
	build := ""
	if r.OS.Build > 0 {
		build = fmt.Sprintf("сборка %d", r.OS.Build.Int())
	}
	add("Windows", joinNonEmpty(", ", r.OS.Name, build))
	if rows == nil {
		rows = []entity.Spec{}
	}
	return rows
}
