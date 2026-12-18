#!/usr/bin/env bash
# 修改下面的默认值，或在启动前通过同名环境变量覆盖。Linux服务器使用。
set +x
export SIM_PROJECT_DIR="${SIM_PROJECT_DIR:-/data/baiyun}"
export SIM_USERS="${SIM_USERS:-100}"                  # 偶数人数，相邻账号配对
export SIM_ROUND_DURATION="${SIM_ROUND_DURATION:-3m}" # 内部报告分段，持续续跑，不是总时长
export SIM_INTERVAL="${SIM_INTERVAL:-1s}"             # 每人间隔；100人/100ms目标约1000条每秒
export SIM_MODE="${SIM_MODE:-all}"                    # all首次准备；run仅使用已有清单
export SIM_PREFIX="${SIM_PREFIX:-sim1205}"            # 改前缀即新批次，密码要与该批次保持一致
export SIM_ACCOUNTS="${SIM_ACCOUNTS:-tools/ws-loadtest/${SIM_PREFIX}.accounts.local.json}"
export SIM_USER_API="${SIM_USER_API:-http://127.0.0.1:8888}"
export SIM_SOCIAL_API="${SIM_SOCIAL_API:-http://127.0.0.1:8889}"
export SIM_WS="${SIM_WS:-ws://127.0.0.1:8890/ws}"
export SIM_ORIGIN="${SIM_ORIGIN:-https://im.heiyao.icu}" # 必须符合服务端WS白名单
export SIM_TIMEOUT="${SIM_TIMEOUT:-10s}"
export SIM_DRAIN="${SIM_DRAIN:-30s}"                  # 发完后等待接收
export SIM_RAMP="${SIM_RAMP:-100ms}"                  # 相邻两条连接建立间隔
export SIM_GO="${SIM_GO:-go}"                        # Go可执行文件名或绝对路径
# 密码使用BAIYUN_LOADTEST_PASSWORD环境变量；留空则启动时隐藏输入，不写在此文件。

export SIM_STATE_DIR="${SIM_STATE_DIR:-/data/sh/chat-sim-state}" # PID、锁与日志目录
set -euo pipefail
umask 077
SCRIPT_PATH=$(readlink -f -- "${BASH_SOURCE[0]}")
mkdir -p -- "$SIM_STATE_DIR"
SIM_STATE_DIR=$(cd -- "$SIM_STATE_DIR" && pwd -P)
export SIM_STATE_DIR
PID_FILE="$SIM_STATE_DIR/worker.pid"
LOG_FILE="$SIM_STATE_DIR/chat-sim.log"
command_name=${1:-start}
if (( $# > 1 )); then echo '用法：./simulate-chat.sh [start|stop|status|logs]' >&2; exit 2; fi

worker_alive() {
  [[ -f "$PID_FILE" ]] || return 1
  read -r worker_pid < "$PID_FILE" || return 1
  [[ "$worker_pid" =~ ^[1-9][0-9]*$ ]] || return 1
  kill -0 "$worker_pid" 2>/dev/null || return 1
  [[ -r "/proc/$worker_pid/cmdline" ]] || return 1
  local cmdline
  cmdline=$(tr '\0' ' ' < "/proc/$worker_pid/cmdline")
  [[ "$cmdline" == *"$SCRIPT_PATH __worker"* ]]
}

case "$command_name" in
  status)
    if worker_alive; then echo "正在运行，PID=$worker_pid；日志：$LOG_FILE"; else echo '未运行'; fi
    exit 0 ;;
  logs) exec tail -n 80 -f -- "$LOG_FILE" ;;
  stop)
    if ! worker_alive; then echo '未运行；未向其他进程发送信号。'; exit 0; fi
    kill -TERM "$worker_pid"
    echo '已请求停止，正在等待当前子进程退出…'
    for ((i=0; i<60; i++)); do
      if ! worker_alive; then echo '模拟聊天已停止。'; exit 0; fi
      sleep 1
    done
    echo "仍在收尾，请执行status/logs检查；PID=$worker_pid。没有强杀。" >&2
    exit 1 ;;
  start|__worker) ;;
  *) echo '用法：./simulate-chat.sh [start|stop|status|logs]' >&2; exit 2 ;;
esac

