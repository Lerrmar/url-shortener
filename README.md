<<<<<<< HEAD
# URL Shortener

Учебный HTTP-сервис сокращения ссылок на Go с PostgreSQL. Можно создать короткую ссылку, перейти по ней, изменить адрес или alias и удалить запись. За основу структуры взят [шаблон проекта](https://github.com/pavloging/go-pet-url-shortener).

## Запуск

Нужен Docker с Docker Compose v2 (например Docker Desktop). Go для запуска контейнеров не требуется. При первой сборке нужен доступ к Docker Hub и Go module proxy.

Клонируйте репозиторий (подставьте URL репозитория, в который загружен этот проект) или распакуйте архив и откройте каталог `url-shortener` в терминале.

```bash
git clone <URL-репозитория> url-shortener
cd url-shortener
cp .env.example .env
docker compose up
```

Если проект уже распакован, первые две команды не нужны. В Windows PowerShell вместо `cp` можно написать `Copy-Item .env.example .env`.

Compose запускает PostgreSQL, ждёт готовности базы и запускает приложение. Таблица создаётся приложением автоматически. После сообщения `starting server` сервис доступен по адресу **http://localhost:8082**. Отдельно устанавливать или настраивать PostgreSQL не нужно.

После изменения кода: `docker compose up --build`. Для остановки нажмите Ctrl+C или выполните `docker compose down`. Данные сохраняются в Docker volume `postgres_data`. Команда `docker compose down -v` удалит и данные базы.

## Настройки

| Параметр | Значение по умолчанию из .env.example |
| --- | --- |
| CONFIG_PATH | ./config/local.yaml |
| HTTP_PORT | 8082 |
| ALIAS_LENGTH | 5 |
| AUTH_USER | myuser |
| AUTH_PASSWORD | local_auth_password |
| DB_HOST | localhost (в Compose: db) |
| DB_PORT | 5432 |
| POSTGRES_DB | url_shortener |
| POSTGRES_USER | shortener |
| POSTGRES_PASSWORD | local_db_password |

Это демонстрационные значения для локального запуска, а не реальные секреты. Все логины и пароли поступают из окружения или `.env`; в YAML и Go-коде их нет. `.env` исключён из Git и Docker build context. В `config/local.yaml` указаны несекретные параметры: адрес HTTP-сервера, таймауты, хост/порт БД и длина alias. Переменные окружения переопределяют настройки YAML.

В Compose сервис обращается к базе по имени `db` на внутренний порт 5432. С компьютера БД доступна на `localhost:5432` (или другом порту, если изменить `DB_PORT`). HTTP-сервис и PostgreSQL по умолчанию публикуются только на localhost. Basic Auth и отключённый SSL для БД используются здесь только для локального учебного запуска.

## API

| Метод | Путь | Basic Auth | Успех |
| --- | --- | --- | --- |
| POST | /url (или /url/) | да | 201 Created |
| GET | /{alias} | нет | 302 Found |
| PUT | /url/{alias} | да | 200 OK |
| DELETE | /url/{alias} | да | 200 OK |

Ошибки: 400 — некорректный JSON, URL или alias; 401 — отсутствует или неверна авторизация; 409 — alias занят; 404 — ссылка не найдена; 500 — ошибка БД или другая внутренняя ошибка.

### Примеры запросов

Команды ниже для Bash / Git Bash; для PowerShell можно использовать `curl.exe` или Postman. Логин и пароль соответствуют демонстрационным значениям `.env.example`.

Создание ссылки:

```bash
curl -i -u myuser:local_auth_password -H 'Content-Type: application/json' -d '{"url":"https://example.com","alias":"demo"}' http://localhost:8082/url
```

Ответ: `201 Created`, тело `{"status":"OK","alias":"demo"}`. Короткая ссылка: `http://localhost:8082/demo`.

Если `alias` не передан или пуст, сервис создаст его автоматически. Для пользовательского alias допустимы латинские буквы, цифры, дефис и подчёркивание, длина 1–64; `url` зарезервирован для API. URL должен быть абсолютным HTTP(S)-адресом. Регистр alias учитывается.

Редирект (проверяем заголовок `Location` без перехода):

```bash
curl -i http://localhost:8082/demo
```

Изменение URL (alias остаётся прежним):

```bash
curl -i -X PUT -u myuser:local_auth_password -H 'Content-Type: application/json' -d '{"url":"https://example.org"}' http://localhost:8082/url/demo
```

Чтобы дополнительно переименовать alias, в теле PUT передайте `"alias":"new-demo"`. Старый alias перестанет работать. При попытке занять уже существующий alias сервер ответит 409. URL в PUT обязателен.

Удаление:

```bash
curl -i -X DELETE -u myuser:local_auth_password http://localhost:8082/url/demo
```

Ответ: `200 OK`, тело `{"status":"OK","countDeleted":1}`.

Пример ошибки: `{"status":"Error","error":"alias already exists"}` с кодом 409. Текст внутренней ошибки БД клиенту не передаётся.

## Архитектура

```text
HTTP-запрос
    |
    v
handler  (JSON, HTTP-статусы, Basic Auth)
    |
    v
service  (валидация URL и alias, генерация, обработка конфликтов)
    |
    v
storage  (SQL-запросы, преобразование ошибок PostgreSQL)
    |
    v
PostgreSQL
```

`main.go` соединяет слои и запускает сервер. Все операции, в том числе redirect, используют service. В storage нет генерации и валидации. Проверка уникальности основана на ограничении UNIQUE в PostgreSQL: это позволяет избежать гонки между предварительным SELECT и INSERT. Storage распознаёт SQLSTATE 23505, а service решает, вернуть конфликт или повторить генерацию (до 10 попыток). При исчерпании попыток возвращается внутренняя ошибка. Для SQL используются параметры `$1`, `$2`, `$3`.

```text
cmd/url-shortener/main.go                  запуск
config/local.yaml                         настройки
internal/config/config.go                 загрузка YAML и env
internal/http-server/handlers/handlers.go  роутер и HTTP-обработчики
internal/service/service.go               бизнес-логика
internal/service/service_test.go          тесты service
internal/storage/storage.go               ошибки storage
internal/storage/postgres/postgres.go      запросы PostgreSQL
tests/url_shortener_test.go               HTTP-тесты с тестовым storage
tests/postgres_test.go                    интеграционный тест с PostgreSQL
```

## Тестирование

Для запуска тестов на компьютере нужен Go 1.23 или новее. Используется стандартный пакет `testing` и `httptest`. HTTP-тесты работают с настоящим роутером и service, но без PostgreSQL: вместо него применяется простая карта в памяти. Каждый сценарий — отдельная тестовая функция. Basic Auth и длина alias берутся тем же загрузчиком конфигурации, что и при запуске сервиса.

Из корня проекта после копирования `.env.example` в `.env`:

```bash
go test ./... -v
go vet ./...
go build ./cmd/url-shortener
```

Интеграционный тест с настоящим PostgreSQL по умолчанию пропускается. Для запуска нужно поднять базу и дождаться состояния healthy:

```bash
docker compose up -d --wait db
RUN_INTEGRATION_TESTS=1 go test ./tests -run TestPostgres -v
```

В PowerShell:

```powershell
docker compose up -d --wait db
$env:RUN_INTEGRATION_TESTS = '1'
go test ./tests -run TestPostgres -v
Remove-Item Env:RUN_INTEGRATION_TESTS
```

Тест проверяет создание, конфликт уникальности, редирект, изменение и удаление записи в реальной БД. Использует случайный тестовый alias и удаляет его после завершения. Приложение при этом отдельно запускать не нужно.
=======
# url-shortener
>>>>>>> 2d8dcab2ae94653039a1efaded4735d12495bf2f
