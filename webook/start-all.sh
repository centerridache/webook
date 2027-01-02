#!/usr/bin/env bash
# 在服务器上启动 webook 相关 Go 服务（不含 payment）。
# 用法（在任意目录执行均可）：
#   bash /root/webook/webook/start-all.sh start    # 例：阿里云上常见路径
#   bash /path/to/mygo/webook/start-all.sh start   # 与仓库一致：mygo/webook/start-all.sh
#   bash .../start-all.sh stop | status | ports | restart
#
# 请先在本机起好依赖（与 config 中地址一致），例如：
#   cd /root/webook/webook && docker compose up -d mysql8 redis etcd kafka
#   （compose 文件所在目录按你实际放置为准）
#
# 默认 RUN_CMD=go run . 时，首次会在各进程里下载依赖，8080 要等编译+启动完成后才有。
# start 时会先执行一次 go mod download（可用 SKIP_MOD_DOWNLOAD=1 跳过）。生产建议 go build 后只跑二进制。

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# 支持两种目录结构：
# A) 仓库：.../mygo/go.mod ，脚本在 .../mygo/webook/start-all.sh → 服务在 mygo/webook/*/ ，网关在 mygo/webook/
# B) 服务器：.../webook/go.mod ，脚本在 .../webook/webook/start-all.sh → 服务在 webook/webook/*/ ，网关在 webook/webook/
if [[ -f "${SCRIPT_DIR}/../go.mod" ]]; then
    MYGO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
    WEBOOK_ROOT="${MYGO_ROOT}/webook"
elif [[ -f "${SCRIPT_DIR}/go.mod" ]]; then
    MYGO_ROOT="${SCRIPT_DIR}"
    WEBOOK_ROOT="${SCRIPT_DIR}"
else
    echo "error: cannot find go.mod next to script or in parent of script dir." >&2
    echo "  SCRIPT_DIR=${SCRIPT_DIR}" >&2
    exit 1
fi

LOG_DIR="${SCRIPT_DIR}/logs"
mkdir -p "${LOG_DIR}"

RUN_CMD="${RUN_CMD:-go run .}"

# 与各服务 config/dev.yaml（或 follow/config.yaml）中监听端口一致；不含 payment。
# stop 时按端口兜底杀进程，避免 go run 子进程与 pid 文件不一致导致「端口仍被占用」。
WEBOOK_SERVICE_PORTS="8080 8081 8070 8076 8082 8090 8096 8097 8098 8099 8100 8101 50052"

ss_listening_on_port() {
    local port="$1"
    ss -tlnp 2>/dev/null | awk -v pat=":${port}\$" 'NR > 1 && $4 ~ pat'
}

kill_listeners_on_webook_ports() {
    local sig="$1"
    local port pid
    for port in ${WEBOOK_SERVICE_PORTS}; do
        while read -r pid; do
            [[ -z "${pid}" ]] && continue
            if kill -0 "${pid}" 2>/dev/null; then
                if [[ "${sig}" == "KILL" ]]; then
                    echo "  KILL pid=${pid} (port ${port})"
                    kill -9 "${pid}" 2>/dev/null || true
                else
                    echo "  TERM pid=${pid} (port ${port})"
                    kill "${pid}" 2>/dev/null || true
                fi
            fi
        done < <(ss_listening_on_port "${port}" | grep -oE 'pid=[0-9]+' | cut -d= -f2 | sort -u || true)
    done
}

