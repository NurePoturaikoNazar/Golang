# Сценарій демонстрації (захист)

1. **Сервер:** `.\lookout.exe run --demo-panic-on-frame 100` (термінал A).
2. **Веб:** відкрийте `http://127.0.0.1:8080` — рамки з ID, лічильники, таблиця подій оновлюється через SSE.
3. **CLI** (термінал B): `.\lookout.exe stats`, `.\lookout.exe events --type line_cross` — перетини лінії `gate` з'являються і в UI, і в CLI.
4. **Паніка (REQ-ERR-05):** приблизно на 7-й секунді (кадр 100 при 15 FPS) у терміналі A з'являється `level=ERROR msg="паніка в детекторі перехоплена" … seq=100` зі стеком; у `stats` `ПАНІК = 1`, потік не зупиняється. Перемикач `--demo-panic-on-frame N` змушує `MockDetector` панікувати на кадрі N; воркер лишається живим, а зіпсований детектор замінюється новим.
5. **Тривога (REQ-EXT-09, EXT-11):** `lookout run --snapshots snapshots` — коли об'єкт входить у зону або стоїть у ній понад 3 с, у веб-інтерфейсі з'являється банер `ALARM` зі знімком. Кнопка `ALARM SOUND` вмикає звук.
6. **Аналіз поведінки (REQ-EXT-12…16), без камери:** `lookout run --sources synthetic:pose=1 --zones testdata/demo/behavior.json --speed-limit 100 --snapshots snapshots`. Фігурка ліворуч за 26 с піднімає одну руку, дві руки (`sos`), тримає руку біля обличчя і падає (`fall`); праворуч у зоні більше людей, ніж дозволено. З `--privacy on` голови пікселізовано на відео й знімках.
7. **ШІ-тести:** `.\lookout.exe gen-tests --list-pending`, прийняти сценарій `--accept SCN-01 --by "ПІБ"`, потім `go test ./internal/track -run TestAIScenarios -v` (див. [ai-testing.md](ai-testing.md)).
8. **Архітектура:** [architecture.md](architecture.md).
9. **Продуктивність:** `.\lookout.exe bench`, `.\lookout.exe bench --eval` ([bench.md](bench.md)).
10. **Завершення:** `Ctrl+C` у терміналі A — сервер зупиняється за секунди (до 5 с очікування активних запитів), sinks закриваються, SQLite скидає буфер.
