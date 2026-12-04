# KLIEN-SERVER-T05 — Incident Tracker API (Gin + GORM + PostgreSQL + JWT)

Практична робота № 5. **Розробка REST-сервісу на базі фреймворку Gin та СУБД PostgreSQL.**

REST-сервіс обліку технічних інцидентів та аварій: інженери реєструються, входять і отримують JWT,
створюють інциденти (прив'язуються до автора), змінюють їхній статус і видаляють власні записи.
Перегляд інцидентів — публічний. Документація OpenAPI генерується з анотацій і доступна у Swagger UI.

```
 клієнт (curl / Postman / Swagger UI)
        │  HTTP JSON, Authorization: Bearer <JWT>
        ▼
 ┌──────────────────────── Gin (:8080) ─────────────────────────┐
 │ Logger + Recovery                                            │
 │ /api/v1/auth/register, /auth/login         ── публічні       │
 │ GET /api/v1/incidents, /incidents/:id      ── публічні       │
 │ AuthMiddleware (HS256) ─▶ c.Set("userID")                    │
 │ POST /incidents, PATCH /:id/status, DELETE /:id ── захищені  │
 │ /swagger/*any                                                │
 └──────────────┬───────────────────────────────────────────────┘
                │ GORM (pgx)
                ▼
         PostgreSQL 16 (Docker, :5437) — таблиці users, incidents
```

## Структура проєкту

| Шлях | Вміст |
|------|-------|
| `main.go` | точка входу: конфігурація, підключення до БД, міграції, `http.Server` з тайм-аутами, graceful shutdown; загальні анотації Swagger (`@title`, `@BasePath`, `@securityDefinitions.apikey BearerAuth`) |
| `internal/config` | читання змінних середовища (`APP_ADDR`, `DB_*`, `JWT_SECRET`, `JWT_TTL`), перевірка довжини секрету |
| `internal/database` | `Connect` — `gorm.Open(postgres.Open(dsn))` + налаштування пулу + `PingContext`; `Migrate` — `AutoMigrate(&User{}, &Incident{})` |
| `internal/model` | GORM-моделі `User` (`uniqueIndex` на email, `PasswordHash` з `json:"-"`) і `Incident` (FK `user_id` → `users.id`, `ON DELETE CASCADE`) |
| `internal/dto` | вхідні DTO з тегами `binding` (`CreateIncidentDTO`, `UpdateStatusDTO`, `RegisterDTO`, `LoginDTO`, фільтри списку) та структури відповідей |
| `internal/auth` | `TokenManager`: випуск і перевірка JWT (HS256, `exp`, `iat`, `sub`, `userID`) |
| `internal/middleware` | `AuthMiddleware(secretKey string) gin.HandlerFunc` |
| `internal/handler` | обробники `AuthHandler`, `IncidentHandler`, перетворення помилок валідатора на перелік полів, `NewRouter` |
| `docs/` | згенеровані `swag init` файли `docs.go`, `swagger.json`, `swagger.yaml`; `docs/screenshots` — скриншоти |
| `scripts/demo.sh` | демонстраційний сценарій на `curl` |
| `docker-compose.yml` | PostgreSQL 16 для розробки |
| `*_test.go` | модульні тести JWT і middleware + інтеграційні тести API зі справжньою PostgreSQL |

## Реалізація рівнів

### Рівень 1 — Gin, PostgreSQL, валідація DTO
- `database.Connect` відкриває з'єднання і **перевіряє** його через `Ping`; при недоступній БД сервіс завершується з помилкою,
  а не стартує «напівживим». Пул: 25 відкритих / 5 простоюючих з'єднань.
- Модель `Incident`: `ID`, `Title` (`size:100`), `Description` (`text`), `Priority`, `Status` (`default:'open'`), `UserID`, `CreatedAt`.
- `CreateIncidentDTO`: `title` — `required,min=3,max=100`; `description` — `required`; `priority` — `required,oneof=low medium high critical`.
- `POST /api/v1/incidents` → `c.ShouldBindJSON` → `400` з переліком полів або `201` + створений запис (і заголовок `Location`).
- `GET /api/v1/incidents` → `db.Find(&incidents)` → `200`. Додатково: фільтри `?priority=` і `?status=` (теж валідуються), сортування від нових до старих.
- Валідатор налаштовано повертати JSON-імена полів, тож помилка виглядає так:
  ```json
  {"error":"Validation failed","fields":{"description":"field is required","priority":"must be one of: low, medium, high, critical"}}
  ```
  Окремо обробляються порожнє тіло, некоректний JSON і невірний тип поля (`"title": 1`).

### Рівень 2 — CRUD і автентифікація
- `GET /incidents/:id` → `db.First` → `200` / `404`; нечисловий або нульовий `id` → `400`.
- `PATCH /incidents/:id/status` — `UpdateStatusDTO` з `oneof=open in_progress resolved closed`; повертає актуальний стан, `404` якщо запису немає.
- `DELETE /incidents/:id` → `204 No Content` (порожнє тіло).
- `User`: `Email` з `uniqueIndex;not null`, `PasswordHash` з `json:"-"` — геш ніколи не потрапляє у відповідь.
- `POST /auth/register`: `email` — `required,email`; `password` — `required,min=6,max=72` (72 байти — межа bcrypt).
  Пароль гешується `bcrypt.GenerateFromPassword(…, bcrypt.DefaultCost)`; email нормалізується до нижнього регістру;
  повторний email → `409 Conflict` (через `TranslateError` GORM перетворює помилку унікального індексу PostgreSQL на `gorm.ErrDuplicatedKey`).
- `POST /auth/login`: пошук за email → `bcrypt.CompareHashAndPassword` → `{"token": "...", "expires_at": "..."}` (24 год).
  Невірний пароль і неіснуючий email дають **однакову** відповідь `401 Invalid email or password`, а для неіснуючого email
  bcrypt усе одно виконується з фіктивним гешем — за часом відповіді не можна дізнатися, чи зареєстрована адреса.

### Рівень 3 — JWT Middleware і Swagger UI
- `AuthMiddleware(secretKey)`:
  1. читає `Authorization`, вимагає префікс `Bearer `;
  2. `jwt.ParseWithClaims` з `WithValidMethods([]string{"HS256"})` (захист від `alg: none` і підміни алгоритму),
     `WithExpirationRequired()` (токен без `exp` не приймається), перевіркою підпису та `iat`;
  3. при будь-якій помилці — `c.AbortWithStatusJSON(401, {"error":"Unauthorized access"})` + `WWW-Authenticate: Bearer`;
  4. при успіху — `c.Set("userID", claims.UserID)` і `c.Next()`.
- Маршрути: публічні — `POST /auth/register`, `POST /auth/login`, `GET /incidents`, `GET /incidents/:id`;
  захищені (група з middleware, 4 handlers у логах Gin) — `POST /incidents`, `PATCH /incidents/:id/status`, `DELETE /incidents/:id`.
- Створений інцидент отримує `user_id` автентифікованого інженера.
- **Авторизація на рівні ресурсу:** статус може змінювати будь-який інженер (типовий процес передачі інциденту між змінами),
  а видаляти — лише автор (`403 Forbidden` для чужого). Перевірка власника виконується в самому `DELETE … WHERE id = ? AND user_id = ?`,
  тому між перевіркою та видаленням немає гонки.
- Swagger: анотації над `main()` і над кожним обробником (`@Summary`, `@Tags`, `@Accept`, `@Produce`, `@Param`, `@Success`,
  `@Failure`, `@Security BearerAuth`), роут `r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))`.
  Увімкнено `PersistAuthorization`, тож токен з «Authorize» не зникає після перезавантаження сторінки.

### Інженерні деталі
- `http.Server` з `ReadHeaderTimeout`/`ReadTimeout`/`WriteTimeout`/`IdleTimeout` (захист від Slowloris) і graceful shutdown по `SIGINT`/`SIGTERM`.
- Внутрішні помилки БД логуються на сервері, а клієнт отримує лише `500 Internal server error` без деталей.
- Усі запити до БД виконуються з `c.Request.Context()` — якщо клієнт розірвав з'єднання, запит до PostgreSQL скасовується.
- Час зберігається і віддається в UTC з мікросекундною точністю (однаковий у відповіді на `POST` і на `GET`).
- `JWT_SECRET` коротший за 32 символи відхиляється; якщо секрет не задано, генерується випадковий (режим розробки, з попередженням у лозі).

## Запуск

Потрібні **Go 1.26+** (цього вимагають актуальні версії Gin/GORM) і Docker.

```bash
git clone git@github.com:VasyliskG/KLIEN-SERVER-T05.git
cd KLIEN-SERVER-T05

docker compose up -d                       # 1. PostgreSQL 16 на localhost:5437 (db: incidents)

export JWT_SECRET='replace-with-a-long-random-secret-string'   # 2. мінімум 32 символи
go run .                                   # 3. сервер на http://localhost:8080

./scripts/demo.sh                          # 4. у другому терміналі — сценарій curl
xdg-open http://localhost:8080/swagger/index.html   # 5. Swagger UI
```

Змінні середовища (див. `.env.example`):

| Змінна | За замовчуванням | Опис |
|--------|------------------|------|
| `APP_ADDR` | `:8080` | адреса HTTP-сервера |
| `DB_HOST` / `DB_PORT` | `localhost` / `5437` | PostgreSQL |
| `DB_USER` / `DB_PASSWORD` | `postgres` / `postgres` | облікові дані БД |
| `DB_NAME` / `DB_SSLMODE` | `incidents` / `disable` | база та режим SSL |
| `JWT_SECRET` | випадковий | секрет HMAC-SHA256, ≥ 32 символи |
| `JWT_TTL` | `24h` | строк дії токена |

Перегенерувати документацію після зміни анотацій:

```bash
go install github.com/swaggo/swag/cmd/swag@latest
swag init -g main.go -o docs --parseInternal
```

### Тести

```bash
docker exec incident_tracker_db_t05 psql -U postgres -c 'CREATE DATABASE incidents_test;'   # один раз
go vet ./...
TEST_DB_NAME=incidents_test go test -race -v ./...
```

Без `TEST_DB_NAME` інтеграційні тести пропускаються, модульні виконуються завжди. Покрито:
- JWT: валідний токен; відхилення простроченого, з чужим підписом, з алгоритмом HS512 та `none`, без `exp`, без `userID`, зі зміненим payload;
- middleware: відсутній заголовок, схема `Basic`, порожній/недійсний/чужий токен, успішна передача `userID`;
- API (PostgreSQL): реєстрація, нормалізація email, приховування гешу, `409` на дублікат, `401` на невірний пароль/email,
  `401` на захищених маршрутах без токена, валідація (`priority: "urgent"`, короткий заголовок, битий JSON, невірний тип),
  створення з `user_id`, фільтри, `404`/`400` для `:id`, зміна статусу, `403` на видалення чужого, `204`, геш `$2a$10$` у БД.

### Приклади запитів

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"engineer@company.internal","password":"SuperSecretPassword123"}'

TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"engineer@company.internal","password":"SuperSecretPassword123"}' | sed -E 's/.*"token":"([^"]+)".*/\1/')

curl -i -X POST http://localhost:8080/api/v1/incidents \
  -H "Content-Type: application/json" -H "Authorization: Bearer $TOKEN" \
  -d '{"title":"Overheating on Gateway-01","description":"Core temperature reached 85C","priority":"critical"}'

curl -s "http://localhost:8080/api/v1/incidents?priority=critical"

curl -i -X PATCH http://localhost:8080/api/v1/incidents/1/status \
  -H "Content-Type: application/json" -H "Authorization: Bearer $TOKEN" -d '{"status":"resolved"}'

curl -i -X DELETE http://localhost:8080/api/v1/incidents/1                                  # 401
curl -i -X DELETE http://localhost:8080/api/v1/incidents/1 -H "Authorization: Bearer $TOKEN"  # 204
```

| Метод | Шлях | Доступ | Успіх | Помилки |
|-------|------|--------|-------|---------|
| POST | `/api/v1/auth/register` | публічний | 201 | 400, 409 |
| POST | `/api/v1/auth/login` | публічний | 200 | 400, 401 |
| GET | `/api/v1/incidents` | публічний | 200 | 400 |
| GET | `/api/v1/incidents/:id` | публічний | 200 | 400, 404 |
| POST | `/api/v1/incidents` | JWT | 201 | 400, 401 |
| PATCH | `/api/v1/incidents/:id/status` | JWT | 200 | 400, 401, 404 |
| DELETE | `/api/v1/incidents/:id` | JWT, автор | 204 | 400, 401, 403, 404 |

## Скриншоти

**Запуск сервера:** підключення до PostgreSQL, авто-міграція, таблиця маршрутів Gin (захищені — 4 handlers), журнал запитів.

![server](docs/screenshots/server.png)

**Сценарій `scripts/demo.sh`:** реєстрація, вхід, `401` на невірний пароль, створення інциденту, `400` на `priority: "urgent"`,
публічний список, зміна статусу, `404`, `401` без токена, `204` з токеном.

![curl demo](docs/screenshots/curl-demo.png)

**Тести** — усі проходять, `go vet` без зауважень:

![tests](docs/screenshots/tests.png)

**Swagger UI** — `http://localhost:8080/swagger/index.html`, замок біля захищених маршрутів:

