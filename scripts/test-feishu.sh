#!/usr/bin/env bash
set -euo pipefail

WEBHOOK_URL="${FEISHU_WEBHOOK_URL:-https://www.feishu.cn/flow/api/trigger-webhook/58ff97133e98ac56b2d9c80f6614e276}"
CURL_TIMEOUT="${CURL_TIMEOUT:-15}"

NOW="$(TZ=Asia/Shanghai date +%Y/%m/%d\ %H:%M)"
MSG="${FEISHU_TEST_MSG:-Kube-AI-Diagnoser 连通性测试\\nPod: default/crash-demo\\nReason: Error\\n概述: 容器退出码 1}"
# 将用户传入的真实换行转为 JSON 换行
MSG="${MSG//$'\n'/\\n}"
payload='{"msg_type":"text","time":"'"${NOW}"'","datetime":"'"${NOW}"'","msg":"⏰ '"${NOW}"'\\n'"${MSG}"'"}'

echo "POST ${WEBHOOK_URL}"
resp=$(curl -sS --connect-timeout 10 --max-time "${CURL_TIMEOUT}" -X POST "${WEBHOOK_URL}" \
  -H "Content-Type: application/json" \
  -d "${payload}")

echo "Response: ${resp}"

if echo "${resp}" | grep -q '"code":0'; then
  echo "OK: 飞书 Flow 触发成功，请检查群消息。"
else
  echo "WARN: 响应异常"
  exit 1
fi
