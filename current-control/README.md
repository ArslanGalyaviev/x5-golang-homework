# Сервис заказов

REST API на Go для создания, получения заказов, изменения статусов и просмотра истории. Рабочее хранилище — PostgreSQL. In-memory репозиторий используется в тестах.

## Запуск

Требуются Go 1.22+, PostgreSQL и клиент psql. Из корня проекта:

```bash
sudo -u postgres psql
```

В psql (однократно, если такой роли и баз ещё нет):

```sql
CREATE ROLE orders LOGIN PASSWORD 'orders';
CREATE DATABASE orders OWNER orders;
CREATE DATABASE orders_test OWNER orders;
\q
```

```bash
cp .env.example .env
set -a
source .env
set +a
go mod tidy
make migrate-up
go run ./cmd/api
```

Сервер: http://localhost:8080. Swagger UI: http://localhost:8080/swagger/index.html (требуется интернет для загрузки UI). Спецификация: `/swagger/doc.json`.

Переменные окружения: `HTTP_ADDR` — адрес HTTP-сервера (по умолчанию :8080); `DATABASE_URL` — строка подключения к рабочей БД; `TEST_DATABASE_URL` — URL отдельной тестовой БД. Значения из `.env.example` предназначены только для локального запуска. Реальные пароли не коммитятся. Go не загружает `.env` автоматически: используйте `source` как показано выше.

## Миграции

`make migrate-up` создаёт три таблицы с первичными и внешними ключами, NOT NULL, CHECK и индексами по `order_id`. Повторный запуск безопасен. SQL-файлы `001_init.up.sql` и `001_init.down.sql` лежат в `internal/repository`. `make migrate-down` удаляет таблицы и **все заказы**; выполняйте только в тестовой БД или когда данные не нужны. Обе миграции транзакционные.

## API

| Метод | Путь | Успех |
|---|---|---|
| GET | /health | 200 |
| POST | /api/v1/orders | 201 |
| GET | /api/v1/orders | 200 |
| GET | /api/v1/orders/{id} | 200 |
| PATCH | /api/v1/orders/{id}/status | 200 |
| GET | /api/v1/orders/{id}/history | 200 |

```bash
curl http://localhost:8080/health
curl -X POST http://localhost:8080/api/v1/orders -H 'Content-Type: application/json' -d '{"items":[{"name":"Keyboard","quantity":2,"price":500000}]}'
curl http://localhost:8080/api/v1/orders
curl http://localhost:8080/api/v1/orders/1
curl -X PATCH http://localhost:8080/api/v1/orders/1/status -H 'Content-Type: application/json' -d '{"status":"processing"}'
curl http://localhost:8080/api/v1/orders/1/history
```

В примерах замените `1` на ID из ответа создания.

## Бизнес-логика и архитектура

`handler → service → order.Repository → PostgreSQL`. Handler проверяет JSON и ID, формирует HTTP-ответы; service валидирует позиции, считает стоимость в копейках и проверяет переходы статусов; repository работает с данными. Начальный статус — `new`. Разрешены `new → processing/cancelled`, `processing → completed/cancelled`. `completed` и `cancelled` — конечные. Ошибки: 400 (входные данные), 404 (нет заказа), 409 (недопустимый переход или конкурентное изменение), 500 (внутренняя ошибка). Формат: `{"error":"...","code":"..."}`.

Создание заказа, позиций и первой записи истории — одна транзакция. Изменение статуса и добавление истории — вторая транзакция. `SELECT ... FOR UPDATE` блокирует только нужный заказ, проверка предыдущего статуса защищает от устаревшего обновления. При ошибке транзакция откатывается. Чтение заказа и связанных данных выполняется одним SQL-запросом. Контекст HTTP передаётся до БД; каждая операция репозитория ограничена 3 секундами. Пул: до 10 соединений. При SIGINT/SIGTERM сервер перестаёт принимать запросы, ждёт до 10 секунд, затем закрывает соединения с БД. Логи JSON через slog, recovery middleware и request ID сохранены.

## Проверки

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
make cover
```

Модульные тесты service и memory, API-тесты через httptest, интеграционный тест SQL-репозитория, миграций, транзакций, отмены контекста и конкурирующих обновлений. Если `TEST_DATABASE_URL` отсутствует, интеграционный тест пропускается; для обязательной проверки загрузите `.env` как выше и выполните:

```bash
go test -v ./internal/repository -run TestPostgres -count=1
```

Интеграционный тест создаёт и удаляет собственную временную схему; рабочие таблицы не затрагиваются. Для Swagger используется существующий встроенный JSON, при изменениях API обновляйте `docs/swagger.json` вручную.
