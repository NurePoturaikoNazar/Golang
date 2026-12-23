# Lookout

Локальна система детекції та трекінгу об'єктів із живого відео на Go. Приймає камеру, відеофайл або RTSP, знаходить об'єкти (YOLO11), веде їх між кадрами зі сталими ID, рахує перетини ліній і перебування в зонах, піднімає тривогу і показує все у браузері та CLI.

## Швидкий старт (без OpenCV і моделі)

Потрібен лише Go 1.27+. Відео тут синтетичне: рухомі прямокутники замість камери.

```bash
cd project
go build -o lookout ./cmd/lookout
./lookout run --snapshots snapshots
```

Відкрийте http://127.0.0.1:8080. Зупинити: `Ctrl+C`. У Windows файл називається `lookout.exe`.

## CLI (у другому терміналі)

```bash
./lookout stats
./lookout events --type zone_enter
./lookout events --format csv > events.csv
./lookout source add synthetic:fps=10 --id cam2
./lookout source rm cam2
./lookout zones show
```

Усі команди: `./lookout --help`.

## Справжня детекція (камера, відео, RTSP)

Потрібні OpenCV 4.13, C-компілятор і модель. Дискретна відеокарта не обов'язкова.

**1. OpenCV для gocv v0.43.0**

Linux (Debian, Ubuntu, Fedora). Скрипт gocv збирає OpenCV з вихідного коду і просить `sudo`:

```bash
git clone --depth 1 --branch v0.43.0 https://github.com/hybridgroup/gocv.git
cd gocv
make install
```

macOS: `brew install opencv pkgconfig`. Версія має відповідати gocv; на macOS ми збірку не перевіряли.

Windows: потрібні MinGW-w64 і CMake, далі `win_build_opencv.cmd` з того ж репозиторію. Перед збіркою і запуском додайте в `PATH` папки `bin` від MinGW і `C:\opencv\build\install\x64\mingw\bin`.

**2. Модель** (ліцензія AGPL-3.0, див. [docs/licenses.md](docs/licenses.md); у репозиторій не входить)

```bash
python3 -m venv .venv
.venv/bin/pip install ultralytics
.venv/bin/yolo export model=yolo11n-pose.pt format=onnx imgsz=480
mkdir -p models
mv yolo11n-pose.onnx models/yolo11n-pose-480.onnx
```

**3. Збірка і запуск**

```bash
go build -tags gocv -o lookout_gocv ./cmd/lookout
./lookout_gocv run --model models/yolo11n-pose-480.onnx --imgsz 480 --classes person --sources cam:0
```

`--imgsz` має збігатися з розміром, з яким експортовано модель: 320 швидше, 640 точніше. Якщо `cam:0` не відкривається, спробуйте `cam:1`, `cam:2`. Замість камери можна вказати файл, наприклад `testdata/video/vtest.avi`, або `rtsp://…`.

## Аналіз поведінки

Подивитися без камери, на анімованих фігурках:

```bash
./lookout run --sources synthetic:pose=1 --zones testdata/demo/behavior.json --speed-limit 100 --snapshots snapshots
```

- **Жести:** піднята рука, дві руки (`sos`), рука біля обличчя. Потрібна pose-модель.
- **Падіння:** людина різко опинилась лежачи й не встає 2 с. Навчальна функція, не для медичного застосування.
- **Швидкість і слід:** у пікселях за секунду; поріг задає `--speed-limit`.
- **Ліміт людей у зоні:** поле `max_people` у файлі зон або `Max people` у редакторі зон.
- **Приватність:** `--privacy on` пікселізує голови на відео й знімках. Людину, яку детектор пропустив, приховати неможливо.

Вимкнути аналіз: `--behavior off`. Типи подій: [docs/api.md](docs/api.md).

## Тривога

| Параметр | Що робить |
|---|---|
| `--alarm-on` | події, що вмикають тривогу; типово `zone_enter,dwell_exceeded,sos,fall,zone_crowded` |
| `--snapshots ПАПКА` | зберігати JPEG-знімок події; типово вимкнено |
| `LOOKOUT_WEBHOOK` | адреса, на яку надсилати тривогу (`POST`, JSON події) |

Без `--snapshots` банер у браузері з'являється без фото. Звук вмикається кнопкою `ALARM SOUND`. На знімках можуть бути люди: папка `snapshots/` у `.gitignore`, з `--retention-days N` старі знімки видаляються разом із подіями.

## Налаштування

Пріоритет: прапорець, потім `LOOKOUT_*`, потім `lookout.yaml`, потім типове значення. Приклад: [lookout.example.yaml](lookout.example.yaml). Перевірити результат: `./lookout run --print-config`.

Сервер слухає лише `127.0.0.1` і відхиляє запити з інших сайтів. Для іншої адреси обов'язковий `LOOKOUT_TOKEN`; з токеном працює CLI, а веб-сторінка дані не покаже.

## Перевірки

```bash
go vet ./...
go test -race ./...
make lint
```

## Документація

[Архітектура](docs/architecture.md) · [API](docs/api.md) · [Демо](docs/demo.md) · [Тестування з ШІ](docs/ai-testing.md) · [Бенчмарки](docs/bench.md) · [Ліцензії](docs/licenses.md) · [Вимоги](Rules/README.md) · [Журнал ШІ](AI_LOG.md)
