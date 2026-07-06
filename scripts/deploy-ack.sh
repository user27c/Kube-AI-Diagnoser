#!/usr/bin/env bash
# 更新 ACK 上 kube-ai-diagnoser 的镜像（使用完整 ACR 地址，避免 ... 占位符误用）
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TAG="${1:-v1.0.7}"
REGISTRY="crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com"
NAMESPACE="${ACR_NAMESPACE:-kube-ai-diagnoser}"
IMAGE_NAME="${IMAGE_NAME:-diagnoser}"
K8S_NS="${K8S_NAMESPACE:-kube-system}"
FULL_IMAGE="${REGISTRY}/${NAMESPACE}/${IMAGE_NAME}:${TAG}"

if [[ -z "${KUBECONFIG:-}" && -f "${ROOT}/.kube/ack-config" ]]; then
  export KUBECONFIG="${ROOT}/.kube/ack-config"
fi

if [[ "${FULL_IMAGE}" == *"..."* ]]; then
  echo "ERROR: 镜像地址不能包含 ..."
  exit 1
fi

echo "==> 更新镜像: ${FULL_IMAGE}"
kubectl set image deployment/kube-ai-diagnoser diagnoser="${FULL_IMAGE}" -n "${K8S_NS}"
kubectl rollout status deployment/kube-ai-diagnoser -n "${K8S_NS}" --timeout=120s

echo ""
echo "SUCCESS: $(kubectl get deployment kube-ai-diagnoser -n "${K8S_NS}" -o jsonpath='{.spec.template.spec.containers[0].image}')"
kubectl get pods -n "${K8S_NS}" -l app=kube-ai-diagnoser