![swagger](docs/screenshots/swagger.png)

**Authorize** — введення `Bearer <token>`:

![swagger authorize](docs/screenshots/swagger-authorize.png)

**Створення інциденту зі Swagger UI** — заголовок `Authorization` підставлено автоматично, відповідь `201`:

![swagger create](docs/screenshots/swagger-create.png)

## Відповіді на контрольні питання

**1. Архітектурні відмінності Gin і Chi.**
Chi — легкий маршрутизатор, повністю сумісний із `net/http`: обробники мають сигнатуру `http.HandlerFunc`, middleware —
`func(http.Handler) http.Handler`, дані між шарами передаються через `context.Context`. Будь-який стандартний middleware працює без адаптерів.
Gin — повноцінний фреймворк з власною сигнатурою `func(*gin.Context)`: у ньому вбудовані зв'язування й валідація (`ShouldBind*` + validator),
рендеринг JSON/XML, `Logger`/`Recovery`, групи маршрутів, пул контекстів. Обидва використовують radix-дерево маршрутів (Gin — на базі httprouter).
Ціна Gin — прив'язка до `gin.Context` (стандартні middleware треба обгортати), перевага — менше шаблонного коду і швидкість.

**2. Як `gin.Context` зменшує навантаження на GC.**
`gin.Engine` тримає `sync.Pool` об'єктів `Context`. На кожен запит `ServeHTTP` бере контекст із пулу (`engine.pool.Get()`), скидає його поля
(`c.reset()` — обнуляє ключі, помилки, індекс ланцюжка, перевикористовує зріз параметрів) і після обробки повертає в пул (`pool.Put`).
Тобто на запит не створюється новий об'єкт у купі — менше алокацій, рідші й коротші цикли збирача сміття. Звідси правило:
не можна зберігати `*gin.Context` і використовувати його в горутині після завершення обробника — для цього є `c.Copy()`.

