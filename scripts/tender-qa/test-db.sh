#!/usr/bin/env bash
# Локальная тестовая БД «Вопросов и уточнений»: контейнер hubtender-qa-pg
# (postgres:17, 127.0.0.1:55460, БД hubtender_qa_test, пароль postgres).
# Каждый запуск пересоздаёт ТОЛЬКО свой контейнер: схема db/yandex/sql/*.sql,
# затем db/yandex/incremental/*.sql по имени, затем scripts/tender-qa/seed.sql.
# Прод и .env не используются; чужие контейнеры не трогаются.
#
#   scripts/tender-qa/test-db.sh            # пересоздать и накатить
#   scripts/tender-qa/test-db.sh stop       # остановить и удалить контейнер
#
# DSN для go test:
#   HUBTENDER_TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:55460/hubtender_qa_test?sslmode=disable'
set -euo pipefail

NAME=hubtender-qa-pg
PORT=55460
DB=hubtender_qa_test
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

if [ "${1:-}" = "stop" ]; then
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  echo "$NAME удалён"
  exit 0
fi

docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" -p "127.0.0.1:${PORT}:5432" \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB="$DB" \
  postgres:17 >/dev/null

# Образ postgres после init перезапускается: ждём ответ по TCP несколько раз подряд.
ok=0
for _ in $(seq 1 90); do
  if docker exec "$NAME" pg_isready -h 127.0.0.1 -U postgres -d "$DB" >/dev/null 2>&1; then
    ok=$((ok + 1))
    [ "$ok" -ge 3 ] && break
  else
    ok=0
  fi
  sleep 1
done
[ "$ok" -ge 3 ] || { echo "БД не поднялась" >&2; exit 1; }

psql_file() {
  docker exec -i -e PGCLIENTENCODING=UTF8 "$NAME" \
    psql -h 127.0.0.1 -U postgres -d "$DB" -v ON_ERROR_STOP=1 -q -X < "$1" >/dev/null
}

docker exec "$NAME" psql -h 127.0.0.1 -U postgres -d "$DB" -v ON_ERROR_STOP=1 -q -X \
  -c 'CREATE EXTENSION IF NOT EXISTS pgcrypto; CREATE EXTENSION IF NOT EXISTS "uuid-ossp";'

for f in "$ROOT"/db/yandex/sql/*.sql; do
  echo "схема: $(basename "$f")"
  psql_file "$f"
done
for f in $(ls "$ROOT"/db/yandex/incremental/*.sql | sort); do
  echo "инкремент: $(basename "$f")"
  psql_file "$f"
done
echo "сид"
psql_file "$ROOT/scripts/tender-qa/seed.sql"

echo "готово: postgres://postgres:postgres@127.0.0.1:${PORT}/${DB}?sslmode=disable"
