#!/usr/bin/env bash
# Kube-AI-Diagnoser 一键端到端测试
# 验证：集群连通 → diagnoser 健康 → 触发故障 Pod → AI 诊断 → 飞书通知
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NAMESPACE="${NAMESPACE:-kube-system}"
APP_LABEL="app=kube-ai-diagnoser"
WAIT_TIMEOUT="${WAIT_TIMEOUT:-90}"
POD_NAME="e2e-crash-$(date +%s)"
SKIP_FEISHU_PRECHECK="${SKIP_FEISHU_PRECHECK:-0}"

# kubeconfig：优先环境变量，其次项目内 ACK 配置
if [[ -z "${KUBECONFIG:-}" && -f "${ROOT}/.kube/ack-config" ]]; then
  export KUBECONFIG="${ROOT}/.kube/ack-config"
fi

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GREEN}✓${NC} $*"; }
fail() { echo -e "${RED}✗${NC} $*"; exit 1; }
info() { echo -e "${YELLOW}→${NC} $*"; }

resolve_feishu_webhook() {
  if [[ -n "${FEISHU_WEBHOOK_URL:-}" ]]; then
    echo "${FEISHU_WEBHOOK_URL}"
    return
  fi
  if [[ -f "${ROOT}/deploy/secret.yaml" ]]; then
    grep 'FEISHU_WEBHOOK_URL' "${ROOT}/deploy/secret.yaml" | head -1 \
      | sed -E 's/.*FEISHU_WEBHOOK_URL:[[:space:]]*"?([^"]*)"?.*/\1/'
  fi
}

cleanup() {
  kubectl delete pod "${POD_NAME}" -n default --ignore-not-found --wait=false 2>/dev/null || true
}
trap cleanup EXIT

echo "========================================"
echo " Kube-AI-Diagnoser 一键 E2E 测试"
echo "========================================"
echo ""

# 1. 集群连通
info "检查 Kubernetes 集群连通性..."
kubectl cluster-info >/dev/null 2>&1 || fail "无法连接集群，请设置 KUBECONFIG"
pass "集群连接正常"

# 2. diagnoser 部署状态
info "检查 diagnoser 部署状态..."
ready=$(kubectl get deployment kube-ai-diagnoser -n "${NAMESPACE}" -o jsonpath='{.status.readyReplicas}' 2>/dev/null || echo "0")
if [[ "${ready}" != "1" ]]; then
  kubectl get pods -n "${NAMESPACE}" -l "${APP_LABEL}" 2>/dev/null || true
  fail "diagnoser 未就绪 (readyReplicas=${ready})"
fi
image=$(kubectl get deployment kube-ai-diagnoser -n "${NAMESPACE}" -o jsonpath='{.spec.template.spec.containers[0].image}')
image_tag="${image##*/}"
if [[ "${image}" == *"..."* ]]; then
  fail "Deployment 镜像名异常 (${image})，请用完整 ACR 地址重新 set image"
fi
pass "diagnoser 运行中 (镜像: ${image_tag})"

# 3. 健康检查
info "检查 /healthz..."
health=$(kubectl exec -n "${NAMESPACE}" deploy/kube-ai-diagnoser -- wget -qO- http://127.0.0.1:8080/healthz 2>/dev/null || echo "fail")
[[ "${health}" == "ok" ]] || fail "healthz 检查失败: ${health}"
pass "healthz 正常"

# 4. 飞书 Webhook 连通（可选，失败不阻断）
if [[ "${SKIP_FEISHU_PRECHECK}" == "1" ]]; then
  echo -e "${YELLOW}!${NC} 已跳过飞书 Webhook 预检 (SKIP_FEISHU_PRECHECK=1)"
else
  info "检查飞书 Webhook 连通性..."
  webhook="$(resolve_feishu_webhook || true)"
  if [[ -n "${webhook}" ]]; then
    if FEISHU_WEBHOOK_URL="${webhook}" \
       FEISHU_TEST_MSG="[E2E预检] Kube-AI-Diagnoser 测试开始..." \
       "${ROOT}/scripts/test-feishu.sh" >/dev/null 2>&1; then
      pass "飞书 Webhook 连通正常"
    else
      echo -e "${YELLOW}!${NC} 飞书 Webhook 预检失败或超时（继续测试，可单独运行 ./scripts/test-feishu.sh 排查）"
    fi
  else
    echo -e "${YELLOW}!${NC} 未找到飞书 Webhook 配置，跳过预检"
  fi
fi

# 5. 制造故障 Pod
info "创建故障 Pod: ${POD_NAME} ..."
kubectl run "${POD_NAME}" \
  --image=busybox \
  --restart=Never \
  --namespace=default \
  -- sh -c "exit 1" >/dev/null

# 等待 Pod 进入失败状态
for i in $(seq 1 30); do
  phase=$(kubectl get pod "${POD_NAME}" -n default -o jsonpath='{.status.phase}' 2>/dev/null || echo "")
  if [[ "${phase}" == "Failed" ]]; then
    break
  fi
  sleep 1
done
pass "故障 Pod 已创建 (phase=$(kubectl get pod "${POD_NAME}" -n default -o jsonpath='{.status.phase}'))"

# 6. 等待 diagnoser 处理并发送飞书
info "等待 diagnoser 诊断并推送飞书 (最多 ${WAIT_TIMEOUT}s) ..."
found=0
logs=""
for i in $(seq 1 "${WAIT_TIMEOUT}"); do
  logs=$(kubectl logs -n "${NAMESPACE}" -l "${APP_LABEL}" --since=2m 2>/dev/null || true)
  if echo "${logs}" | grep -q "${POD_NAME}" && echo "${logs}" | grep -q "notification sent"; then
    found=1
    echo "${logs}" | grep "${POD_NAME}" | tail -5
    break
  fi
  sleep 1
done

if [[ "${found}" -ne 1 ]]; then
  echo ""
  echo "最近 diagnoser 日志："
  kubectl logs -n "${NAMESPACE}" -l "${APP_LABEL}" --tail=20 2>/dev/null || true
  fail "未检测到 ${POD_NAME} 的诊断完成日志，请检查 diagnoser"
fi
pass "诊断流水线完成 (pod=${POD_NAME})"

# 7. 确认 AI 非降级（尽力检查）
if echo "${logs}" | grep "${POD_NAME}" | grep -q '"degraded":false'; then
  pass "AI 诊断成功（非降级模式）"
elif echo "${logs}" | grep "${POD_NAME}" | grep -q '"degraded":true'; then
  echo -e "${YELLOW}!${NC} AI 降级模式触发（DeepSeek 不可用时会走原始现场兜底，飞书仍会通知）"
else
  pass "飞书通知已发送"
fi

echo ""
echo "========================================"
echo -e " ${GREEN}全部测试通过！${NC}"
echo " Pod: default/${POD_NAME}"
echo "========================================"
