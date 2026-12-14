# workshop-desk

Внутренний стол заявок цеха: REST API и HTML-панель. Go, реляционная БД, транзакции, журнал событий.

![список заявок](docs/list.png)

![карточка заявки](docs/ticket.png)

Заявка не «магия»: номер `ZD-0001`, статусы `new / in_progress / done / cancelled`. Закрытую и отменённую повторно не двигаем (409).

## Стек

- Go 1.22, `net/http`, `html/template`, `database/sql`
- SQLite (запуск без Docker)
- PostgreSQL 16: DDL в `schema.postgres.sql`, сервис в `docker-compose.yml`
- Docker Compose: приложение + Postgres

## Запуск без Docker

```
go run ./cmd/server
```

Браузер: http://127.0.0.1:8080

REST:

```
GET  /health
GET  /api/v1/tickets?status=new&shop=Цех%204
POST /api/v1/tickets
GET  /api/v1/tickets/{id}
POST /api/v1/tickets/{id}/status   {"status":"in_progress"}
```

Опционально `WEBHOOK_URL` — POST JSON при создании и смене статуса.

## Docker

```
docker compose up --build
```

Postgres поднимается с той же схемой (`tickets`, `ticket_events`, индексы по `status`, `shop`, `created_at`). Приложение в этом контуре пишет в SQLite-файл на volume, чтобы панель открылась без DSN-диалекта. Схему Postgres можно смотреть и крутить отдельно: `localhost:5432`, user/pass/db `desk/desk/workshop`.

## Модель

Создание заявки в одной транзакции: insert, номер `ZD-{id}`, событие `created`. Смена статуса — update + строка в `ticket_events`.

## Тесты

```
go test ./...
```
