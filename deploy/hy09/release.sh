#!/usr/bin/env bash
# 只在已运行原 IM Compose 的 Linux 主机使用。不给新 RPC 发布宿主机端口。
set -euo pipefail
umask 077
export HY09_ROOT="$(cd "$(dirname "$0")" && pwd)"
project=${HY09_PROJECT:-/data/baiyun}
export HY09_RUNTIME="$project/.hy09-runtime"
db=${HY09_DATABASE:-bydatabase}
origin=${HY09_ORIGIN:-http://127.0.0.1:13010}
cd "$project"
test -s docker-compose.yml && test -s .env || exit 2
test "$(uname -m)" = x86_64 || exit 2
(cd "$HY09_ROOT" && sha256sum --check --quiet SHA256SUMS)
chmod 755 "$HY09_ROOT"/bin/*
base=(docker compose --env-file "$project/.env" -f "$project/docker-compose.yml")
ws=$("${base[@]}" ps -q im-ws)
test -n "$ws" || { echo 'No existing IM WebSocket container'; exit 2; }
export HY09_RUNTIME_IMAGE=$(docker inspect --format '{{.Config.Image}}' "$ws")
test -n "$HY09_RUNTIME_IMAGE"
services=(account-rpc account-api promotion-rpc promotion-api trade-rpc trade-api)
if [[ ${1:-} == prepare ]]; then
 "$HY09_ROOT/bin/hy-migrate" -prepare "$project" -runtime "$HY09_RUNTIME" -origin "$origin"
fi
test -s "$HY09_RUNTIME/release.env" && test -s "$HY09_RUNTIME/im.yaml" || { echo 'Run prepare first'; exit 2; }
stack=(docker compose --env-file "$project/.env" --env-file "$HY09_RUNTIME/release.env" -f "$project/docker-compose.yml" -f "$HY09_ROOT/compose.yaml")
"${stack[@]}" config --quiet
rehearse() {
 "${stack[@]}" run --rm --no-deps -T hy-migrate -database "$db" "$@"
}
probe() {
 local path status
 for path in / /api/game-account-info/page /api/user-coupons/page /api/orders/notices /api/im/conversations /api/social/friends; do
  status=$(curl --max-time 8 -sS -o /dev/null -w '%{http_code}' "http://127.0.0.1:13010$path") || return 1
  case "$path" in
    /|/api/game-account-info/page) [[ $status == 200 ]] || return 1 ;;
    *) [[ $status == 401 ]] || return 1 ;;
  esac
 done
 echo 'HY-09 HTTP smoke passed'
}
restore_ws() {
 "${base[@]}" up -d --no-deps --no-build --force-recreate im-ws
}
case ${1:-} in
 prepare)
  rehearse
  "${stack[@]}" run --rm --no-deps -T hy-site nginx -t
  ;;
 apply)
  test -s "${HY09_VERIFIED_BACKUP:?missing verified backup file}" || exit 3
  rehearse
  rehearse -apply
  "${stack[@]}" up -d --no-deps --no-build "${services[@]}" hy-site
  for i in {1..15}; do if probe;then break;fi;sleep 2;done
  probe
  if ! "${stack[@]}" up -d --no-deps --no-build im-ws;then restore_ws;exit 1;fi
  for i in {1..15};do
   if [[ $(curl -s -o /dev/null --max-time 3 -w '%{http_code}' -H "Origin: $origin" http://127.0.0.1:13010/ws || true) == 401 ]];then
      probe;echo 'HY-09 WebSocket authentication check passed';exit 0
   fi
   sleep 2
  done
  restore_ws
  exit 1
  ;;
 status) "${stack[@]}" ps;probe ;;
 rollback)
  # 仅撤回应用，表和密钥保留，先确认无未完成的订单。
  "${stack[@]}" stop hy-site
  restore_ws
  "${stack[@]}" stop "${services[@]}"
  ;;
 *) echo "usage: bash release.sh prepare|apply|status|rollback";exit 2;;
esac
