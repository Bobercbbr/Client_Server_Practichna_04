# Device Registry API

**Практична робота № 4. Побудова REST API з використанням маршрутизатора Chi**

| | |
|---|---|
| Виконав | Богдан Бартко |
| Дисципліна | Клієнт-серверні архітектури |
| Рік | 2026 |

Повна реалізація трьох рівнів завдання мовою **Go** з маршрутизатором **go-chi/chi/v5**: REST-інтерфейс керування життєвим циклом пристроїв, потокобезпечне in-memory сховище на `sync.RWMutex`, конвеєр Middleware (логування, Recovery, CORS), фільтрація за query-параметрами та єдиний формат помилок. Додатково реалізовано браузерну панель моніторингу, яка працює з тим самим API як окремий клієнт на іншому порту.

| Параметр | Значення |
|---|---|
| Мова | Go 1.24+ (перевірено на Go 1.27.4) |
| Маршрутизатор | `github.com/go-chi/chi/v5` v5.5.0 |
| REST API | `http://localhost:8080` |
| Веб-панель | `http://localhost:8081` |
| Сховище | `map[string]Device` під `sync.RWMutex` |
| Формат даних | JSON, UTF-8 |
| Тести | 10 функцій, 24 перевірки, `go test -race` - без DATA RACE |
| Покриття | handler - 82.0%, repository - 87.8% |

---

## Зміст