if [[ "$command_name" == start ]]; then
  for dependency in flock setsid readlink; do
    command -v "$dependency" >/dev/null || { echo "缺少Linux命令：$dependency" >&2; exit 2; }
  done
  exec 9>"$SIM_STATE_DIR/run.lock"
  if ! flock -n 9; then echo '已有模拟任务或子进程正在运行，不重复启动。'; exit 1; fi
  [[ "$SIM_MODE" == all || "$SIM_MODE" == run ]] || { echo 'SIM_MODE只允许all/run' >&2; exit 2; }
  if [[ ! "$SIM_USERS" =~ ^[0-9]{1,5}$ ]]; then echo '人数必须是2至10000的偶数' >&2; exit 2; fi
  users=$((10#$SIM_USERS))
  if (( users<2 || users>10000 || users%2 )); then echo '人数必须是2至10000的偶数' >&2; exit 2; fi
  [[ "$SIM_PREFIX" =~ ^[A-Za-z0-9_]{1,16}$ ]] || { echo '账号前缀格式错误' >&2; exit 2; }
  cd -- "$SIM_PROJECT_DIR"
  [[ -f go.mod && -f tools/ws-loadtest/main.go ]] || { echo '找不到项目工具源码' >&2; exit 2; }
  command -v "$SIM_GO" >/dev/null || { echo '找不到Go' >&2; exit 2; }
  if [[ -z "${BAIYUN_LOADTEST_PASSWORD:-}" ]]; then
    [[ -t 0 ]] || { echo '非交互启动需先设置BAIYUN_LOADTEST_PASSWORD' >&2; exit 2; }
    read -rsp '请输入模拟账号统一密码：' BAIYUN_LOADTEST_PASSWORD
    printf '\n'
  fi
  [[ -n "$BAIYUN_LOADTEST_PASSWORD" ]] || { echo '密码不能为空' >&2; exit 2; }
  export BAIYUN_LOADTEST_PASSWORD
  rm -f -- "$PID_FILE"
  # 独立会话，不依赖FinalShell；锁FD9由worker及其子进程持有。
  setsid "$BASH" "$SCRIPT_PATH" __worker >> "$LOG_FILE" 2>&1 < /dev/null 9>&9 &
  launched=$!
  exec 9>&-
  for ((i=0; i<50; i++)); do
    if worker_alive; then
      echo "后台已启动，PID=$worker_pid；日志：$LOG_FILE"
      echo '不设总时长；用 ./simulate-chat.sh stop 结束。'
      exit 0
    fi
    if ! kill -0 "$launched" 2>/dev/null; then break; fi
    sleep 0.1
  done
  echo "未确认后台启动，请查看：$LOG_FILE" >&2
  exit 1
fi

# 后台监督进程：只构建一次，每轮独立报告，避免无限积累内存统计。
[[ -e /proc/$$/fd/9 ]] || { echo '内部worker必须由start启动' >&2; exit 2; }
child=''
stopping=0
build_dir=''
on_stop() {
  stopping=1
  if [[ -n "$child" ]]; then kill -INT "$child" 2>/dev/null || true; fi
}
cleanup() {
  local result=$?
  trap - EXIT
  if [[ -n "$child" ]] && kill -0 "$child" 2>/dev/null; then
    kill -INT "$child" 2>/dev/null || true
    wait "$child" 2>/dev/null || true
  fi
  if [[ -n "$build_dir" ]]; then rm -f -- "$build_dir/chat-sim"; rmdir -- "$build_dir" 2>/dev/null || true; fi
  if [[ -f "$PID_FILE" ]] && [[ "$(cat "$PID_FILE")" == "$$" ]]; then rm -f -- "$PID_FILE"; fi
  printf '[%s] 后台结束，退出码=%s\n' "$(date -Is)" "$result"
  exit "$result"
}
trap on_stop TERM INT
trap cleanup EXIT
printf '%s\n' "$$" > "$PID_FILE"
cd -- "$SIM_PROJECT_DIR"
build_dir=$(mktemp -d "${TMPDIR:-/tmp}/baiyun-chat-sim.XXXXXXXX")
run_child() {
  if (( stopping )); then return 130; fi
  "$@" &
  child=$!
  local result=0
  wait "$child" || result=$?
  # wait可被监督进程的信号中断；必须等Go处理SIGINT并写报告后再清理。
  if (( stopping )); then wait "$child" 2>/dev/null || true; result=130; fi
  child=''
  return "$result"
}
printf '[%s] 持续模拟启动：%s人，每人间隔%s，内部每%s轮换报告\n' "$(date -Is)" "$SIM_USERS" "$SIM_INTERVAL" "$SIM_ROUND_DURATION"
run_child "$SIM_GO" build -o "$build_dir/chat-sim" ./tools/ws-loadtest || { rc=$?; if (( stopping )); then exit 0; else exit "$rc"; fi; }
mode=$SIM_MODE
round=0
while (( ! stopping )); do
  round=$((round+1))
  printf '[%s] 第%s轮，mode=%s\n' "$(date -Is)" "$round" "$mode"
  if run_child "$build_dir/chat-sim" \
    -mode "$mode" -users "$SIM_USERS" \
    -phone-prefix "$SIM_PREFIX" -accounts "$SIM_ACCOUNTS" \
    -user-api "$SIM_USER_API" -social-api "$SIM_SOCIAL_API" \
    -ws "$SIM_WS" -origin "$SIM_ORIGIN" \
    -duration "$SIM_ROUND_DURATION" -interval "$SIM_INTERVAL" \
    -timeout "$SIM_TIMEOUT" -drain "$SIM_DRAIN" -ramp "$SIM_RAMP"; then
    mode=run
  else
    rc=$?
    if (( stopping )); then exit 0; fi
    echo "第${round}轮失败，退出码=$rc；停止续跑，请查看本轮报告，不自动重发未知消息。" >&2
    exit "$rc"
  fi
done
