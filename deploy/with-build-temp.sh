#!/usr/bin/env bash
# 为单次构建或测试分配独立目录。只删除本进程创建的目录。
set -eu

if (( $# == 0 )); then
  echo '用法：with-build-temp.sh <命令> [参数...]' >&2
  exit 2
fi

parent=$(CDPATH= cd -- "${TMPDIR:-/tmp}" && pwd -P)
work_dir=$(mktemp -d -- "$parent/vaultdash-build.XXXXXXXXXX")
cleanup() {
  local status=$?
  trap '' HUP INT TERM
  rm -rf -- "$work_dir" || echo "临时目录清理失败：$work_dir" >&2
  exit "$status"
}
interrupt_build() {
  local child=${!:-}
  trap '' HUP INT TERM
  if [[ -n "$child" ]]; then
    kill -s "$1" -- "-$child" 2>/dev/null || true
    wait "$child" 2>/dev/null || true
  fi
  exit "$2"
}
trap cleanup EXIT
trap 'interrupt_build HUP 129' HUP
trap 'interrupt_build INT 130' INT
trap 'interrupt_build TERM 143' TERM

export TMPDIR="$work_dir" TMP="$work_dir" TEMP="$work_dir" GOTMPDIR="$work_dir"
# 单独的进程组让中断只传给本次构建。显式等待可以立即处理信号，并保留管道输入。
set -m
"$@" <&0 &
set +m
wait "$!"