1. [Мета роботи](#мета-роботи)
2. [Середовище](#середовище)
3. [Архітектура](#архітектура)
4. [Модель даних і API](#модель-даних-і-api)
5. [Рівень 1 - структура, сховище, читання та створення](#рівень-1---структура-сховище-читання-та-створення)
6. [Рівень 2 - повний CRUD і логування](#рівень-2---повний-crud-і-логування)
7. [Рівень 3 - фільтрація, помилки та захисні Middleware](#рівень-3---фільтрація-помилки-та-захисні-middleware)
8. [Веб-панель моніторингу](#веб-панель-моніторингу)
9. [Тестування](#тестування)
10. [Запуск](#запуск)
11. [Висновки](#висновки)
12. [Структура проєкту](#структура-проєкту)

---

## Мета роботи

- Опанувати принципи проєктування REST API з дотриманням семантики HTTP-методів, ідемпотентності та стандартизованих кодів стану.
- Набути практичних навичок роботи з маршрутизатором `go-chi/chi/v5`: дерево маршрутів, суб-роутери `r.Route` та параметри шляху `chi.URLParam`.
- Засвоїти шарувату організацію коду: доменні моделі, потокобезпечне сховище та HTTP-обробники.
- Опанувати конвеєр Middleware: логування, перехоплення паніки та CORS.
- Навчитися фільтрувати колекції за query-параметрами й повертати передбачувані JSON-помилки.

---

## Середовище

| Компонент | Версія / призначення |
|---|---|
| ОС | Windows 10 Pro 22H2 |
| Go | 1.27.4, модуль сумісний з Go 1.24+ |
| Chi | v5.5.0 |
| Редактор | Visual Studio Code 1.149.0 з розширенням Go |
| Термінал | PowerShell 5.1 |
| Перевірка API | `curl.exe` 8.23, файл `requests.http` для REST Client |
| Git | 2.56 |

Сторонніх залежностей, крім Chi, немає. База даних не потрібна: за умовою роботи стан зберігається в пам'яті процесу.

---

## Архітектура

```text
                 HTTP/JSON :8080
 Браузер  ─────────────────────────►  chi.Router
 curl     ─────────────────────────►    │
                                        ├─ RequestID
                                        ├─ RealIP
                                        ├─ Logger        [HTTP] 127.0.0.1 - GET ... -> 200 OK
                                        ├─ Recoverer     panic -> 500 JSON, сервер живий
                                        └─ CORS          Access-Control-Allow-Origin: *
                                              │
                                              ▼
                                     handler.DeviceHandler
                                              │
                                              ▼
                                  repository.MemoryRepository
                                     map + sync.RWMutex
                                              │
                                              ▼
                                       domain.Device
```

Ключові рішення:

- **Шари розділені.** `domain` не знає про HTTP, `repository` не знає про `chi`, `handler` працює через інтерфейс сховища. Замінити пам'ять на PostgreSQL можна без зміни маршрутів.
- **Один репозиторій для всіх запитів.** Кожен HTTP-запит виконується в окремій горутині, тому доступ до `map` захищений `sync.RWMutex`.
- **Єдиний конвеєр.** Логування, Recovery і CORS підключені до кореневого роутера й працюють для всіх маршрутів, включно з 404 та 405.
- **Один формат помилок.** Усі помилкові відповіді мають поля `error`, `message`, `status`, `timestamp` і заголовок `Content-Type: application/json`.
- **Клієнт відокремлений.** Панель на `:8081` не має доступу до сховища напряму й спілкується з API через HTTP та CORS.

---

## Модель даних і API

### Сутність Device

```go
type Device struct {
    ID        string    `json:"id"`
    Name      string    `json:"name"`
    IPAddress string    `json:"ip_address"`
    Type      string    `json:"type"`
    Status    string    `json:"status"`
    UpdatedAt time.Time `json:"updated_at"`
}
```

Правила валідації:

- `name`, `ip_address`, `type` обов'язкові;
- `ip_address` перевіряється через `net.ParseIP`;
- `type` належить до `sensor`, `gateway`, `controller`, `server`;
- `status` - `online` або `offline`, за замовчуванням `offline`;
- `id` і `updated_at` формує сервер, клієнт їх не передає.

### Маршрути

| Метод | Шлях | Призначення | Успіх |
|---|---|---|---|
| GET | `/api/v1/devices` | список пристроїв, підтримує `?status=` і `?type=` | 200 OK |
| POST | `/api/v1/devices` | реєстрація нового пристрою | 201 Created |
| GET | `/api/v1/devices/{id}` | один пристрій за ID | 200 OK |
| PUT | `/api/v1/devices/{id}` | повна заміна пристрою | 200 OK |
| DELETE | `/api/v1/devices/{id}` | видалення пристрою | 204 No Content |
| GET | `/healthz` | стан сервісу та кількість пристроїв | 200 OK |
| GET | `/` | коротка довідка про сервіс | 200 OK |

Коди помилок:

| Код | Коли повертається |
|---|---|
| 400 Bad Request | невалідний JSON, відсутнє обов'язкове поле, некоректна IP-адреса, невідомий статус або тип |
| 404 Not Found | пристрій із таким ID відсутній, маршрут не зареєстрований |
| 405 Method Not Allowed | метод не підтримується для маршруту |
| 500 Internal Server Error | паніка в обробнику або внутрішній збій |

---

## Рівень 1 - структура, сховище, читання та створення

### Структура пакетів

```text
internal/
├── domain/        Device, DeviceFilter, ValidationError
├── repository/    MemoryRepository і DeviceRepository
├── handler/       HTTP-обробники, помилки, Middleware
├── httpserver/    збирання chi.Router
└── webui/         вбудована панель моніторингу
```

Ініціалізація модуля та встановлення маршрутизатора:

```bash
go mod init device-registry
go get github.com/go-chi/chi/v5
```

### Потокобезпечне сховище

```go
type MemoryRepository struct {
    mu      sync.RWMutex
    storage map[string]domain.Device
}

func (r *MemoryRepository) GetByID(id string) (domain.Device, bool) {
    r.mu.RLock()
    defer r.mu.RUnlock()
    device, exists := r.storage[id]
    return device, exists
}

func (r *MemoryRepository) Create(device domain.Device) error {
    r.mu.Lock()
    defer r.mu.Unlock()
    if _, exists := r.storage[device.ID]; exists {
        return ErrAlreadyExists
    }
    r.storage[device.ID] = device
    return nil
}
```

`RLock` дозволяє багатьом запитам читати колекцію одночасно, `Lock` дає ексклюзивний доступ на час зміни. Без захисту два одночасні запити до `map` викликали б `fatal error: concurrent map read and map write`.

### Маршрути Chi

```go
r := chi.NewRouter()
r.Use(middleware.RequestID)
r.Use(middleware.RealIP)
r.Use(handler.LoggingMiddleware)
r.Use(handler.RecovererMiddleware)
r.Use(handler.CORSMiddleware)

devices := handler.NewDeviceHandler(repo)
r.Route("/api/v1/devices", func(r chi.Router) {
    r.Get("/", devices.List)
    r.Post("/", devices.Create)

    r.Route("/{id}", func(r chi.Router) {
        r.Get("/", devices.Get)
        r.Put("/", devices.Update)
        r.Delete("/", devices.Delete)
    })
})
```

Суб-роутер `/{id}` групує операції над одним ресурсом, а `chi.URLParam(r, "id")` повертає значення динамічного сегмента.

![Маршрутизатор і Middleware у VS Code](docs/screenshots/08-vscode.png)

На скріншоті відкрито `internal/httpserver/router.go`: видно порядок Middleware, обробники 404 і 405, службові маршрути та монтування групи `/api/v1/devices`.

### Створення пристрою

```go
device.ID = h.nextID()
device.UpdatedAt = time.Now().UTC().Truncate(time.Second)
if err := h.repo.Create(device); err != nil {
    WriteError(w, http.StatusInternalServerError, "Internal Server Error",
        "Не вдалося зберегти пристрій у сховищі")
    return
}
w.Header().Set("Location", "/api/v1/devices/"+device.ID)
WriteJSON(w, http.StatusCreated, device)
```

ID генерується атомарним лічильником у форматі `dev-001`, `dev-002`. Перед збереженням перевіряється, чи ID ще не зайнятий.

### Перевірка читання та створення

На скріншоті нижче спочатку видно колекцію сенсорів зі статусом `online` (dev-001 і dev-005), потім успішну реєстрацію нового пристрою зі статусом `201 Created` і заголовком `Location`.

![Створення пристрою](docs/screenshots/02-create.png)

Створений ресурс читається окремим запитом:

![Читання пристрою](docs/screenshots/03-read.png)

---

## Рівень 2 - повний CRUD і логування

### Оновлення та видалення в репозиторії

```go
func (r *MemoryRepository) Update(id string, device domain.Device) (domain.Device, bool) {
    r.mu.Lock()
    defer r.mu.Unlock()
    if _, exists := r.storage[id]; !exists {
        return domain.Device{}, false
    }
    device.ID = id
    r.storage[id] = device
    return device, true
}

func (r *MemoryRepository) Delete(id string) bool {
    r.mu.Lock()
    defer r.mu.Unlock()
    if _, exists := r.storage[id]; !exists {
        return false
    }
    delete(r.storage, id)
    return true
}
```

`PUT` повністю замінює ресурс: якщо пристрій існує, поля з тіла запиту перезаписують старі значення, а `updated_at` встановлюється в поточний момент. `DELETE` повертає `204 No Content` без тіла, повторний виклик для того самого ID дає `404`, тобто операція ідемпотентна за кінцевим станом.

![Оновлення пристрою](docs/screenshots/04-update.png)

Після оновлення пристрій має нову назву, IP-адресу, статус `offline` і свіжий `updated_at`.

### Видалення та перевірка 404

![Видалення та 404](docs/screenshots/05-delete-404.png)

Після `DELETE` повторне читання повертає стандартизовану помилку з поясненням, а не порожній об'єкт.

### Middleware логування

```go
func LoggingMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
        next.ServeHTTP(recorder, r)
        log.Printf("[HTTP] %s - %s %s -> %d %s (%s)",
            clientIP(r), r.Method, r.URL.RequestURI(),
            recorder.status, http.StatusText(recorder.status),
            time.Since(start).Round(time.Microsecond))
    })
}
```

Обгортка `statusRecorder` перехоплює `WriteHeader`, тому в журнал потрапляє реальний статус, а не завжди `200`. Порядок підключення важливий: Logger стоїть зовні Recoverer, щоб зафіксувати `500` після перехопленої паніки.

Журнал сервера після повного життєвого циклу:

![Журнал сервера](docs/screenshots/01-server.png)

У журналі видно запуск, заповнення сховища, усі запити з методами, шляхами, статусами й тривалістю. Помилок і попереджень немає.

---

## Рівень 3 - фільтрація, помилки та захисні Middleware

### Фільтрація колекції

```go
status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
deviceType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))

devices := h.repo.GetAll(domain.DeviceFilter{Status: status, Type: deviceType})
WriteJSON(w, http.StatusOK, devices)
```

Фільтр застосовується в репозиторії до кожного елемента колекції. Якщо задано обидва параметри, пристрій має відповідати обом умовам. Порожній фільтр повертає повний список. Результат сортується за ID, тому відповідь стабільна.

```go
func (f DeviceFilter) Matches(d Device) bool {
    if f.Status != "" && d.Status != f.Status {
        return false
    }
    if f.Type != "" && d.Type != f.Type {
        return false
    }
    return true
}
```

Приклади:

```text
GET /api/v1/devices?status=online
GET /api/v1/devices?type=sensor
GET /api/v1/devices?status=offline&type=sensor
```

Невідоме значення `status` або `type` дає `400` із поясненням, а не порожній список. Це допомагає клієнту швидко знайти помилку в запиті.

### Єдиний формат помилок

```go
type APIError struct {
    Error     string    `json:"error"`
    Message   string    `json:"message"`
    Status    int       `json:"status"`
    Timestamp time.Time `json:"timestamp"`
}
```

Приклад відповіді для неіснуючого пристрою:

```json
{
  "error": "Resource Not Found",
  "message": "Пристрій з ID 'dev-999' відсутній у реєстрі",
  "status": 404,
  "timestamp": "2026-12-05T02:23:26Z"
}
```

Той самий формат використовується для `400`, `404`, `405` і `500`. Заголовок `Content-Type` завжди `application/json; charset=utf-8`, тому клієнт не мусить вгадувати формат тіла.

### Recoverer: захист від паніки

```go
defer func() {
    if recovered := recover(); recovered != nil {
        log.Printf("[PANIC] %s %s: %v\n%s", r.Method, r.URL.Path, recovered, debug.Stack())
        WriteError(w, http.StatusInternalServerError, "Internal Server Error",
            "Внутрішня помилка сервера. Запит не виконано.")
    }
}()
next.ServeHTTP(w, r)
```

Паніка в одному обробнику не зупиняє процес: вона перехоплюється через `defer` і `recover()`, стек викликів пишеться в журнал, клієнт отримує JSON `500`. Наступний запит до `/healthz` підтверджує, що сервер живий.

### CORS

```go
w.Header().Set("Access-Control-Allow-Origin", "*")
w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
w.Header().Set("Access-Control-Max-Age", "86400")

if r.Method == http.MethodOptions {
    w.WriteHeader(http.StatusNoContent)
    return
}
```

Preflight-запит `OPTIONS` отримує `204` і повний набір заголовків. Саме тому панель на `:8081` може читати й змінювати дані API на `:8080`.

### Одна перевірка всіх захисних механізмів

![Помилки, CORS і паніка](docs/screenshots/06-errors-cors.png)

На одному екрані зібрано:

- `404` для невідомого ID;
- `400` для відсутнього `name`;
- `400` для синтаксично некоректного JSON;
- `204` і CORS-заголовки для preflight;
- `500` після навмисної паніки;
- успішний `healthz` після неї.

---

## Веб-панель моніторингу

Панель - окремий клієнт на `http://localhost:8081`. Вона не читає пам'ять сервера напряму, а виконує ті самі HTTP-запити, що й `curl`: отримує колекцію, створює, редагує та видаляє пристрої.

![Веб-панель](docs/screenshots/09-web-panel.png)

Що показує панель:

- лічильники всього, `online`, `offline` і кількість типів;
- таблицю з ID, назвою, IP-адресою, типом, статусом і часом оновлення;
- фільтри за статусом і типом;
- форму створення та редагування;
- журнал запитів із методами, шляхами, статусами й часом виконання;
- позначку `CORS: дозволено` та стан API.

На скріншоті зареєстровано шостий пристрій `Boiler Room Gateway`, а журнал показує послідовність `GET`, `POST`, повторний `GET` і `GET` з фільтром.

### CORS у браузері

![Мережа та CORS у DevTools](docs/screenshots/10-devtools.png)

У вкладці Network видно запит до `http://127.0.0.1:8080/api/v1/devices` зі сторінки `127.0.0.1:8081`. Це різні origin, тому браузер застосовує політику CORS. Відповідь містить `Access-Control-Allow-Origin: *`, `Access-Control-Allow-Methods` і `Access-Control-Allow-Headers`, запит завершується `200`, помилок у консолі немає.

---

## Тестування

### Автоматичні перевірки

```bash
go vet ./...
go test -race -count=1 -cover ./...
go test -race -count=1 ./...
```

![Тести та race detector](docs/screenshots/07-tests.png)

| Тест | Що перевіряє |
|---|---|
| `TestMemoryRepositoryCRUD` | створення, читання, повторний ID, оновлення, видалення |
| `TestMemoryRepositoryFilter` | фільтри за статусом, типом і комбінацією |
| `TestMemoryRepositoryConcurrentAccess` | 50 горутин одночасно читають і змінюють сховище |
| `TestDeviceLifecycle` | POST, GET, GET by ID, PUT, DELETE, 404 після видалення |
| `TestQueryFiltering` | п'ять варіантів query-фільтрів |
| `TestValidationAndMalformedJSON` | 9 сценаріїв некоректного тіла та полів |
| `TestStandardizedErrors` | 404, 405, структура помилки, заголовок Allow |
| `TestCORSHeadersAndPreflight` | preflight `204`, дозволені методи й заголовки |
| `TestPanicRecovery` | `500` після паніки та працездатність сервера |
| `TestConcurrentCreatesGetUniqueIDs` | 25 одночасних POST без дублікатів ID |

Результат:

```text
ok  device-registry/internal/handler     1.990s  coverage: 82.0% of statements
ok  device-registry/internal/repository  1.223s  coverage: 87.8% of statements
```

`go vet` не повідомив про проблеми. Детектор `-race` не виявив DATA RACE, зокрема під час паралельних читань і записів у репозиторій.

### Ручна перевірка життєвого циклу

```bash
curl -i -X POST http://localhost:8080/api/v1/devices \
  -H "Content-Type: application/json" \
  -d '{"name":"Pressure Sensor","ip_address":"192.168.1.61","type":"sensor","status":"online"}'

curl -i http://localhost:8080/api/v1/devices/dev-006

curl -i -X PUT http://localhost:8080/api/v1/devices/dev-006 \
  -H "Content-Type: application/json" \
  -d '{"name":"Pressure Sensor v2","ip_address":"192.168.1.62","type":"sensor","status":"offline"}'

curl -i -X DELETE http://localhost:8080/api/v1/devices/dev-006

curl -i "http://localhost:8080/api/v1/devices?status=offline&type=sensor"
```

У PowerShell довгі JSON-рядки краще передавати з файлу, інакше лапки губляться під час передачі аргументів:

```powershell
curl.exe -i -X POST http://127.0.0.1:8080/api/v1/devices `
  -H "Content-Type: application/json" `
  -d "@docs/payloads/create.json"
```

Готові запити для REST Client лежать у файлі `requests.http`.

---

## Запуск

### Вимоги

- Go 1.24 або новіший;
- вільні порти `8080` і `8081`;
- для панелі - сучасний браузер.

### Сервіс API

```bash
go mod download
go run . -seed
```

Вивід:

```text
=== Мережевий реєстр пристроїв (Device Registry API) ===
[СЕРВЕР] Ініціалізація сховища даних (sync.RWMutex: active)
[СЕРВЕР] Конвеєр Middleware підключено: RequestID, RealIP, Logger, Recoverer, CORS
[СЕРВЕР] Маршрути Chi змонтовано на префіксі /api/v1/devices
[СЕРВЕР] Сховище заповнено демонстраційними даними: 5 пристроїв
[СЕРВЕР] HTTP-сервер запущено на порту :8080...
[СЕРВЕР] Веб-панель моніторингу: http://localhost:8081
```

Прапорці:

| Прапорець | За замовчуванням | Призначення |
|---|---|---|
| `-addr` | `:8080` | адреса REST API |
| `-panel` | `:8081` | адреса панелі; `-panel ""` вимикає її |
| `-seed` | `false` | п'ять демонстраційних пристроїв |
| `-demo-panic` | `false` | службовий маршрут `/api/v1/_demo/panic` для перевірки Recoverer |

Панель відкривається за адресою [http://localhost:8081](http://localhost:8081).

### Збірка

```bash
go build -o bin/device-registry.exe .
```

### Перевірка вручну

```bash
# термінал 1
go run . -seed

# термінал 2
curl -s http://localhost:8080/api/v1/devices
curl -s "http://localhost:8080/api/v1/devices?status=online&type=sensor"
curl -s http://localhost:8080/healthz
```

Очікуваний результат: `200`, JSON-масив пристроїв і `{"status":"ok","devices":5,...}`. Для перевірки помилки достатньо звернутися до `/api/v1/devices/unknown-device` - буде `404` з полями `error`, `message`, `status`, `timestamp`.

---

## Висновки

У роботі побудовано повноцінний REST-сервіс реєстру пристроїв із трьома рівнями складності:

- **Рівень 1** закрито структурою пакетів, моделлю `Device`, потокобезпечним репозиторієм, маршрутами Chi та операціями читання й створення.
- **Рівень 2** доповнено `PUT`, `DELETE`, повним життєвим циклом ресурсу та структурованим журналом запитів.
- **Рівень 3** містить фільтрацію за `status` і `type`, єдиний формат помилок, Recoverer і CORS.

Окремо перевірено конкурентний доступ: 50 горутин одночасно працюють зі сховищем, 25 клієнтів одночасно створюють пристрої, дублікатів ID немає, `go test -race` проходить без зауважень. Браузерна панель підтверджує, що API придатне для реального клієнта на іншому origin, а не лише для консольних запитів.

Найбільше уваги потребували дві речі: коректний порядок Middleware (Logger має бачити статус, який сформував Recoverer) і безпечна робота зі спільною `map` без блокування читачів на час мережевих операцій. Обидві проблеми вирішено на рівні архітектури, а не точковими перевірками.

---

## Структура проєкту

```text
.
├── main.go                          # прапорці, seed, graceful shutdown
├── go.mod
├── go.sum
├── internal/
│   ├── domain/
│   │   ├── device.go                # модель і валідація
│   │   └── filter.go                # критерії вибірки
│   ├── repository/
│   │   ├── memory.go                # map + sync.RWMutex
│   │   └── memory_test.go
│   ├── handler/
│   │   ├── device.go                # CRUD-обробники
│   │   ├── errors.go                # єдиний формат помилок
│   │   ├── middleware.go            # Logger, Recoverer, CORS
│   │   └── handler_test.go          # інтеграційні тести
│   ├── httpserver/
│   │   └── router.go                # дерево маршрутів Chi
│   └── webui/
│       ├── webui.go                 # go:embed
│       └── static/index.html        # панель моніторингу
├── docs/
│   ├── screenshots/                 # реальні скріншоти роботи
│   └── payloads/                    # тіла запитів для перевірки
├── scripts/                         # запуск демонстраційних вікон
└── requests.http                    # колекція запитів для REST Client
```
