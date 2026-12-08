# 01. Огляд проєкту

## Мета

Побудувати локальну систему, яка приймає живе відео (веб-камера, мережевий потік або відеофайл у режимі реального часу), визначає на кадрах об'єкти (класи з COCO, зокрема людей і авто), відстежує їх між кадрами з сталими ID, формує події (перетин лінії, вхід у зону, перебування) і показує результат через веб-інтерфейс та CLI.

## Цільова аудиторія

Розробник або оператор, який хоче локально подивитися, що бачить камера, і отримувати статистику без хмари.

## Межі

**У межах проєкту:**
- Використання готових ваг YOLO (ONNX), без навчання власних моделей.
- Один комп'ютер, без хмари й кластера.
- До 4 одночасних джерел відео.
- Сервер на `localhost` з веб-інтерфейсом і CLI.

**Поза межами:**
- Навчання або дотренування моделі.
- Розпізнавання облич і ідентифікація особи (етичні й правові обмеження).
- Мобільний застосунок.
- Багатокористувацька авторизація (крім опційного токена, див. REQ-SRV-07).

## Архітектура (потік даних)

```
Джерело → [capture] → кадри → [detect: пул воркерів] → детекції
        → [reorder за seq] → [track: SORT] → треки
        → [analytics: лінії, зони, dwell] → події
        → fan-out: [storage] [SSE] [MJPEG-оверлей] → клієнти (браузер, CLI)
```

Кожен етап — окрема горутина або група горутин, з'єднана каналами. Деталі див. `07-concurrency-errors.md`.

## Структура репозиторію

```
lookout/
├── cmd/lookout/main.go          # точка входу, підкоманди CLI
├── internal/
│   ├── capture/                 # Source, webcam, RTSP, файл, синтетика
│   ├── detect/                  # Detector, YOLODetector, MockDetector
│   ├── track/                   # Tracker, SORT, Kalman, Hungarian, ByteTrack
│   ├── analytics/               # лінії, зони, dwell, події, heatmap
│   ├── pipeline/                # оркестрація горутин і каналів
│   ├── store/                   # EventSink, MemorySink, SQLiteSink, Ring[T]
│   ├── server/                  # HTTP, MJPEG, SSE, REST, статика
│   ├── cli/                     # логіка підкоманд
│   ├── ai/                      # клієнт для генерації тестів
│   └── errs/                    # спільні sentinel-помилки
├── web/                         # HTML/CSS/JS без збірки, вбудовується через embed
├── testdata/                    # маленькі тестові відео, анотації, сценарії ШІ
├── scripts/                     # завантаження моделі та тестових даних
├── docs/                        # architecture.md, bench.md, ai-testing.md
├── spec/                        # ця специфікація
├── AI_LOG.md
└── README.md
```

## Ключові інтерфейси

Інтерфейси визначають контракти між модулями. Кожна реалізація (YOLO, мок, SORT, SQLite) відповідає своєму інтерфейсу.

```go
// internal/detect
type Detector interface {
    Detect(ctx context.Context, frame capture.Frame) ([]Detection, error)
    Close() error
}

// internal/track
type Tracker interface {
    Update(dets []detect.Detection, ts time.Time) []Track
}

// internal/store
type EventSink interface {
    Write(ctx context.Context, e analytics.Event) error
    Close() error
}

// internal/capture
type Source interface {
    Next(ctx context.Context) (Frame, error) // повертає errs.ErrSourceClosed при завершенні
    ID() string
    Close() error
}
```

## Технічний стек

- Go — остання стабільна версія (перевірити на go.dev на момент старту).
- `gocv.io/x/gocv` — OpenCV, відеозахоплення, DNN для YOLO. Потребує cgo і встановленого OpenCV. Підключається build tag `gocv`.
- `modernc.org/sqlite` — SQLite без cgo.
- `net/http` стандартна бібліотека (Go 1.22+ ServeMux з шаблонами маршрутів).
- `log/slog` — логування.
- `gopkg.in/yaml.v3` — конфіг (опційно, можна JSON).
- Модель: YOLO11n у форматі ONNX (перевірити ліцензію, див. NFR-10).