**3. `ShouldBindJSON` vs `BindJSON`.**
Обидва десеріалізують тіло через `encoding/json` у структуру, після чого викликають валідатор за тегами `binding`.
`ShouldBindJSON` лише **повертає** помилку — розробник сам вирішує, який статус і формат відповіді віддати (тут — `400` з переліком полів).
`BindJSON` (група `Must Bind`) при помилці сам викликає `c.AbortWithError(400, err).SetType(ErrorTypeBind)`: пише заголовок 400
з порожнім/текстовим тілом, і спроба потім записати свій JSON призводить до попередження `headers were already written`.
Тому в API, де потрібен власний формат помилок, використовують `ShouldBind*`.

**4. Переваги GORM над `database/sql`.**
Відображення рядків у структури без ручного `rows.Scan`, автоматично параметризовані запити (захист від SQL-ін'єкцій),
`AutoMigrate` за описом моделі (таблиці, індекси, зовнішні ключі), асоціації, хуки (`AfterFind`), транзакції,
переносимість між СУБД (драйвери postgres/mysql/sqlite), трансляція помилок драйвера (`ErrDuplicatedKey`, `ErrRecordNotFound`).
Недоліки — додаткові накладні витрати на рефлексію і менш прозорий SQL; для складних запитів GORM дозволяє `Raw`/`Exec`.

**5. Чому не MD5/SHA-256 і чому bcrypt.**
MD5 і SHA-256 — швидкі геш-функції: сучасна GPU рахує мільярди гешів за секунду, тож витік бази дозволяє перебрати
словникові та короткі паролі за години; без солі однакові паролі дають однаковий геш і працюють райдужні таблиці.
bcrypt — спеціально **повільна адаптивна** функція (на базі Blowfish): кожен геш містить випадкову 128-бітну сіль і параметр
вартості (cost, тут 10 → 2¹⁰ раундів), який можна підвищувати разом із ростом обчислювальних потужностей. Формат `$2a$10$<сіль><геш>`
зберігає все потрібне для перевірки, а `CompareHashAndPassword` порівнює за сталий час.

**6. Структура JWT і перевірка без БД.**
`base64url(Header).base64url(Payload).base64url(Signature)`. Header — алгоритм і тип (`{"alg":"HS256","typ":"JWT"}`);
Payload — claims (`userID`, `sub`, `iat`, `exp`); Signature — `HMAC-SHA256(secret, header + "." + payload)`.
Сервер заново обчислює підпис від отриманих header і payload своїм секретом і порівнює з третьою частиною: будь-яка зміна payload
дає інший підпис, а підробити його без секрету неможливо. Потім перевіряються `exp`/`iat` і алгоритм. Усі дані вже є в токені,
тому БД не потрібна (stateless). Payload лише закодований, а не зашифрований — секретів у ньому бути не повинно.

**7. `c.AbortWithStatusJSON()` у middleware.**
Gin виконує ланцюжок обробників за індексом: `c.Next()` збільшує індекс і викликає наступний обробник.
`Abort()` встановлює індекс у `abortIndex` (63), тому наступні обробники маршруту (у т.ч. сам handler) не викликаються.
`AbortWithStatusJSON(code, obj)` = `Abort()` + запис статусу + серіалізація JSON. Після нього в middleware потрібен `return`,
щоб не виконати решту коду функції. Middleware, що стоять **вище** в ланцюжку (Logger), усе одно завершать свою частину після `c.Next()`.

**8. Принцип генерації документації `swag`.**
`swag init` статично аналізує вихідний код Go (через `go/ast`), не запускаючи програму: знаходить загальні анотації над `main()`
(`@title`, `@version`, `@BasePath`, `@securityDefinitions`) і коментарі-анотації над обробниками (`@Summary`, `@Param`, `@Success`,
`@Router`, `@Security`…), за посиланнями на типи (`dto.CreateIncidentDTO`) розбирає структури, їхні теги `json`, `binding`, `example`,
`enums`, і генерує специфікацію OpenAPI 2.0 (`swagger.json`/`swagger.yaml`) та пакет `docs` з її вбудованою копією.
`gin-swagger` віддає цю специфікацію разом зі статикою Swagger UI за маршрутом `/swagger/*any`. Анотації треба оновлювати разом
із кодом і повторно запускати `swag init`.
