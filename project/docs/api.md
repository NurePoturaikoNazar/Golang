# REST API (REQ-SRV-03)

Помилки: `{"error":"…","code":"bad_request|not_found|invalid_rule|invalid_config|unauthorized|forbidden_host|forbidden_origin|source_unavailable|internal"}` зі статусами 400/404/422/422/401/403/403/502/500. Якщо задано `LOOKOUT_TOKEN`, API і потоки вимагають `Authorization: Bearer <токен>`; для не-локальної адреси токен обов'язковий. Без токена сервер приймає лише запити з `Host` localhost/127.0.0.1/[::1], а заголовок `Origin`, якщо він є, має збігатися з адресою сервера; інакше 403.

| Метод і шлях | Опис |
|---|---|
| `GET /api/sources` | Статистика кожного джерела |
| `POST /api/sources` `{"spec":"synthetic","id":"cam1"}` | Додати джерело (≤ 4). 201; 422 для невідомого типу |
| `DELETE /api/sources/{id}` | Зупинити й видалити. 204; 404 |
| `GET /api/events?since=1h&class=&type=&source=&limit=&format=json\|csv` | Події у зростанні часу; `limit` — найновіші N (типово 100 для JSON); CSV — UTF-8 з BOM, потоково |
| `GET /api/events/{id}` | Одна подія; 400 для нечислового або нульового id, 404 якщо немає |
| `GET /api/events/{id}/snapshot` | JPEG-знімок події; 404, якщо знімка немає |
| `GET /api/alarm` | `{"types":[…],"snapshots":bool}` — які події вмикають тривогу |
| `GET /api/events/stream` | SSE: `event: event` (з `id:`), раз на секунду `event: stats`; підтримує `Last-Event-ID` |
| `GET /api/stats` | `total`, `sources[]`, `lost_events`, `sink_errors` (разом із втраченими пакетами SQLite), `goroutines`; на джерело: fps, затримки p50/p95/avg, треки, `dropped_frames`, `panics_recovered`, лічильники ліній, `zones[]` (`zone_id`, `people`, `max`) |
| `GET /api/zones`, `PUT /api/zones` | Правила `{lines:[{id,a,b}], zones:[{id,polygon,dwell_seconds,max_people}]}`; PUT валідує (422 `invalid_rule`) і застосовує без перезапуску |
| `GET /api/heatmap/{id}.png\|.json` | Теплова карта |
| `GET /streams/{id}.mjpeg` | `multipart/x-mixed-replace` з рамками, ID, лініями, зонами |

Напрямок `line_cross`: для лінії A→B `in` — перетин у бік, де знакова відстань `cross(A,B,P)/|AB|` від'ємна (для вертикальної лінії зверху вниз — зліва направо).
Подія: `id, type, time, source_id, track_id, class, rule_id, direction, frame_seq, confidence, snapshot_path`.

Типи подій (`type`, `--alarm-on`):

| Тип | Коли виникає |
|---|---|
| `line_cross`, `zone_enter`, `zone_exit`, `dwell_exceeded` | лінії та зони |
| `hand_raised` | одна рука вище голови 1 с |
| `sos` | обидві руки вище голови 1 с |
| `hand_at_face` | кисть біля обличчя 3 с |
| `fall` | людина різко опинилась у горизонтальному положенні й лежить 2 с |
| `speed_exceeded` | швидкість понад `--speed-limit` px/с |
| `zone_crowded` | людей у зоні більше за `max_people` довше 1 с; `track_id` = 0 |

Жести потребують pose-моделі (`yolo11n-pose`). Без неї падіння визначається лише за пропорціями рамки.
