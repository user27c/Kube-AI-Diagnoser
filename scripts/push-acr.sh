#!/usr/bin/env bash
# 构建并推送镜像到阿里云 ACR（个人版实例）
#
# 推送前必须先登录（与运行本脚本同一用户）：
#   docker login --username=aliyun6173009061 \
#     crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com
# 密码在 ACR 控制台 → 访问凭证 → 设置/查看固定密码（不是阿里云网页登录密码）
#
# 用法：
#   ./scripts/push-acr.sh              # 默认 v1.0.0
#   ./scripts/push-acr.sh v1.0.5       # 指定标签（推荐）
#   TAG=v1.0.1 ./scripts/push-acr.sh   # 环境变量亦可
#   USE_SUDO=1 ./scripts/push-acr.sh   # 若你平时用 sudo docker login

set -euo pipefail

REGISTRY="crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com"
NAMESPACE="${ACR_NAMESPACE:-kube-ai-diagnoser}"
IMAGE_NAME="${IMAGE_NAME:-diagnoser}"
if [[ $# -gt 0 ]]; then
  TAG="$1"
elif [[ -n "${TAG:-}" ]]; then
  TAG="${TAG}"
else
  TAG="v1.0.0"
fi
FULL_IMAGE="${REGISTRY}/${NAMESPACE}/${IMAGE_NAME}:${TAG}"

DOCKER="${USE_SUDO:+sudo }docker"
DOCKER="${DOCKER:-docker}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

check_login() {
  local cfg="${HOME}/.docker/config.json"
  if [[ "${USE_SUDO:-}" == "1" ]]; then
    cfg="/root/.docker/config.json"
  fi
  if [[ ! -f "${cfg}" ]]; then
    return 1
  fi
  if grep -q "${REGISTRY}" "${cfg}" 2>/dev/null || grep -q "crpi-o08cwsvzvszpfel7" "${cfg}" 2>/dev/null; then
    return 0
  fi
  # auths 可能存不带 https 的 key
  if grep -q "personal.cr.aliyuncs.com" "${cfg}" 2>/dev/null; then
    return 0
  fi
  return 1
}

if ! check_login; then
  echo "ERROR: 未检测到 ACR 登录凭证。"
  echo ""
  echo "请先在本机执行（会提示输入 ACR 固定密码）："
  echo "  docker login --username=aliyun6173009061 ${REGISTRY}"
  echo ""
  echo "若你之前用的是 sudo docker login，请二选一："
  echo "  A) 不用 sudo，当前用户再 login 一次，然后 ./scripts/push-acr.sh"
  echo "  B) USE_SUDO=1 ./scripts/push-acr.sh  （需已 sudo docker login）"
  echo ""
  echo "固定密码设置：ACR 控制台 → 实例 crpi-o08cwsvzvszpfel7 → 访问凭证"
  exit 1
fi

echo "==> Building Linux binary..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/diagnoser ./cmd/diagnoser

echo "==> Building Docker image: ${FULL_IMAGE}"
${DOCKER} build -t "${FULL_IMAGE}" .

echo "==> Pushing to ACR..."
if ! ${DOCKER} push "${FULL_IMAGE}"; then
  echo ""
  echo "ERROR: push 失败。常见原因："
  echo "  1. 密码错误 — 使用 ACR「固定密码」，不是阿里云账号密码"
  echo "  2. sudo/非 sudo 用户不一致 — login 和 push 要用同一用户"
  echo "  3. 仓库未创建 — 命名空间 kube-ai-diagnoser，仓库名 diagnoser"
  echo ""
  echo "手动推送："
  echo "  ${DOCKER} push ${FULL_IMAGE}"
  exit 1
fi

echo ""
echo "SUCCESS: ${FULL_IMAGE}"
echo ""
echo "ACK 部署（复制完整命令，不要用 ... 省略）："
echo "  kubectl set image deployment/kube-ai-diagnoser diagnoser=${FULL_IMAGE} -n kube-system"
echo "  kubectl rollout status deployment/kube-ai-diagnoser -n kube-system"
echo ""
echo "或一键："
echo "  ./scripts/deploy-ack.sh ${TAG}"
echo ""
echo "首次部署还需："
echo "  kubectl apply -f deploy/secret.yaml"
echo "  kubectl apply -f deploy/rbac.yaml"
echo "  kubectl apply -f deploy/configmap.yaml"
echo "  kubectl apply -f deploy/deployment.yaml"
