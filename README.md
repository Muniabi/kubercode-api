# KuberCode API

Backend платформы: **api.kubercode.ru**

Стек: **Go + Gin + MongoDB**.

## Требования

- Go 1.24+
- Docker (для MongoDB)

## MongoDB (Docker) + Compass

```bash
cd kubercode-api
docker compose up -d
```

Контейнер слушает **`localhost:27018`** (внутри контейнера `27017`, порт сдвинут чтобы не конфликтовать с локальным Mongo).

### Подключение в MongoDB Compass

1. Открой **MongoDB Compass**
2. New Connection → URI: `mongodb://127.0.0.1:27018`
3. **Connect**
4. БД **`kubercode`** появится после первого запуска API (или создай вручную: Create Database → `kubercode`)
5. Коллекции: `users`, `refresh_tokens`

## Команды

```bash
# зависимости
go mod tidy

# разработка (читает .env через godotenv)
go run ./cmd/api

# сборка
go build -o bin/api.exe ./cmd/api
./bin/api.exe
```

Порт по умолчанию: `http://localhost:4000`

## Env

Скопируйте `.env.example` → `.env`:

| Переменная | Пример | Описание |
|------------|--------|----------|
| `PORT` | `4000` | порт HTTP |
| `CORS_ORIGINS` | `http://localhost:3001,http://localhost:3002` | origins |
| `MONGODB_URI` | `mongodb://127.0.0.1:27018` | Mongo |
| `MONGODB_DB` | `kubercode` | имя БД |
| `JWT_ACCESS_SECRET` | … | секрет access JWT |
| `JWT_REFRESH_SECRET` | … | секрет refresh (ротация) |
| `ACCESS_TTL` | `1h` | TTL access |
| `REFRESH_TTL` | `168h` | TTL refresh (7 дней) |
| `COOKIE_SECURE` | `false` | `true` только за HTTPS |

## Эндпоинты

| Метод | Путь | Описание |
|-------|------|----------|
| GET | `/` | info |
| GET | `/health` | healthcheck |
| POST | `/v1/auth/register` | регистрация (cookie + `access_token` в JSON) |
| POST | `/v1/auth/login` | вход |
| POST | `/v1/auth/logout` | выход + revoke refresh |
| POST | `/v1/auth/refresh` | ротация токенов |
| GET | `/v1/me` | текущий пользователь (Bearer или access cookie) |
| GET | `/v1/tracks` | stub |

## Структура

```
cmd/api/              # точка входа
internal/config/      # env
internal/db/          # Mongo
internal/auth/        # JWT, cookies, password
internal/models/      # User, RefreshToken
internal/handlers/    # auth handlers
internal/server/      # Gin router
docker-compose.yml    # Mongo на :27018
```
