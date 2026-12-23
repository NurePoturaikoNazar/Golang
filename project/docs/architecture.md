# Архітектура: горутини і канали (REQ-CON-01)

```
                    ┌──────────────── на кожне джерело ────────────────────────────────────────────┐
 Source.Next ─▶ [captureLoop] ──Push──▶ DropQueue(cap 2, drop-oldest) ──▶ [worker 1..N] ──┐         │
                       │  (відкинуті seq → msg{skip})                     safeDetect+recover        │
                       └──────────────────────────────────────────────────────────────┐    │         │
                                                                         results chan ◀┴────┘         │
                                                                              │                      │
                                                                        [reorderLoop]  Reorder[T], тайм-аут 200 мс
                                                                              │ ordered chan(8)      │
                                                                         [tracker]  єдиний власник стану, без мютексів
                                                                              │ tracked chan(8)      │
                                                                        [analytics] Engine.Process → події
                                                          ┌───────────────────┼──────────────┐       │
                                                   render chan(1, drop)     m.events (Manager)  stats  │
                                                          │                       │                    │
                                                    [render] JPEG → Latest      └──────────┐          │
                    └───────────────────────────────────────────────────────────────────────│──────────┘
                                                                                      [fan-out] таймаут 2 с на sink
                                                                          ┌──────────┬──────┴─────┬─────────┐
                                                                    MemorySink    SQLiteSink     Hub (SSE)   LogSink
                                                                                  (батч 50/1 с)  Last-Event-ID
```

| Горутина | Кількість | Файл |
|---|---|---|
| captureLoop | 1 на джерело | [pipeline/source.go](../internal/pipeline/source.go) |
| worker детекції | `--workers` на джерело | `Source.worker` |
| reorder | 1 | `Source.reorderLoop`, [reorder.go](../internal/pipeline/reorder.go) |
| трекер | 1 (власник стану треків) | `startSource` |
| аналітика | 1 | `Source.analyze` |
| render, stats-FPS | по 1 | `startSource` |
| fan-out + по 1 на sink | 1 + N sinks | [manager.go](../internal/pipeline/manager.go) |
| SQLite batcher | 1 | [store/sqlite.go](../internal/store/sqlite.go) |
| webhook (якщо задано `--webhook`) | 1, власна черга 256 | [alarm/alarm.go](../internal/alarm/alarm.go) |
| HTTP: по горутині на запит; SSE і MJPEG завершуються при відключенні клієнта | | [server](../internal/server/server.go) |

**Правила.** Усі горутини пайплайну завершуються каскадом закриття каналів: скасування `ctx` → `Next` повертає помилку → `captureLoop` закриває чергу → воркери дренують її (скидаючи кадри) → `results` закрито → reorder робить `Flush` → трекер → аналітика → render. Жодна ланка не виходить раніше за свій вхідний канал, тому відправка в закритий канал неможлива. `Source.Stop` чекає `WaitGroup`.

**Drop-oldest.** `capture.DropQueue.Push` при повній черзі витягує найстаріший кадр; його `seq` передається reorder як `skip`, тож буфер не чекає на нього 200 мс.

**Тривога.** `alarm.Webhook` — ще одна реалізація `EventSink`. `Write` лише кладе подію в чергу, тому недоступна адреса не гальмує інші sinks. Знімок зберігає горутина аналітики до відправлення події, тож шлях у події завжди вказує на готовий файл.

**Аналіз поведінки.** `behavior.Engine` працює в тій самій горутині аналітики після `analytics.Engine`. Кожна поведінка — тип, що реалізує інтерфейс `Rule`; вони вбудовують `base` і перевизначають `Active`, а `fall` ще й `Forget`. `latch` перетворює умову кадру на одну подію: умова має протриматись `Hold()`, короткі пропуски детекції ігноруються.

**Паніки.** `safeDetect` перетворює паніку детектора на `errs.DetectError{Err: *panicError}`; воркер лишається живим, лічильник `panics_recovered` росте, зіпсований детектор закривається і створюється заново; >5 паник за хвилину → статус джерела `error`. Стек — тільки в лог (рівень ERROR), у відповіді API його немає.

**Трекер без мютексів.** `internal/track` не містить `sync.Mutex`: єдина горутина-власник передає назовні копії `Track`. Лічильники статистики — `atomic`; лічильники ліній в `analytics.Engine` читає API, тому там є один мьютекс (див. коментар у `engine.go`).
