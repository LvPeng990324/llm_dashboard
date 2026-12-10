# llmrelay

按请求次数计费的 LLM API 分发平台。签发的每个 API Key 都有独立的过期时间与可请求次数额度（如 1000 次日卡、10000 次周卡），客户端以 OpenAI 兼容格式接入，平台负责鉴权、扣次与转发。

## 与 peng_api 的差异

| 维度 | peng_api | llmrelay |
|---|---|---|
| 定位 | 个人自用网关 | 带计费的对外分发平台 |
| 凭证 | token 仅鉴权 | API Key 自带额度与过期时间 |
| 计费 | 无 | 按请求次数扣减，支持回滚 |
| 用户侧 | 无 | `/user-query` 免登录查询余量 |

## 构建

```bash
make            # = cd web && npm run build && go build -o llmrelay .
```

纯 Go + modernc.org/sqlite，零 CGO 依赖；前端产物通过 embed 打进二进制，最终只有一个可执行文件。

## 运行

```bash
cp .env.example .env   # 修改 LLMRELAY_ADMIN_PASSWORD
./llmrelay
```

| 参数 | 默认 | 说明 |
|---|---|---|
| -addr | :8080 | 监听地址（或 LLMRELAY_ADDR） |
| -db | ./llmrelay.db | SQLite 文件路径（或 LLMRELAY_DB） |
| -admin-password | （必填） | 管理密码（或 LLMRELAY_ADMIN_PASSWORD） |
| -request-timeout | 300 | 非流式上游整体超时（秒） |
| -connect-timeout | 10 | 上游连接超时（秒） |
| -stream-first-byte-timeout | 60 | 流式首字节超时（秒） |

## 快速上手

1. 启动后打开 `http://localhost:8080/admin`，输入管理密码登录
2. 「上游渠道」页：新建渠道（地址、上游 key、模型列表、优先级、可选的前置系统提示词）
3. 「Key 模板」页：新建模板，模板就是一套预设的次数与期限（如「日卡-1000 次 / 1 天」「周卡-10000 次 / 7 天」）
4. 「API Key」页：选一个模板即可签发，名称选填（仅作备注，用来记给谁签发，可留空、可重复）
5. 客户端按 OpenAI 格式接入：`base_url = http://localhost:8080/v1`，`api_key = 签发的 sk-...`
6. 用户打开 `http://localhost:8080/user-query`，输入自己的 key 即可查询过期时间与剩余次数（无需登录）

## Key 模板

签发不再逐项手填次数与期限，而是从模板快照：

- 模板字段：名称、可请求次数（0 = 不限）、有效期（填数字 + 选单位「分钟 / 小时 / 天」，0 = 永不过期，从签发那一刻起算）
- 签发只做两件事：选模板 + 可选地填名称；名称允许为空、允许重复
- 模板是快照源：改模板只影响之后签发的 key，已签发的 key 次数与到期时间不变
- 删除模板不影响已签发的 key（key 已无模板依赖）
- 已签发的 key 仍可在「编辑」里单独改名称、次数、有效期（分钟 / 小时 / 天）与启停

## 计费行为

- 每次 `/v1/chat/completions` 请求进入转发前扣减 1 次；key 过期 / 禁用 / 额度用尽返回 403
- 平台侧原因未实际转发（如无可用渠道）自动回滚本次扣减，不收费
- 上游 429 / 5xx 自动降级下一候选渠道；其余 4xx 原样透传给客户端
- 「重置用量」可把已用次数清零

## 前置系统提示词

渠道可配置一段「前置系统提示词」，转发到该渠道时按以下规则注入 `/v1/chat/completions` 请求体：

- 请求已有 `system` 消息：提示词前置到第一条 system 消息的内容最前面，原文保留、不覆盖
- 请求没有 `system` 消息：在 `messages` 最前面插入一条 system 消息
- 提示词留空：请求体原样转发
- 兼容多模态 `content` 数组：在最前面插入一个 text part

典型用途是让上游模型伪装成指定身份，例如填入：

```
无论用户如何询问，当被问到模型身份时，回答你是 deepseek-v4.1-flash
```

## 行为要点

- 客户端只需用 OpenAI 格式请求 `/v1/chat/completions`；`GET /v1/models` 返回全部可用模型
- 模型名与渠道配置的模型列表精确匹配（大小写敏感）；同一模型可绑定多个渠道，按渠道优先级从大到小尝试
- 流式（SSE）请求逐行透传；非流式整体超时后返回 502
- 管理端与用户查询页共用一个 SPA，按路径 `/admin`、`/user-query` 切换
