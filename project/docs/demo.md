# Сценарій демонстрації (захист)

1. **Сервер:** `.\lookout.exe run --demo-panic-on-frame 100` (термінал A).
2. **Веб:** відкрийте `http://127.0.0.1:8080` — рамки з ID, лічильники, таблиця подій оновлюється через SSE.
3. **CLI** (термінал B): `.\lookout.exe stats`, `.\lookout.exe events --type line_cross` — перетини лінії `gate` з'являються і в UI, і в CLI.
4. **Паніка (REQ-ERR-05):** приблизно на 7-й секунді (кадр 100 при 15 FPS) у терміналі A з'являється `level=ERROR msg="паніка в детекторі перехоплена" … seq=100` зі стеком; у `stats` `ПАНІК = 1`, потік не зупиняється. Перемикач `--demo-panic-on-frame N` змушує `MockDetector` панікувати на кадрі N; воркер лишається живим, а зіпсований детектор замінюється новим.
5. **ШІ-тести:** `.\lookout.exe gen-tests --list-pending`, прийняти сценарій `--accept SCN-01 --by "ПІБ"`, потім `go test ./internal/track -run TestAIScenarios -v` (див. [ai-testing.md](ai-testing.md)).
6. **Архітектура:** [architecture.md](architecture.md).
7. **Продуктивність:** `.\lookout.exe bench`, `.\lookout.exe bench --eval` ([bench.md](bench.md)).
8. **Завершення:** `Ctrl+C` у терміналі A — сервер зупиняється за секунди (до 5 с очікування активних запитів), sinks закриваються, SQLite скидає буфер.
