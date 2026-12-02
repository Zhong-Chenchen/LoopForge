# Generic LOOP Webhooks

首版提供项目级通用 JSON Webhook，绑定一个已发布 LOOP。项目负责人、维护者或平台管理员通过登录 API 管理入口；接收端不需要平台会话。

## 创建入口

`POST /api/webhooks?projectId=<project>`

```json
{"workflowId":"loop-id","name":"CI result","headerNames":["x-ci-source"]}
```

响应仅在创建时返回一次随机 `secret`。请将其放入安全存储；平台只保存哈希。接收 URL 为 `/api/webhooks/<id>`。

## 触发

`POST /api/webhooks/<id>`，请求头：

- `X-LoopForge-Webhook-Secret`：创建响应中的 secret
- `X-LoopForge-Event-ID`：调用方稳定、最长 256 字节的事件 ID
- `Content-Type: application/json`

请求体上限为 1 MiB，必须为合法 JSON。相同入口和事件 ID 只创建一次 Run，重复请求返回原 `runId` 与 `duplicate: true`。成功返回 `201 {"runId":"...","duplicate":false}`。

原始 JSON 请求体和入口配置时选定的请求头归档为 Run 产物，并在本机和远程 Runner 的每个节点工作区以同一约定提供：

- `.agentflow/inputs/webhook/body.json`
- `.agentflow/inputs/webhook/headers.json`

入口触发记录在 `Run.executionContext.webhookTriggerId` 和 `webhookEventId`。后续版本将增加 HMAC 签名、配置更新/轮换、更多头部策略、重放 API 与 UI 设置页；首版只支持共享密钥和 JSON。
