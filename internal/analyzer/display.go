package analyzer

import (
	"fmt"
	"regexp"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

var reGenericMonitor = regexp.MustCompile(`(?i)generic|pnp|универсальный`)

func monitorName(d entity.Display, e EDID) string {
	switch {
	case e.Name != "":
		return e.Name
	case d.Monitor != "" && !reGenericMonitor.MatchString(d.Monitor):
		return d.Monitor
	default:
		return "Монитор"
	}
}

func checkDisplays(s *state) {
	for _, d := range s.displays {
		e, _ := ParseEDID(d.EDID)
		name := monitorName(d, e)
		hz, best := d.Hz.Int(), d.MaxHzAtRes.Int()
		if best == 0 {
			best = hz
		}
		w, h := d.W.Int(), d.H.Int()

		switch {
		case hz > 0 && best-hz >= 5:
			sev, why := entity.SeverityGain, fmt.Sprintf("Windows выставила %d Гц, хотя для разрешения %d×%d доступно %d Гц.", hz, w, h, best)
			if s.laptop {
				sev, why = entity.SeverityTip, why+" На ноутбуке 60 Гц иногда включают для экономии батареи."
			}
			pick := fmt.Sprintf("Выбери этот монитор вверху и частоту %d Гц.", best)
			if d.Primary || len(s.displays) == 1 {
				pick = fmt.Sprintf("Выбери частоту %d Гц.", best)
			}
			s.add(entity.Finding{
				ID: "monitor-hz", Severity: sev, Article: "monitor-hz",
				Title:  fmt.Sprintf("«%s» работает на %d Гц, а умеет %d", name, hz, best),
				Impact: "Картинка в играх и на рабочем столе станет заметно плавнее",
				Why:    why,
				Steps: []string{
					"Открой `Параметры → Система → Дисплей → Расширенные параметры дисплея`.",
					pick,
					"В играх проверь, что нет ограничения FPS на 60 и выключен V-Sync, если он не нужен.",
				},
			})
		case e.MaxV > 75 && e.MaxV-max(best, hz) >= 20:
			s.add(entity.Finding{
				ID: "monitor-cable", Severity: entity.SeverityGain, Article: "monitor-cable",
				Title:  fmt.Sprintf("«%s» поддерживает до %d Гц, а система видит максимум %d", name, e.MaxV, max(best, hz)),
				Impact: "Монитор используется не на полную",
				Why:    "Такое ограничение обычно создаёт кабель или порт: HDMI 1.4, переходник или док-станция не пропускают высокую частоту.",
				Steps: []string{
					"Подключи монитор кабелем DisplayPort (обычно идёт в комплекте) к видеокарте.",
					"Или используй HDMI 2.0/2.1 кабель и порт.",
					fmt.Sprintf("Потом выстави %d Гц в `Параметры → Система → Дисплей → Расширенные параметры дисплея`.", e.MaxV),
				},
			})
		case hz > 0:
			s.ok(fmt.Sprintf("%s: %d×%d при %d Гц", name, w, h, hz), "максимум для этого разрешения")
		}

		if e.NativeW > w && e.NativeH > h && w > 0 {
			s.add(entity.Finding{
				ID: "resolution", Severity: entity.SeverityTip, Article: "monitor-hz",
				Title:  fmt.Sprintf("«%s» работает в %d×%d вместо родных %d×%d", name, w, h, e.NativeW, e.NativeH),
				Impact: "Изображение мыльное",
				Why:    "Когда разрешение ниже родного, монитор растягивает картинку, и текст становится размытым.",
				Steps: []string{
					fmt.Sprintf("Выставь %d×%d в `Параметры → Система → Дисплей → Разрешение экрана`.", e.NativeW, e.NativeH),
					"Если мелко — увеличь масштаб там же, а не снижай разрешение.",
				},
			})
		}
	}
}