warn_if_ports_busy() {
    local port busy=()
    for port in ${WEBOOK_SERVICE_PORTS}; do
        if [[ -n "$(ss_listening_on_port "${port}")" ]]; then
            busy+=("${port}")
        fi
    done
    if ((${#busy[@]})); then
        echo "warning: 以下端口已有监听，启动可能报 bind: address already in use：${busy[*]}" >&2
        echo "  先执行: bash $0 stop   或: bash $0 ports" >&2
    fi
}

start_one() {
    local name="$1"
    local subdir="$2"
    local workdir="${WEBOOK_ROOT}/${subdir}"
    if [[ ! -d "${workdir}" ]]; then
        echo "error: missing directory ${workdir}" >&2
        exit 1
    fi
    echo "starting ${name} (cwd=${workdir}) ..."
    nohup bash -c "cd '${workdir}' && exec ${RUN_CMD}" >>"${LOG_DIR}/${name}.log" 2>&1 &
    echo $! >"${LOG_DIR}/${name}.pid"
    sleep 0.4
}

start_gateway() {
    local workdir="${WEBOOK_ROOT}"
    echo "starting webook-gateway (cwd=${workdir}) ..."
    nohup bash -c "cd '${workdir}' && exec ${RUN_CMD}" >>"${LOG_DIR}/webook-gateway.log" 2>&1 &
    echo $! >"${LOG_DIR}/webook-gateway.pid"
}

cmd_start() {
    command -v go >/dev/null 2>&1 || {
        echo "error: go not found in PATH" >&2
        exit 1
    }
    echo "MYGO_ROOT=${MYGO_ROOT}  (Go module root)"
    echo "WEBOOK_ROOT=${WEBOOK_ROOT}  (gateway + services)"
    echo "LOG_DIR=${LOG_DIR}"
    echo "RUN_CMD=${RUN_CMD}"
    echo ""

    # 避免多个 go run 同时抢下载同一批模块；首次仍可能较慢，属正常
    if [[ "${RUN_CMD}" == "go run ." && "${SKIP_MOD_DOWNLOAD:-0}" != "1" ]]; then
        echo "go mod download in ${MYGO_ROOT} (set SKIP_MOD_DOWNLOAD=1 to skip) ..."
        (cd "${MYGO_ROOT}" && go mod download)
        echo ""
    fi

    warn_if_ports_busy

    # gRPC / 微服务（按常见依赖顺序；payment 不包含）
    start_one "account" "account"
    start_one "comment" "comment"
    start_one "follow" "follow"
    start_one "interactive" "interactive"
    start_one "search" "search"
    start_one "feed" "feed"
    start_one "tag" "tag"
    start_one "reward" "reward"

    start_gateway

    echo ""
    echo "done. logs: ${LOG_DIR}/*.log   pids: ${LOG_DIR}/*.pid"
    echo "HTTP gateway: http://127.0.0.1:8080  (see webook-gateway.log)"
    echo "若 curl 8080 仍 refused：tail -f ${LOG_DIR}/webook-gateway.log 直到出现监听/就绪日志（go run 首次编译较慢）。"
}

cmd_stop() {
    local f pid
    for f in "${LOG_DIR}"/*.pid; do
        [[ -e "${f}" ]] || continue
        pid="$(cat "${f}" 2>/dev/null || true)"
        if [[ -n "${pid}" ]] && kill -0 "${pid}" 2>/dev/null; then
            echo "stopping pid ${pid} (${f}) ..."
            kill "${pid}" 2>/dev/null || true
        fi
        rm -f "${f}"
    done
    echo "stop sent (SIGTERM). check processes if any did not exit."

    # go run 时 pid 与真正监听端口的进程常不一致；按本套服务占用的端口统一清理
    echo "cleaning TCP listeners on webook service ports: ${WEBOOK_SERVICE_PORTS}"
    kill_listeners_on_webook_ports TERM
    sleep 2
    kill_listeners_on_webook_ports KILL
    echo "port cleanup done. verify: bash $0 ports"
}

cmd_ports() {
    local port
    echo "WEBOOK_SERVICE_PORTS=${WEBOOK_SERVICE_PORTS}"
    echo ""
    for port in ${WEBOOK_SERVICE_PORTS}; do
        echo "--- :${port} ---"
        local matched
        matched="$(ss_listening_on_port "${port}")"
        if [[ -n "${matched}" ]]; then
            echo "${matched}"
        else
            echo "(no listener)"
        fi
        echo ""
    done
}

cmd_restart() {
    cmd_stop
    echo ""
    cmd_start
}

cmd_status() {
    local f pid name
    for f in "${LOG_DIR}"/*.pid; do
        [[ -e "${f}" ]] || continue
        name="$(basename "${f}" .pid)"
        pid="$(cat "${f}" 2>/dev/null || true)"
        if [[ -n "${pid}" ]] && kill -0 "${pid}" 2>/dev/null; then
            echo "running  ${name}  pid=${pid}"
        else
            echo "stopped  ${name}  (pid file stale or empty)"
        fi
    done
}

case "${1:-start}" in
    start) cmd_start ;;
    stop) cmd_stop ;;
    status) cmd_status ;;
    ports) cmd_ports ;;
    restart) cmd_restart ;;
    *)
        echo "Usage: $0 {start|stop|status|ports|restart}" >&2
        echo "Optional env: RUN_CMD=... (default go run .); SKIP_MOD_DOWNLOAD=1 skips go mod download." >&2
        exit 1
        ;;
esac
