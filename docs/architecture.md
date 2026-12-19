# Архитектура

HardCheck — один бинарник на Go без внешних зависимостей. Шаблоны, статика, статьи базы знаний и PowerShell-скрипт встроены через `embed`.

## Слои

```mermaid
flowchart TB
    subgraph Adapters
        HTTP["controller/http<br/>v1 · pages · middleware"]
        FS["repo/filestore"]
        MEM["repo/memory"]
    end
    subgraph Application
        UC["usecase<br/>ReportService + порты"]
    end
    subgraph Domain
        AN["analyzer"]
        EN["entity"]
    end
    HTTP --> UC
    FS -. "реализует ReportRepo" .-> UC
    MEM -. "реализует ReportRepo" .-> UC
    UC --> EN
    AN --> EN
    AN -. "реализует Analyzer" .-> UC
    APP["app (composition root)"] --> HTTP & FS & MEM & UC & AN
```

Правило зависимостей: внутренние слои не импортируют внешние.

- **entity** — типы отчёта и результата анализа. Ни от чего не зависит.
- **analyzer** — правила проверок. Чистые функции: на входе `entity.Report`, на выходе `entity.Analysis`. Никакого I/O, поэтому правила тестируются таблицами на JSON-фикстурах.
- **usecase** — сценарии: принять отчёт, сохранить, отдать с анализом. Объявляет порты `ReportRepo`, `Analyzer` и `Reports`; конкретные реализации подставляет `app`.
- **repo** — адаптеры хранилища. Обе реализации проходят один контрактный тест `repo/repotest`.
- **controller/http** — транспорт. Зависит только от порта `usecase.Reports`.
- **app** — единственное место, где всё собирается вместе.

## Поток запроса

```mermaid
sequenceDiagram
    participant PS as collect.ps1
    participant API as v1 handler
    participant UC as ReportService
    participant R as ReportRepo
    participant A as Analyzer
    PS->>API: POST /api/v1/reports (JSON)
    API->>UC: Submit(payload)
    UC->>UC: entity.ParseReport + Validate
    UC->>R: Save(StoredReport)
    UC->>A: Analyze(report)
    UC-->>API: stored, analysis
    API-->>PS: 201 {id, url, score}
    PS->>PS: Start-Process url
```

## Решения

**Анализ при чтении.** В хранилище лежит только исходный JSON. Анализ считается при каждом открытии отчёта, поэтому новые и исправленные правила сразу применяются к старым отчётам. Правила работают за микросекунды, кэш не нужен.

**Время отчёта как «сейчас».** Проверки возраста (драйвер старше года, BIOS старше двух лет) считают от времени создания отчёта, а не от текущей даты. Иначе отчёт менял бы вердикт, просто полежав месяц.

**Толерантный разбор.** PowerShell 5.1 непоследователен в JSON: числа иногда приходят строками, массив из одного элемента — объектом. Типы `entity.Num`, `entity.Text` и `entity.List[T]` это переваривают, а мусор в одном поле не роняет весь отчёт.

**Файловое хранилище.** Для одного инстанса БД избыточна: отчёты пишутся как `reports/<2 символа id>/<id>.json` через временный файл и `rename`, так что падение не оставит половину отчёта. Переход на PostgreSQL — ещё одна реализация `ReportRepo`, которая должна пройти `repotest`.

**Ссылка как доступ.** Аккаунтов нет. Id отчёта — 12 случайных символов base62 (`crypto/rand`, ~71 бит), отчёты живут `HC_REPORT_TTL` и удаляются фоновой задачей. В логах id вырезается из путей, страницы отчётов помечены `noindex`.

**Защита.** Лимит отправок на IP (token bucket), ограничение размера тела, строгий CSP без inline-скриптов и стилей, проверка `Sec-Fetch-Site` для HTML-формы, `X-Forwarded-*` учитываются только при `HC_TRUST_PROXY=true`.

**Фронтенд без сборки.** Страницы рендерятся на сервере через `html/template` и работают без JavaScript. `app.js` добавляет только удобства: кнопки копирования, вставку отчёта по Ctrl+V и перетаскивание файла. У статики хэш содержимого в URL, поэтому её можно кэшировать навсегда.

**Скрипт и агент из одного источника.** `internal/collector/collect.ps1` встраивается и в сервер, и в агент. Сервер при отдаче подставляет свой адрес, чтобы скрипт знал, куда отправлять отчёт. Скрипт только ASCII, потому что Windows PowerShell 5.1 читает файлы без BOM в ANSI.
