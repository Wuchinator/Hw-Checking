# HardCheck

**Демо:** https://hw-checking.onrender.com

[![CI](https://github.com/Wuchinator/Hw-Checking/actions/workflows/ci.yml/badge.svg)](https://github.com/Wuchinator/Hw-Checking/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/go-1.24-00ADD8?logo=go)
![Dependencies](https://img.shields.io/badge/dependencies-0-brightgreen)
[![License: MIT](https://img.shields.io/badge/license-MIT-black)](LICENSE)

Веб-сервис, который находит, где ПК теряет производительность из-за настроек, и объясняет, как это исправить на конкретной материнской плате.

Типичные находки: выключенный XMP (память на 2133 вместо 3600), обе планки в одном канале, монитор на 144 Гц работает на 60, видеокарта в слоте x4, старый микрокод Intel Core 13/14 поколения, монитор подключён к материнке вместо видеокарты.

![Главная страница](docs/screenshots/home.png)

## Как это работает

1. Пользователь вставляет в PowerShell одну команду: `irm https://<сервер>/collect.ps1 | iex`.
2. Скрипт за 10–20 секунд читает данные о железе (WMI/CIM, реестр, `EnumDisplaySettings`, EDID) и отправляет JSON-отчёт на сервер.
3. Сервер прогоняет отчёт через правила и открывает в браузере страницу с проблемами по приоритету, шагами исправления и путём в BIOS для производителя платы.

Вместо команды можно скачать `hardcheck-agent.exe` (тот же скрипт внутри Go-бинарника) или вставить отчёт на сайте вручную.

```mermaid
flowchart LR
    PS["collect.ps1<br/>(Windows)"] -- "POST /api/v1/reports" --> API
    Agent["hardcheck-agent.exe"] -- "POST /api/v1/reports" --> API
    Browser -- "GET /r/{id}" --> Pages
    subgraph Server
        API["API v1"] --> UC["ReportService"]
        Pages["HTML pages"] --> UC
        UC --> Analyzer
        UC --> Repo[("Report storage")]
    end
```

![Отчёт](docs/screenshots/report.png)

## Что проверяется

| Проверка | Откуда данные |
|---|---|
| XMP / EXPO / D.O.C.P. выключен | частота модулей + разбор маркировки (Kingston, Corsair, G.Skill, Crucial, Patriot, TeamGroup, ADATA) |
| Одноканальный режим, слоты A1/B1 | подписи слотов `DeviceLocator` / `BankLabel` |
| Разные комплекты, мало памяти | `Win32_PhysicalMemory` |
| Монитор на 60 Гц вместо 144/165 | режимы драйвера через `EnumDisplaySettings` |
| Кабель режет частоту | диапазон частот из EDID против режимов драйвера |
| Монитор подключён к встроенной графике | адаптер каждого активного дисплея |
| Видеокарта в x4/x8 | `DEVPKEY_PciDevice_CurrentLinkWidth` / `MaxLinkWidth` |
| Нет драйвера, драйвер старше года | `Win32_VideoController` |
| Микрокод Intel 13/14 ниже 0x12B / 0x12F | реестр `CentralProcessor\0\Update Revision` |
| Ранний BIOS на AM5, BIOS старше двух лет | `Win32_BIOS` |
| План «Экономия энергии», HVCI | `powercfg`, `Win32_DeviceGuard` |
| Windows на HDD, здоровье, износ и температура дисков | `Get-PhysicalDisk`, `Get-StorageReliabilityCounter` |
| Мало места на системном диске, Windows 10 | `Win32_LogicalDisk`, `Win32_OperatingSystem` |

Скрипт не собирает серийные номера, имя пользователя, файлы и сетевые данные; серийник монитора вырезается из EDID ещё на клиенте. Код скрипта открыт: [`internal/collector/collect.ps1`](internal/collector/collect.ps1).

## Быстрый старт

Нужен Go 1.24+. Внешних зависимостей нет.

```bash
git clone https://github.com/Wuchinator/Hw-Checking.git
cd Hw-Checking
go run ./cmd/server   # сервер на http://localhost:8080
```

Через `make` (Linux/macOS):

```bash
make run          # сервер на http://localhost:8080, хранилище в памяти
make test         # тесты с -race
make lint         # golangci-lint
make build agent  # bin/hardcheck-server и bin/hardcheck-agent.exe
```

Через Docker:

```bash
HC_BASE_URL=https://hardcheck.example.com docker compose up -d --build
```

Образ собирает сервер и Windows-агент с зашитым адресом сервера, данные хранятся в томе `/data`.

Деплой на [Render](https://render.com): в репозитории есть [`render.yaml`](render.yaml), достаточно создать Blueprint из этого репозитория.

## Конфигурация

Все параметры задаются переменными окружения (пример — [`.env.example`](.env.example)).

| Переменная | По умолчанию | Описание |
|---|---|---|
| `HC_HTTP_ADDR` | `:8080` | адрес, который слушает сервер |
| `HC_BASE_URL` | из запроса | публичный адрес: в ссылках на отчёты и в скрипте |
| `HC_STORAGE` | `fs` | `fs` — JSON-файлы в `HC_DATA_DIR`, `memory` — в памяти |
| `HC_DATA_DIR` | `./data` | каталог для отчётов |
| `HC_REPORT_TTL` | `30d` | сколько хранится отчёт |
| `HC_CLEANUP_INTERVAL` | `1h` | как часто удалять просроченные |
| `HC_RATE_PER_MINUTE` | `20` | отправок отчёта в минуту с одного IP |
| `HC_MAX_BODY_BYTES` | `524288` | максимальный размер отчёта |
| `HC_TRUST_PROXY` | `false` | доверять `X-Forwarded-*` (за nginx, Caddy, Cloudflare) |
| `HC_DOWNLOADS_DIR` | — | каталог с `hardcheck-agent.exe` для `/download/agent` |
| `HC_LOG_LEVEL` / `HC_LOG_FORMAT` | `info` / `text` | логирование через `log/slog` |

## API

Описание в [`api/openapi.yaml`](api/openapi.yaml).

```bash
# отправить отчёт
curl -s -X POST --data-binary @internal/analyzer/sample.json http://localhost:8080/api/v1/reports
# {"id":"1u4Uclvkox5Y","url":"http://localhost:8080/r/1u4Uclvkox5Y","score":33,"verdict":"Работает далеко не на полную","findings":6,...}

# получить отчёт и анализ
curl -s http://localhost:8080/api/v1/reports/1u4Uclvkox5Y
```

## Архитектура

Чистая архитектура: зависимости направлены внутрь, бизнес-логика не знает про HTTP и диск. Подробности — в [`docs/architecture.md`](docs/architecture.md).

```
cmd/
  server/              точка входа веб-сервиса
  agent/               Windows-агент (hardcheck-agent.exe)
internal/
  entity/              модели: отчёт, находка, анализ; толерантный разбор JSON
  analyzer/            правила проверок (чистая логика, без I/O) + EDID, маркировка RAM, BIOS-гайды
  usecase/             ReportService и порты (интерфейсы ReportRepo, Analyzer, Reports)
  repo/
    filestore/         хранение отчётов в JSON-файлах (атомарная запись)
    memory/            хранение в памяти
    repotest/          общий контрактный тест для любых хранилищ
  controller/http/     роутер; v1/ — JSON API; pages/ — HTML; middleware/
  kb/                  база знаний: статьи в Markdown, встроены в бинарник
  collector/           PowerShell-скрипт сбора данных (встроен в сервер и агент)
  agent/               логика агента: запуск скрипта, отправка, открытие браузера
  config/              конфигурация из переменных окружения
  app/                 сборка зависимостей и graceful shutdown
pkg/
  httpserver/          обёртка net/http.Server
  logger/              slog
  shortid/             короткие случайные id отчётов
web/
  templates/           html/template: layout, страницы, partials
  static/              CSS, JS, иконка
api/openapi.yaml       описание API
```

Как добавить новую проверку — [`docs/adding-a-check.md`](docs/adding-a-check.md).

## Что дальше

- Стресс-тест на 10 минут с графиками частот, температур и троттлинга
- Сравнение с похожими сборками по анонимной статистике
- Советник по апгрейду с учётом узкого места и блока питания
- История отчётов «до/после»
- Адаптер хранилища на PostgreSQL

## Лицензия

[MIT](LICENSE)
