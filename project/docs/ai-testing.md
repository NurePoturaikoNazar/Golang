# Тестування з використанням ШІ (REQ-AI-01…08)

**Підхід:** ШІ генерує кандидатів у тестові сценарії трекера, людина вирішує, які приймати. Прийняті сценарії виконуються офлайн, без мережі й ключа.

## Схема підключення

```
Rules/requirements/03-tracking.md ─┐  ai.ExtractRequirement("REQ-TRK-04")
структури Detection/Track           ├─▶ lookout gen-tests ─▶ POST https://api.anthropic.com/v1/messages
JSON-схема сценарію (system prompt) ─┘        │     (x-api-key з ANTHROPIC_API_KEY, anthropic-version 2023-06-01)
                                              ▼
                             текст відповіді → ai.CleanJSON (прибирає ```json) → строгий розбір
                                              │            (DisallowUnknownFields + Validate)
                      ┌───────────────────────┴───────────────────────┐
                      ▼                                               ▼
        testdata/ai/REQ-…-AI-NN.json (status: pending)      відхилено валідацією → stderr + AI_LOG.md
        testdata/ai/_raw/ (запит і відповідь, без ключа)
                      │  людина: lookout gen-tests --list-pending / --accept ID --by "ПІБ" / --reject
                      ▼
        go test ./internal/track -run TestAIScenarios   (лише accepted; SORT і ByteTrack)
```

Код: [internal/ai](../internal/ai) (схема й валідація — `scenario.go`, клієнт і генератор — `client.go`, виконавець — `run.go`), команда — [internal/app/gentests.go](../internal/app/gentests.go), тест — [internal/track/ai_scenarios_test.go](../internal/track/ai_scenarios_test.go).

Гарантії: без `ANTHROPIC_API_KEY` команда завершується з `ErrInvalidConfig`; відповідь ШІ завжди перетворюється на `pending` з порожнім `reviewed_by` (навіть якщо ШІ написав `accepted`); `Validate` відхиляє `accepted` без `reviewed_by`; `pending` і `rejected` не запускаються; `--explain ID` лише пише підказку в `_explain/` і статус не змінює.

## Формат запиту й відповіді

Запит (поле `messages[0].content` складається з тексту вимоги, структур і побажання «N сценаріїв»; ключ у тіло не потрапляє):

```json
{"model":"claude-sonnet-5-5","max_tokens":16000,"system":"Ти допомагаєш тестувати трекер…","messages":[{"role":"user","content":"Вимога:\n### REQ-TRK-04 …"}]}
```

Очікувана відповідь — масив сценаріїв, наприклад:

```json
{"id":"SCN-04","name":"Зникнення довше за max_age = 5: новий ID","category":"occlusion","status":"pending",
 "config":{"max_age":5,"min_hits":3},"frames":[{"dets":[{"class":"person","conf":0.9,"x":200,"y":150,"w":50,"h":100}]}, …],
 "expect":{"min_ids":2,"max_ids":2,"classes":["person"]}}
```

## Приклад відхиленого сценарію

Сценарій з `"w": -10` (від'ємна ширина) відхиляється `Validate` з повідомленням «розмір рамки має бути > 0»; те саме — зайве поле, порожній `frames`, NaN поза категорією `invalid_input`, `conf > 1` (тест `TestValidationRejectsBad`).

## Покриття категорій (REQ-AI-05) і метрики

| Категорія | Сценарії | Кількість |
|---|---|---|
| crossing (перетин траєкторій) | SCN-01, SCN-02 | 2 |
| occlusion (зникнення й повернення) | SCN-03, SCN-04 | 2 |
| fast_motion | SCN-05, SCN-06 | 2 |
| empty_frames | SCN-07, SCN-08, SCN-11 | 3 |
| same_point_classes | SCN-09 | 1 |
| invalid_input (NaN, від'ємна ширина) | SCN-10 | 1 |

**Чесний стан метрик.** Виклик Anthropic API через `gen-tests` у ході розробки **не виконувався** (у сесії не було ключа), тому «згенеровано через API / прийнято / відхилено» = 0 / 0 / 0. 11 сценаріїв вище створив агент Claude Code вручну (запис у [AI_LOG.md](../AI_LOG.md)); усі мають статус `pending`, і до їх приймання людиною `TestAIScenarios` нічого не запускає. Пробний прогін без приймання: `$env:LOOKOUT_AI_INCLUDE_PENDING=1; go test ./internal/track -run TestAIScenarios -v` — усі 22 підтести (11 сценаріїв × SORT/ByteTrack) пройшли. Сам виконавець сценаріїв перевіряється `TestAIScenarioRunnerSelfCheck`. Приймання: `lookout gen-tests --accept all --by "ПІБ"`.

## Висновок про користь і обмеження

Корисно: ШІ швидко пропонує крайові випадки (порожні кадри, однакові рамки різних класів), які легко пропустити. Обмеження: очікування (кількість ID) часто залежить від параметрів трекера, тож модель може помилятись у передбаченні — саме тому потрібен людський перегляд і запуск на реальному трекері перед `accepted`. Інший ризик — тест, підігнаний під поточну поведінку; для цього `--explain` лише радить, але не змінює статус.
