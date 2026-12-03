# Нурасланбек (Aslanbek2bit) — Data & Database

Твоя часть: база данных и демо-данные, посещаемость с лимитом 30%, уведомления, самоотметка по коду, импорт из WSP.

Всего 14 файлов в 4 коммитах. Подготовка и общий порядок — в `README.md` этой папки.

## Команды

Канат уже запушил основу в `main`. Открой терминал (на Windows — Git Bash) в папке, где рядом лежат `project-ums` и `push-kit`:

```bash
git clone https://github.com/shishl0/ums-project.git
cd ums-project
git switch -c database-attendance
```

### Коммит 1. Database schema and demo data

```bash
bash ../push-kit/copy.sh ../push-kit/lists/aslanbek-1.txt ../project-ums
git add -A
git commit -m "Database schema and demo data"
```

Файлы (4):
- `db-init/01-test-db.sql`
- `internal/db/db.go`
- `internal/db/schema.sql`
- `internal/db/seed.sql`

### Коммит 2. Attendance with the 30% absence limit

```bash
bash ../push-kit/copy.sh ../push-kit/lists/aslanbek-2.txt ../project-ums
git add -A
git commit -m "Attendance with the 30% absence limit"
```

Файлы (1):
- `internal/api/attendance.go`

### Коммит 3. Notifications and check-in by code

```bash
bash ../push-kit/copy.sh ../push-kit/lists/aslanbek-3.txt ../project-ums
git add -A
git commit -m "Notifications and check-in by code"
```

Файлы (5):
- `internal/api/checkin.go`
- `internal/api/notifications.go`
- `web/css/notify.css`
- `web/js/views/checkin.js`
- `web/js/views/notifications.js`

### Коммит 4. Import from WSP: catalog, news, transcript

```bash
bash ../push-kit/copy.sh ../push-kit/lists/aslanbek-4.txt ../project-ums
git add -A
git commit -m "Import from WSP: catalog, news, transcript"
```

Файлы (4):
- `internal/api/wsp.go`
- `internal/api/wspfolder.go`
- `internal/api/wspnews.go`
- `web/js/views/wsp.js`

## Отправить и открыть pull request

```bash
git push -u origin database-attendance
```

Открой ссылку, которую покажет git, нажми **Create pull request**, в Reviewers выбери Нурдана. Вольёт Канат, когда PR одобрят.

Если потом нужно что-то поправить в своих файлах: поправь, сделай `git add -A`, `git commit -m "..."` и `git push` в ту же ветку, PR обновится сам.
