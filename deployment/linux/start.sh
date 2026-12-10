#!/bin/sh
# Assets 后端启动脚本（前台运行，便于直接看日志）
# 用法：./start.sh
set -e
cd "$(dirname "$0")"
exec ./bin/assetsd -config ./configs/config.yaml
