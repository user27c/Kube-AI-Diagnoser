# 阿里云 ACK 部署指南

## 1. 飞书 Webhook（已验证）

你的地址是**飞书自动化 Flow Webhook**，不是群机器人 Webhook：

```
https://www.feishu.cn/flow/api/trigger-webhook/5901586a3657205b1ead171400304078
```

连通性测试返回 `{"code":0,"msg":"success"}`，说明触发成功。

项目已自动识别 Flow URL，推送**扁平 JSON**（供自动化流程使用），字段包括：

- `namespace`, `pod_name`, `reason`, `severity`
- `summary`, `root_cause`, `evidence`, `remediation_steps`
- `confidence`, `degraded`, `source`

请在飞书自动化里配置后续动作（发消息到群、写多维表格等），否则只会触发流程但看不到消息。

> 安全提示：Webhook URL 相当于密钥，请勿公开分享；如已泄露建议在飞书侧重新生成。

---

## 2. 构建并推送 ACR 镜像

### 2.1 在 ACR 控制台创建镜像仓库

1. 打开 [容器镜像服务 ACR](https://cr.console.aliyun.com/)
2. 个人版实例：`crpi-o08cwsvzvszpfel7`（成都）
3. **创建命名空间**，例如 `kube-ai-diagnoser`（需与 push 路径一致）
4. **创建镜像仓库** `diagnoser`，设为公开或私有

### 2.2 本地登录（关键）

**密码是 ACR「固定密码」**（控制台 → 访问凭证 → 设置固定密码），**不是**阿里云网页登录密码。

**必须用与 push 相同的用户登录**（不要混用 sudo）：

```bash
docker login --username=aliyun6173009061 \
  crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com
```

若之前用了 `sudo docker login`，要么当前用户再 login 一次，要么：

```bash
USE_SUDO=1 ./scripts/push-acr.sh
```

验证是否已登录：

```bash
grep crpi-o08cwsvzvszpfel7 ~/.docker/config.json
# 有输出说明当前用户已保存 ACR 凭证
```

### 2.3 构建并推送

```bash
# 本地编译 Linux 二进制 + 打镜像（避免拉 golang 基础镜像失败）
make docker-push IMAGE=crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com/<你的命名空间>/diagnoser:v1.0.0
```

当前 `deploy/deployment.yaml` 中镜像为：

```
crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com/kube-ai-diagnoser/diagnoser:v1.0.0
```

若命名空间不同，请改 `Makefile` 的 `IMAGE` 和 `deployment.yaml`。

**上次 push 失败原因**：ACR 中可能尚未创建 `kube-ai-diagnoser/diagnoser` 仓库，或登录 token 权限不足。在控制台创建仓库后重试即可。

---

## 3. 部署到 ACK

```bash
# 配置 kubectl 连接 ACK 集群
kubectl cluster-info

# 编辑 Secret：填入 AI_API_KEY
vim deploy/secret.example.yaml

kubectl apply -f deploy/secret.example.yaml
kubectl apply -f deploy/rbac.yaml
kubectl apply -f deploy/configmap.yaml
kubectl apply -f deploy/deployment.yaml

kubectl get pods -n kube-system -l app=kube-ai-diagnoser
kubectl logs -n kube-system -l app=kube-ai-diagnoser -f
```

### 私有 ACR 拉取

若镜像是私有的，在 ACK 创建 pull secret 并在 Deployment 中引用：

```bash
kubectl create secret docker-registry acr-secret \
  --docker-server=crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com \
  --docker-username=aliyun6173009061 \
  --docker-password=<ACR固定密码> \
  -n kube-system
```

---

## 4. 验证

```bash
kubectl run crash-demo --image=busybox --restart=Never -- sh -c "exit 1"
```

预期：diagnoser 捕获 Warning Event → 去重 → AI 诊断（或降级）→ 触发飞书 Flow。

---

## 6. 当前已部署环境（2026-06-12）

通过阿里云 CLI / MCP 已在 **成都** 创建并部署：

| 项 | 值 |
|---|---|
| ACK 集群 | `kube-ai-diagnoser`（Serverless / ASK） |
| Cluster ID | `ca1082ff149c843a0af0438ce5134c16c` |
| 地域 | `cn-chengdu` |
| 镜像 | `crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com/kube-ai-diagnoser/diagnoser:v1.0.1` |
| AI | DeepSeek `deepseek-v4-flash` |
| 飞书 | Flow Webhook 已配置 |

本地 kubeconfig：`.kube/ack-config`（已 gitignore）

```bash
export KUBECONFIG=~/Dev/Work_Projects/Kube-AI-Diagnoser/.kube/ack-config
kubectl get pods -n kube-system -l app=kube-ai-diagnoser
kubectl logs -n kube-system -l app=kube-ai-diagnoser -f
```

验证告警：

```bash
kubectl run crash-test --image=busybox --restart=Never -- sh -c "exit 1"
```


Pod 需能访问：

| 目标 | 用途 |
|------|------|
| `openrouter.ai` | LLM API（或改为国内 DashScope） |
| `www.feishu.cn` | Flow Webhook |

ACK 节点需有公网出口或 NAT。
