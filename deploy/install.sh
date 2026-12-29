#!/usr/bin/env bash
set -euo pipefail

# OpenVOD CMS v1.0 GA - One-Command Linux Production Installer
echo "=========================================="
echo "   OpenVOD CMS v1.0 GA 一键生产部署脚本"
echo "=========================================="

if ! command -v docker >/dev/null 2>&1; then
  echo "[ERROR] 未检测到 Docker，请先安装 Docker: curl -fsSL https://get.docker.com | sh"
  exit 1
fi

# Run inside current repo root if deploy/docker-compose.yml exists, otherwise use OPENVOD_DIR
if [ ! -f "deploy/docker-compose.yml" ]; then
  SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  if [ -f "${SCRIPT_DIR}/docker-compose.yml" ]; then
    cd "${SCRIPT_DIR}/.."
  else
    echo "[ERROR] 请在 OpenVOD 仓库根目录下执行 bash deploy/install.sh"
    exit 1
  fi
fi

rand_hex() {
  openssl rand -hex "$1" 2>/dev/null || head -c "$1" /dev/urandom | od -An -tx1 | tr -d ' \n'
}

if [ ! -f ".env" ]; then
  DB_PASS="$(rand_hex 16)"
  JWT_SECRET="$(rand_hex 32)"
  PLAY_SECRET="$(rand_hex 32)"
  ADMIN_PATH="/panel-$(rand_hex 4)"
  cat > .env <<EOF
OPENVOD_DB_PASSWORD=${DB_PASS}
OPENVOD_JWT_SECRET=${JWT_SECRET}
OPENVOD_PLAY_SIGN_SECRET=${PLAY_SECRET}
OPENVOD_ADMIN_PATH=${ADMIN_PATH}
OPENVOD_BASE_URL=http://localhost:8080
EOF
  chmod 600 .env
  echo "[OK] 已生成随机强密钥与隐藏后台入口: ${ADMIN_PATH}"
fi

echo "[INFO] 正在构建并启动 PostgreSQL + Redis + OpenVOD (production) + Transcoder..."
docker compose --env-file .env -f deploy/docker-compose.yml up -d --build

echo ""
echo "=========================================="
echo " 部署完成！请打开以下后台入口完成首次 Web 安装向导（创建你自己的管理员账号与密码）："
source .env
echo " 后台入口: ${OPENVOD_BASE_URL}${OPENVOD_ADMIN_PATH}/"
echo " 站点前台: ${OPENVOD_BASE_URL}/"
echo " 密钥配置已保存在当前目录 .env（权限 600）"
echo "=========================================="
