# AGENTS.md — установка и обслуживание Claude Bridge

Файл для ИИ-агента, которого попросили поднять или обновить Claude Bridge на машине
пользователя. Читается сверху вниз; после каждого блока — проверка фактом. Если что-то
не сходится, остановись и скажи, что именно, а не подменяй проверку предположением.

Claude Bridge — неофициальный локальный веб-интерфейс к **уже запущенным** сессиям
Claude Code: показывает живой диалог, принимает сообщения с телефона/другого браузера,
отвечает на вопросы и разрешения, переключает модель/режим, останавливает работу.
Публичного доступа в интернет нет и не должно быть: сервис живёт в локальной сети и
закрыт ключом `web.key`.

## Что должно быть на машине

- Claude Code CLI (команда `claude`) и расширение Claude Code для VS Code, если нужны
  панельные сессии VS Code.
- Go **1.26+** (см. `go.mod`) — только для сборки.
- Node.js 22+ — только для браузерного smoke-теста `ops/browser-smoke.mjs`.
- Пользователь, под которым запущены Claude Code и VS Code Server, должен иметь право
  читать свои `~/.claude` и писать в каталог данных Bridge. Служба на Linux работает
  под этим же пользователем (в `deploy/claude-bridge-web.service` стоит `User=agent` —
  замени на фактического пользователя). На Windows служба идёт от `LocalSystem`:
  ей нужно чтение `%USERPROFILE%\.claude\projects`, обёртка от пользователя пишет карту
  и журнал в общий каталог.

## Сборка и проверка

Из корня репозитория:

```bash
go test -count=1 ./...
go vet ./...
```

Собрать четыре бинаря под нужную ОС (пример — Windows; для Linux замени `windows` на
`linux` и `.exe` на имя без расширения):

```bash
GOOS=windows GOARCH=amd64 go build -o claude-bridge-wrapper-windows-amd64.exe .
GOOS=windows GOARCH=amd64 go build -o claude-bridge-web-windows-amd64.exe ./cmd/web
GOOS=windows GOARCH=amd64 go build -o claude-bridge-console-windows-amd64.exe ./cmd/console
GOOS=windows GOARCH=amd64 go build -o claude-bridge-send-windows-amd64.exe ./cmd/send
```

На Linux то же самое с `GOOS=linux` и без `.exe`. Бинарь `wrapper` обязательно запускать
с первым аргументом — путём к исполняемому файлу `claude` (так его зовёт расширение VS
Code); из консоли это делает `claude-bridge-console`.

Браузерный smoke-тест (нужен Chrome/Chromium; путь можно задать через `CHROME_PATH`,
временный каталог — через `BRIDGE_TEST_TEMP`):

```bash
node ops/browser-smoke.mjs
```

## Каталоги и файлы данных

