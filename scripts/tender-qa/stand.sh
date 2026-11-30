#!/usr/bin/env bash
# Локальный стенд «Вопросов и уточнений» на ТЕСТОВОЙ БД (hubtender-qa-pg, см. test-db.sh).
# Бэкенд — docker golang:1.25 (hubtender-qa-api, :3105), фронт — vite dev (:5199).
# .env и прод не используются; все VITE_* заданы явно, внешние сервисы выключены.
#
#   scripts/tender-qa/stand.sh start|stop|status
#
# Логин: qa.coordinator@example.test (админ), qa.ivanov@example.test, qa.petrov@example.test
# (оба с /tenders), qa.sidorov@example.test (без /tenders); пароль qa-stand-123.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DIR="${HOME}/.cache/hubtender-qa-stand"
API_NAME=hubtender-qa-api
API_PORT=3105
WEB_PORT=5199
DB_NAME=hubtender-qa-pg
DB_URL='postgres://postgres:postgres@127.0.0.1:55460/hubtender_qa_test?sslmode=disable'
PIDFILE="$DIR/vite.pid"
LOG="$DIR/vite.log"

prepare() {
  mkdir -p "$DIR"
  if [ ! -f "$DIR/jwt.pem" ]; then
    openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$DIR/jwt.pem" 2>/dev/null
    chmod 644 "$DIR/jwt.pem"   # читает root в контейнере; ключ только для стенда
  fi
  cat > "$DIR/api.env" <<ENV
DATABASE_URL=${DB_URL}
APP_JWT_ISSUER=http://127.0.0.1:${API_PORT}
APP_JWT_AUDIENCE=hubtender-web
APP_JWT_PRIVATE_KEY_PATH=/stand/jwt.pem
APP_ACCESS_TOKEN_TTL_MINUTES=60
APP_REFRESH_TOKEN_TTL_DAYS=7
APP_ENV=development
APP_BASE_URL=http://localhost:${WEB_PORT}
CORS_ORIGINS=http://localhost:${WEB_PORT},http://127.0.0.1:${WEB_PORT}
PORT=${API_PORT}
BIND_HOST=127.0.0.1
LOG_LEVEL=info
DB_MAX_CONNS=10
DB_MIN_CONNS=1
VERIFICATION_AUTO_RUN_ENABLED=false
VERIFICATION_RETENTION_ENABLED=false
AI_ROLLOUT_MAINTENANCE_ENABLED=false
SENTRY_DSN=
SMTP_HOST=
MCP_ENABLED=false
ENV
  chmod 600 "$DIR/api.env"
}

api_running() { [ "$(docker inspect -f '{{.State.Running}}' "$API_NAME" 2>/dev/null || true)" = "true" ]; }
web_running() { [ -f "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; }

wait_http() { # url, попыток
  for _ in $(seq 1 "$2"); do
    curl -fsS -o /dev/null "$1" 2>/dev/null && return 0
    sleep 2
  done
  return 1
}

start() {
  docker inspect "$DB_NAME" >/dev/null 2>&1 || { echo "нет БД $DB_NAME: scripts/tender-qa/test-db.sh" >&2; exit 1; }
  prepare
  docker exec -i -e PGCLIENTENCODING=UTF8 "$DB_NAME" \
    psql -h 127.0.0.1 -U postgres -d hubtender_qa_test -v ON_ERROR_STOP=1 -q -X \
    < "$ROOT/scripts/tender-qa/stand-users.sql" >/dev/null

  if api_running; then
    echo "API уже запущен"
  else
    docker rm -f "$API_NAME" >/dev/null 2>&1 || true
    docker run -d --name "$API_NAME" --network host \
      -v hubtender-gomod:/go/pkg/mod -v hubtender-gocache:/root/.cache/go-build \
      -v "$ROOT/backend":/src:ro -v "$DIR":/stand:ro \
      --env-file "$DIR/api.env" -e GOFLAGS=-buildvcs=false -w /src \
      golang:1.25 sh -c 'nice -n 19 go build -o /tmp/server ./cmd/server && exec nice -n 19 /tmp/server' >/dev/null
    echo "API: сборка и запуск (до нескольких минут при холодном кэше)..."
  fi
  wait_http "http://127.0.0.1:${API_PORT}/health" 150 || { echo "API не поднялся: docker logs $API_NAME" >&2; exit 1; }

  if web_running; then
    echo "vite уже запущен"
  else
    cd "$ROOT"
    VITE_API_URL="http://127.0.0.1:${API_PORT}" VITE_API_REALTIME_ENABLED=true \
    VITE_SENTRY_DSN= VITE_SENTRY_ENVIRONMENT=qa-stand \
      setsid nohup nice -n 19 npx vite --port "$WEB_PORT" --strictPort --host 127.0.0.1 --no-open \
      > "$LOG" 2>&1 < /dev/null &
    echo $! > "$PIDFILE"
  fi
  wait_http "http://127.0.0.1:${WEB_PORT}/" 60 || { echo "vite не поднялся: $LOG" >&2; exit 1; }
  status
}

stop() {
  docker rm -f "$API_NAME" >/dev/null 2>&1 && echo "API остановлен" || true
  if [ -f "$PIDFILE" ]; then
    pid="$(cat "$PIDFILE")"
    if kill -0 "$pid" 2>/dev/null; then
      # setsid: pid = лидер группы; гасим группу vite (npx → node)
      kill -- "-$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true
      echo "vite остановлен"
    fi
    rm -f "$PIDFILE"
  fi
}

status() {
  local a w d
  a=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${API_PORT}/health" || true)
  d=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${API_PORT}/health/db" || true)
  w=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${WEB_PORT}/" || true)
  echo "API  http://127.0.0.1:${API_PORT}  /health=${a} /health/db=${d}  контейнер: $(api_running && echo up || echo down)"
  echo "Фронт http://127.0.0.1:${WEB_PORT}  /=${w}  процесс: $(web_running && echo "up pid $(cat "$PIDFILE")" || echo down)"
}

case "${1:-}" in
  start) start ;;
  stop) stop ;;
  status) status ;;
  *) echo "использование: $0 start|stop|status" >&2; exit 2 ;;
esac
