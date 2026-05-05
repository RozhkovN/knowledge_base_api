# baza_api

Бэкенд на Go для базы знаний с иерархией:

- `Направление -> Специализация -> Семестр -> Дисциплина -> Компетенция`
- PostgreSQL через `pgx/v5`
- CRUD-операции для всех сущностей
- Пакетная загрузка (`/bulk`)
- Импорт всей иерархии одним запросом (`/api/v1/import/hierarchy`)

## 1) Запуск в Docker (рекомендуется для сервера)

В проекте уже есть `Dockerfile` и `docker-compose.yml`, внутри поднимаются:

- `frontend` — UI на порту `3900` (через Nginx)
- `api` — Go backend на порту `8900`
- `postgres` — PostgreSQL 16 с volume для сохранения данных

### Команды

```bash
cp .env.example .env
# при необходимости отредактируй логин/пароль/порты в .env
docker compose up -d --build
```

Проверка:

```bash
curl http://localhost:8900/health
```

Фронтенд:

```bash
open http://localhost:3900
```

По умолчанию значения берутся из `.env`:

- `APP_PORT`
- `FRONTEND_PORT`
- `POSTGRES_PORT`
- `POSTGRES_DB`
- `POSTGRES_USER`
- `POSTGRES_PASSWORD`

Остановка:

```bash
docker compose down
```

Остановка с удалением данных БД:

```bash
docker compose down -v
```

## 2) Локальный запуск без Docker

```bash
cd backend
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/baza?sslmode=disable'
export PORT=8900
go run ./cmd/server
```

## 3) Скрипт Excel -> JSON

Скрипт читает Excel и собирает JSON для импорта в API.

Из корня репозитория (файл Excel лежит рядом с папкой `backend`):

```bash
cd backend && go run ./cmd/xlsx2json -in "../проект_таблицы_2.xlsx" -out "../import_payload.json"
```

## 4) Импорт JSON в БД через ручку

```bash
curl -X POST http://localhost:8900/api/v1/import/hierarchy \
  -H 'Content-Type: application/json' \
  --data @import_payload.json
```

---

## 5) API для фронтенда

Базовый URL:

`http://localhost:8900/api/v1`

### Общие коды ответов

- `200` — успешно
- `201` — создано
- `400` — ошибка валидации / неверный JSON
- `404` — не найдено
- `409` — дубль (нарушение уникальности)
- `500` — внутренняя ошибка сервера

### 5.1 Служебные ручки

#### `GET /health`
Проверка, что API жив.

Ответ:

```json
{ "ok": true }
```

#### `GET /api/v1/tree`
Возвращает всю иерархию целиком (направления -> специализации -> семестры -> дисциплины -> компетенции).
Удобно для первичной загрузки данных на фронте.

#### `POST /api/v1/import/hierarchy`
Импорт всей иерархии одним запросом.  
Работает как upsert: если сущность уже есть, она обновится, дублей не будет.

Пример тела:

```json
{
  "directions": [
    {
      "name": "ИБАС",
      "specializations": [
        {
          "name": "Специализация 1",
          "semesters": [
            {
              "number": 1,
              "disciplines": [
                {
                  "name": "Дисциплина",
                  "annotation": "Аннотация",
                  "description": "Описание",
                  "competencies": [
                    {
                      "code": "ОПК-1",
                      "competenceType": 0,
                      "description": "Описание компетенции",
                      "knowledge": "Что должен знать",
                      "skills": "Что должен уметь",
                      "ownership": "Чем должен владеть"
                    }
                  ]
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
```

Где `competenceType`:

- `0` — ОПК
- `1` — УК
- `2` — ПК

---

### 5.2 Ручки сущностей (CRUD + bulk)

Для каждой сущности доступны одинаковые маршруты:

- `GET /<entity>` — список
- `POST /<entity>` — создать одну запись
- `POST /<entity>/bulk` — пакетная загрузка (upsert, без дублей)
- `GET /<entity>/{id}` — получить одну запись
- `PUT /<entity>/{id}` — обновить запись
- `DELETE /<entity>/{id}` — удалить запись

Сущности:

- `/directions`
- `/specializations`
- `/semesters`
- `/disciplines`
- `/competencies`

Ниже — форматы тел для `POST`, `PUT`, `POST /bulk`.

---

### 5.3 Форматы JSON по сущностям

#### Направление (`/directions`)

Создать/обновить:

```json
{
  "name": "ИБАС"
}
```

`POST /directions/bulk`:

```json
[
  { "name": "ИБАС" },
  { "name": "БИТ" }
]
```

#### Специализация (`/specializations`)

Создать/обновить:

```json
{
  "directionId": "uuid",
  "name": "КЭ"
}
```

`POST /specializations/bulk`:

```json
[
  { "directionId": "uuid", "name": "КЭ" }
]
```

#### Семестр (`/semesters`)

Создать/обновить:

```json
{
  "specializationId": "uuid",
  "number": 1
}
```

`POST /semesters/bulk`:

```json
[
  { "specializationId": "uuid", "number": 1 }
]
```

#### Дисциплина (`/disciplines`)

Создать/обновить:

```json
{
  "semesterId": "uuid",
  "name": "Основы ИБ",
  "annotation": "Краткая аннотация",
  "description": "Подробное описание дисциплины"
}
```

`POST /disciplines/bulk`:

```json
[
  {
    "semesterId": "uuid",
    "name": "Основы ИБ",
    "annotation": "Краткая аннотация",
    "description": "Подробное описание"
  }
]
```

#### Компетенция (`/competencies`)

Создать/обновить:

```json
{
  "disciplineId": "uuid",
  "code": "ОПК-1",
  "competenceType": 0,
  "description": "Описание компетенции",
  "knowledge": "Знания",
  "skills": "Умения",
  "ownership": "Владения"
}
```

`POST /competencies/bulk`:

```json
[
  {
    "disciplineId": "uuid",
    "code": "ОПК-1",
    "competenceType": 0,
    "description": "Описание компетенции",
    "knowledge": "Знания",
    "skills": "Умения",
    "ownership": "Владения"
  }
]
```

---

## 6) Что защищает от дублей

На уровне БД стоят уникальные ограничения:

- направление: уникальное `name`
- специализация: уникально `(direction_id, name)`
- семестр: уникально `(specialization_id, number)`
- дисциплина: уникально `(semester_id, name)`
- компетенция: уникально `(discipline_id, code)`

Плюс в `/bulk` и `/import/hierarchy` используется upsert-логика.