| Что | Windows | Linux |
|---|---|---|
| Каталог данных | `C:\ProgramData\claude-bridge` | `/var/lib/claude-bridge` |
| Бинари | `...\bin\` | `.../bin/` |
| Карта живых сессий | `...\map\<pid>.json` | `.../map/<pid>.json` |
| Журнал сессии (tee) | `...\session-<pid>-<unix>.jsonl` | `.../session-<pid>-<unix>.jsonl` |
| Сохранённые вложения | `...\attachments\<pid>\` | `.../attachments/<pid>/` |
| Ключ доступа | `...\web.key` | `.../web.key` |
| CA и сертификат PWA | `...\pwa-ca.crt`, `pwa-ca.key`, `pwa-server.crt`, `pwa-server.key` | там же |

`web.key` — 48 шестнадцатеричных символов, создаётся один раз вручную и **никогда не
коммитится**. `pwa-*` генерируются службой при первом старте. Служба также читает
транскрипты из `~/.claude/projects/*/*.jsonl` (на Windows — `C:/Users/*/.claude/projects`)
и имена сессий из `~/.claude/sessions/*.json`.

## Установка на Windows

1. Создай каталоги `C:\ProgramData\claude-bridge\bin` и `C:\ProgramData\claude-bridge\map`
   и закрой каталог от других пользователей (ACL для `SYSTEM`, `Administrators` и
   текущего пользователя; SID надёжнее локализованных имён):

   ```powershell
   $directory = 'C:\ProgramData\claude-bridge'
   $currentUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
   icacls.exe $directory /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' "${currentUser}:(OI)(CI)M"
   ```

2. Положи в `bin\` бинари:
   - `claude-bridge-web.exe`
   - `claude-bridge-wrapper.exe`
   - `claude-bridge-console.exe` (для консольных сессий)
   - `claude-bridge-send.exe` (необязательно)

3. Сгенерируй `web.key` (48 hex-символов) и убедись, что файл доступен службе и
   пользователю:

   ```powershell
   $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
   $bytes = New-Object byte[] 24
   $rng.GetBytes($bytes)
   [IO.File]::WriteAllText('C:\ProgramData\claude-bridge\web.key', [BitConverter]::ToString($bytes).Replace('-','').ToLower())
   ```

4. Зарегистрируй и запусти службу `ClaudeBridgeWeb` (от имени администратора):

   ```powershell
   sc.exe create ClaudeBridgeWeb binPath= "C:\ProgramData\claude-bridge\bin\claude-bridge-web.exe" start= auto
   sc.exe start ClaudeBridgeWeb
   ```

   Если служба уже есть, меняй только путь:
   `sc.exe config ClaudeBridgeWeb binPath= "C:\ProgramData\claude-bridge\bin\claude-bridge-web.exe"`
   и перезапускай через `sc.exe stop` / `sc.exe start`.

5. Открой TCP 17333 только для своей локальной сети, не для интернета:

   ```powershell
   New-NetFirewallRule -DisplayName "Claude Bridge (LAN)" -Direction Inbound -Protocol TCP -LocalPort 17333 -Action Allow -RemoteAddress LocalSubnet
   ```

6. В настройках VS Code включи обёртку. Для локального VS Code — **User Settings**,
   для Remote SSH — **Machine Settings** удалённого хоста
   (`~/.vscode-server/data/Machine/settings.json`):

   ```json
   "claudeCode.claudeProcessWrapper": "C:/ProgramData/claude-bridge/bin/claude-bridge-wrapper.exe"
   ```

   Путь с прямыми слэшами. Уже открытую панель Claude Code нужно перезапустить: старый
   процесс останется на прежней обёртке. Проверка: после перезапуска появился
   `C:\ProgramData\claude-bridge\map\<pid>.json`, а `claude-bridge-send.exe list`
   показывает сессию.

7. Если служба под `LocalSystem` не видит транскрипты пользователя для истории, выдай
   ей чтение `~/.claude/projects` (и при необходимости `~/.claude/sessions`):

   ```powershell
   icacls.exe "$env:USERPROFILE\.claude\projects" /grant '*S-1-5-18:(OI)(CI)RX' /T
   ```

Опционально: `deploy\grant-bridge-control.ps1` (запуск от администратора) разрешает
текущему пользователю останавливать/запускать службу без повторного UAC и создаёт
задание `ClaudeBridgeWeb-Restart` от `SYSTEM`, которое запускает `deploy\restart-web.cmd`.
Нужен только для удобных удалённых обновлений — прочитай скрипт перед запуском.

## Установка на Linux

Пользователь службы — тот, кто запускает Claude Code (ниже `<user>`; в unit-файле
пример `agent`). Каталог данных создаёт root:

```bash
install -d -o <user> -g <user> -m 750 /var/lib/claude-bridge/bin /var/lib/claude-bridge/map
install -m 755 -o <user> -g <user> claude-bridge-web-linux-amd64 /var/lib/claude-bridge/bin/claude-bridge-web
install -m 755 -o <user> -g <user> claude-bridge-wrapper-linux-amd64 /var/lib/claude-bridge/bin/claude-bridge-wrapper
command -v openssl >/dev/null && openssl rand -hex 24 > /var/lib/claude-bridge/web.key
chown <user>:<user> /var/lib/claude-bridge/web.key && chmod 600 /var/lib/claude-bridge/web.key
install -m 644 deploy/claude-bridge-web.service /etc/systemd/system/claude-bridge-web.service
# отредактируй User= и при необходимости ExecStart= под <user>
systemctl daemon-reload
systemctl enable --now claude-bridge-web.service
```

Для Remote SSH настройка обёртки — в Machine Settings удалённого хоста
(`~/.vscode-server/data/Machine/settings.json`):

```json
"claudeCode.claudeProcessWrapper": "/var/lib/claude-bridge/bin/claude-bridge-wrapper"
```

Брандмауэр: входящий TCP 17333 только из локальной сети. Проверка:
`systemctl is-active claude-bridge-web.service`, затем
`curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:17333/api/sessions`
должен вернуть `403` без ключа.

## Доступ с телефона и PWA

1. На ПК открой `http://<адрес-хоста>:17333/?key=<содержимое web.key>`. Страница
   положит ключ в cookie `bridge_key` (HttpOnly, SameSite=Lax, 30 дней) и уберёт его из
   строки адреса; дальше хватает `http://<адрес-хоста>:17333/`.
2. Для установки как приложения (PWA) нужен HTTPS. Служба сама создаёт локальный CA и
   сертификат на том же порту 17333, HTTP продолжает работать.
   - Скачай сертификат CA без ключа: `http://<адрес-хоста>:17333/pwa-ca.crt`.
   - Установи и доверь его на телефоне (Android: «Установить сертификат → CA»;
     iOS: установить профиль и включить полное доверие ему в настройках сертификатов).
   - Открой `https://<адрес-хоста>:17333/?key=<web.key>` и добавь страницу на домашний
     экран. Если установленное приложение не видит cookie, открой секретную ссылку
     один раз внутри него.
3. Ключ меняется заменой `web.key` и перезапуском службы; старые cookie перестают
   работать. Не пересылай ключ посторонним и не публикуй 17333 в интернет: он даёт
   управление всеми видимыми сессиями.

## Консольные сессии

- Панельные сессии VS Code подхватываются обёрткой сами, если задан
  `claudeCode.claudeProcessWrapper`.
- Консольная сессия попадает в Bridge, если запустить её через
  `claude-bridge-console` (он сам добавляет `--output-format stream-json --input-format
  stream-json --verbose --include-partial-messages --replay-user-messages
  --permission-mode bypassPermissions --allow-dangerously-skip-permissions` и вызывает
  `claude-bridge-wrapper`). Обычный `claude`, запущенный в терминале напрямую, мост не
  видит и не перехватывает.
- Поиск бинарей для консоли: `claude` ищется в `PATH`, затем в `~/.local/bin/claude(.exe)`;
  обёртка — рядом с `claude-bridge-console`, затем в `C:\ProgramData\...`. Переопределить
  можно переменными `CLAUDE_BRIDGE_CLAUDE` и `CLAUDE_BRIDGE_WRAPPER`.
- `claude-bridge-send list` показывает живые сессии, `claude-bridge-send send <pid|sid>
  <текст>` отправляет сообщение в обход браузера (полезно для диагностики).

## Переменные окружения

| Переменная | Назначение |
|---|---|
| `CLAUDE_BRIDGE_LISTEN` | адрес веб-службы, по умолчанию `0.0.0.0:17333`; например `127.0.0.1:17333` — только с этой машины |
| `CLAUDE_BRIDGE_CLAUDE` | путь к `claude` для `claude-bridge-console` |
| `CLAUDE_BRIDGE_WRAPPER` | путь к `claude-bridge-wrapper` для `claude-bridge-console` |
| `BRIDGE_TEST_TEMP` | временный каталог браузерного smoke-теста |
| `CHROME_PATH` | путь к Chrome/Chromium для smoke-теста |

## Как устроено и что проверять при правках

- `main.go` — обёртка `claudeProcessWrapper`: прозрачный passthrough для служебных
  вызовов; для сессий (`--input-format stream-json`) дублирует потоки в
  `session-<pid>-<unix>.jsonl` и открывает TCP на `127.0.0.1` для инъекции сообщений.
  Карта `<pid>.json` пишется в `map/`, порт — случайный.
- `cmd/web` — HTTP/HTTPS-служба и API: `/api/sessions`, `/api/feed`, `/api/send`,
  `/api/answer`, `/api/permission`, `/api/rename`, `/api/models`, `/api/model`,
  `/api/mode`, `/api/stop`, `/api/image`; UI — встроенная страница из `page.go`.
  Авторизация — `requireAccessKey` (`cmd/web/auth.go`), публично без ключа отдаются
  только `/manifest.webmanifest`, иконки и `/pwa-ca.crt`.
- `cmd/console` — запуск новой консольной сессии через обёртку.
- `cmd/send` — консольный клиент карты и инъекции.
- `deploy/` — unit для systemd, скрипты перезапуска/прав, PWA-сертификаты создаются
  службой в `cmd/web/tls_listen.go`.
- Ограничения кадров: инъекция в сессию — не больше 1 МиБ; вложения — до 4 файлов,
  10 МиБ каждый, 20 МиБ всего; в JSON-ответе до 512 КиБ вложения уходят inline
  (изображения, текст, PDF), остальное сохраняется в `attachments/<pid>/` и передаётся
  сессии путём. Всё это важно сохранять при изменении `cmd/web/attachments.go` и
  `send`.

После правок проверяй `go test -count=1 ./...`, `go vet ./...`, сборки под Windows и
Linux; для UI — `node ops/browser-smoke.mjs`. Не коммить `web.key`, `pwa-*`, `map/`,
`session-*.jsonl`, `attachments/` и собранные бинари; `.gitignore` уже это закрывает.

## Известные ограничения

- Видны только сессии, запущенные через обёртку: панель Claude Code (после настройки
  `claudeCode.claudeProcessWrapper`) и консоль через `claude-bridge-console`.
  Уже открытая обычная консольная сессия, а также сессии, запущенные без обёртки, не
  подхватываются.
- Сохранённые диалоги читаются только для просмотра (read-only), без продолжения;
  запуск новой сессии или возобновление неактивной с телефона пока не реализованы.
- Переключение режимов ограничено `manual`, `plan`, `acceptEdits`; Auto/Bypass не
  переключаются. Управление ключами/входом — один статический ключ.
- PWA-сертификат локальный: телефон должен доверять `pwa-ca.crt`; после смены адресов
  хоста сертификат перевыпускается, CA остаётся прежним.
