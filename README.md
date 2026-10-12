# smart-notes

Бэкенд MyArtiFact — заметки с knowledge-graph (Telegram mini-app `app.myartifact.ru`).

## Архитектура

```
mini-app ──► smart-notes (этот сервис, Go/Gin)
              ├─► Postgres (users, notes, files, graph view, product_events)
              ├─► S3/Garage (файлы по ключу userID/fileID)
              ├─► Kafka/Redpanda ──► graphiti (Python, Neo4j) ──► notes.graph.results ──► consumer
              ├─► Centrifugo (ws-пуши статусов)
              └─► /metrics (Prometheus), request_dump → Loki, OTEL → Tempo
```

- `cmd/server` — HTTP API (auth через Telegram initData → JWT)
- `cmd/consumer` — консьюмер `notes.graph.results` (лейблы/факты → PG)
- `cmd/migration` — golang-migrate
- `internal/{transport,service,storage,domain}` — слои; `internal/service/events` — продуктовые события (DAU/MAU, tool calls) в `product_events`

## Запуск

```bash
cp .env.example .env   # PG/S3/Kafka/Graphiti/Centrifugo URL'ы
make migrate           # миграции
make run               # server на :8080
make consumer          # consumer
```

## Тесты и нагрузка

```bash
make test lint build
k6 run -e BASE_URL=... -e TOKEN=... -e RPS=10 loadtest/notes.js
```

## Аналитика

`product_events`: app_opened, user_registered, note_created, agent_message, llm_call (latency, sources), file_uploaded — дашборд Grafana `product` в infrastructure/observability.
