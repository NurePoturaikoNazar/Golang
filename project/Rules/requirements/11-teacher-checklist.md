# 11. Вимоги викладача → місце в проєкті

Кожна вимога викладача має конкретне місце в коді і конкретний спосіб продемонструвати її на захисті. Перед захистом кожен рядок таблиці перевіряється.

| Вимога викладача | Де в коді | Як продемонструвати | REQ | Статус |
|---|---|---|---|---|
| Методи та функції: методи, прив'язані до типів | `(*KalmanBox).Predict`, `(*SORT).Update`, `(*Ring[T]).Push`, `(*YOLODetector).Detect` | `go doc ./internal/track`; показати receiver у коді | CON-01, TRK-02, STO-02 | done |
| Інтерфейс Go: створення і використання | `detect.Detector`, `track.Tracker`, `store.EventSink`, `capture.Source` | Два типи реалізують `Detector` (YOLO і Mock), пайплайн працює з інтерфейсом | DET-01 | done |
| Перевизначення методів | `BaseDetector` вбудовано в `YOLODetector`, який перевизначає `Close()` і `Detect()`; `ByteTrack` перекриває другий етап асоціації з `SORT` | Тест показує, що викликається перевизначений метод (через інтерфейс) | DET-01, TRK-07 | done |
| Обробка помилок | `internal/errs`, `DetectError`, `errors.Is/As` | Тести на sentinel-помилки і `DetectError` | ERR-01, ERR-02 | done |
| `panic` з демонстрацією | `MustNewTracker`, `Ring[T]` з нульовою місткістю, `safeDetect` з `recover` | Сценарій `--demo-panic-on-frame` на захисті | ERR-03, ERR-04, ERR-05 | done |
| Горутини для розпаралелювання | Пул воркерів детекції, fan-out до sinks | `docs/architecture.md`, показати `runtime.NumGoroutine()` у `bench` | CON-01, DET-05 | done |
| Канали для синхронізації | Канали кадрів (drop-oldest), reorder buffer, канали подій | Тест reorder з випадковими затримками | CON-02, CON-04 | done |
| Локальний сервер з CLI | `lookout run` + `lookout events/stats/source` як клієнт | Запуск сервера в одному терміналі, CLI в іншому | CLI-01, CLI-03, SRV-01 | done |
| Локальна веб-сторінка | `web/` через `//go:embed`, MJPEG і SSE | Відкрити `http://localhost:8080` під час демо | SRV-02, SRV-04, SRV-05 | done |
| Тестування з ШІ | `internal/ai`, `lookout gen-tests`, `testdata/ai/`, `AI_LOG.md` | Показати схему з `08-ai-testing.md`, один відхилений сценарій і один прийнятий, що проходить тест | AI-01…AI-08 | in-progress |

## Додаткова перевірка перед захистом

- [ ] Усі рядки таблиці мають статус `verified`.
- [ ] `AI_LOG.md` заповнений і відповідає фактичним генераціям.
- [ ] Demo-сценарій `docs/demo.md` відтворено з чистої копії репозиторію.
- [ ] `docs/bench.md` містить результати на реальній машині.
