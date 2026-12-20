# Club Voting API

REST API для электронного голосования студенческого клуба (билет №21).

## Описание проекта

**Цель.** Заменить голосование «поднятием рук» и чатами в мессенджерах прозрачным сервисом: председатель создаёт голосование, участники голосуют один раз, результаты считаются автоматически.

**Для кого.** Студенческие клубы и объединения; клиентом может быть веб-страница, бот или мобильное приложение.

**Какую задачу решает.** Создание голосований с дедлайном, управление вариантами ответа, приём голосов с защитой от повторного голосования и подсчёт результатов.

### Функции (пользовательские сценарии)

1. Председатель создаёт голосование с названием, описанием и временем окончания.
2. Председатель добавляет, переименовывает и удаляет варианты ответа (пока голосование открыто).
3. Участник голосует за вариант; повторный голос и голос после дедлайна отклоняются (`409`).
4. Любой желающий смотрит результаты: число голосов и процент по каждому варианту.
5. Председатель редактирует (пока открыто) и удаляет голосование.

### Почему Go

- Компилируется в один бинарник, быстро стартует, образ Docker маленький.
- В стандартной библиотеке есть HTTP-сервер с маршрутизацией по методам (`net/http`, Go 1.22), JSON, логирование (`log/slog`), встраивание файлов (`embed`) — минимум внешних зависимостей (только драйвер PostgreSQL `pgx`).
- Интерфейсы в Go неявные, поэтому слои легко разделять и подменять фейками в тестах.
- Горутины удобны, когда много участников голосуют одновременно.

### Участники и роли

| Участник | Роль |
| --- | --- |
| _ФИО 1_ | _например: архитектура, сервисный слой, тесты_ |
| _ФИО 2_ | _например: БД и репозитории, HTTP-слой, документация_ |

## Архитектура

```
HTTP (internal/handler)  ->  бизнес-логика (internal/service)  ->  данные (internal/repository)  ->  PostgreSQL
        DTO (internal/dto)          сущности (internal/model)         интерфейсы + pgx
```

- Хендлеры не содержат SQL и бизнес-правил, только разбор запроса и формирование ответа.
- Сервис зависит от **интерфейсов** репозиториев; зависимости передаются в `service.New(...)` из `main.go`.
- DTO (запросы/ответы) отделены от сущностей БД (`model`).
- Все обращения к БД асинхронны с точки зрения запроса: используется `context.Context` из `http.Request`, при отмене запроса отменяется и SQL.
- Ошибки: слои возвращают типизированные `apperr`, единая функция `writeError` превращает их в `400 / 404 / 409 / 500` с одним форматом тела `{"error": {"code", "message"}}`. Паника перехватывается middleware и тоже даёт `500`.

## База данных

Таблицы `votings` 1—N `options`, `votings` 1—N `votes`, `options` 1—N `votes` (внешние ключи, `ON DELETE CASCADE`). Ограничение `UNIQUE (voting_id, voter_id)` гарантирует один голос на участника даже при гонке запросов. Схема создаётся SQL-миграцией `migrations/001_init.sql`, которая автоматически применяется при старте сервиса.

## Запуск

Требования: Go 1.22+, PostgreSQL 14+ (или Docker).

### Через Docker Compose

```bash
cp .env.example .env        # задайте POSTGRES_PASSWORD
docker compose up --build
```

### Локально

```bash
cp .env.example .env
go mod tidy                 # создаст go.sum и скачает зависимости
export DATABASE_URL="postgres://clubvoting:change_me@localhost:5432/clubvoting?sslmode=disable"
go run ./cmd/server
```

Swagger UI: <http://localhost:8080/swagger>, спецификация: `/openapi.yaml`, проверка: `/health`.

## Примеры запросов

```bash
# создать голосование
curl -i -X POST localhost:8080/api/votings -H 'Content-Type: application/json' \
  -d '{"title":"Выбор председателя","description":"Весна 2027","endsAt":"2027-01-15T18:00:00Z"}'

# добавить варианты
curl -X POST localhost:8080/api/votings/1/options -H 'Content-Type: application/json' -d '{"title":"Кандидат А"}'
curl -X POST localhost:8080/api/votings/1/options -H 'Content-Type: application/json' -d '{"title":"Кандидат Б"}'

# проголосовать
curl -X POST localhost:8080/api/votings/1/votes -H 'Content-Type: application/json' \
  -d '{"optionId":1,"voterId":"student-017"}'

# результаты
curl localhost:8080/api/votings/1/results

# ошибки: повторный голос -> 409, неверные данные -> 400, нет голосования -> 404
curl -i -X POST localhost:8080/api/votings/1/votes -H 'Content-Type: application/json' -d '{"optionId":1,"voterId":"student-017"}'
curl -i -X POST localhost:8080/api/votings -H 'Content-Type: application/json' -d '{"title":"ab"}'
curl -i localhost:8080/api/votings/9999
```

## Эндпоинты

| Метод | URL | Ответ |
| --- | --- | --- |
| POST | `/api/votings` | 201 + Location |
| GET | `/api/votings`, `/api/votings/{id}` | 200 |
| PUT | `/api/votings/{id}` | 200 |
| DELETE | `/api/votings/{id}` | 204 |
| POST | `/api/votings/{id}/options` | 201 + Location |
| GET | `/api/votings/{id}/options` | 200 |
| PUT / DELETE | `/api/votings/{id}/options/{optionId}` | 200 / 204 |
| POST | `/api/votings/{id}/votes` | 201 |
| GET | `/api/votings/{id}/results` | 200 |

## Тесты

```bash
go test ./...
```

Модульные тесты бизнес-логики (`internal/service`) работают на in-memory фейках репозиториев и не требуют БД: валидация, успешное голосование и подсчёт процентов, повторный голос, голосование после дедлайна, вариант из чужого голосования.

## Структура

```
cmd/server        точка входа, сборка зависимостей
internal/handler  HTTP, middleware, единая обработка ошибок
internal/service  бизнес-логика и тесты
internal/repository  интерфейсы и реализация на pgx
internal/model, dto, apperr, config
migrations        SQL-схема
api               OpenAPI-спецификация
```
