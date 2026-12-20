# Platform Integration

## 设计原则

Go 客户端使用账号凭据直接访问对应平台。常规同步读取交易、余额和账单，租赁写入由单独的托管策略授权。交易记录按外部 ID 去重。

## Common Interface

[PlatformFactory](../pkg/platform/factory/factory.go) 创建交易客户端和行情数据源。交易平台实现 [Client](../pkg/platform/client.go) 接口，提供 `Verify`、`GetBuyHistory`、`GetSellHistory`、`GetBalance` 和 `GetBillHistory`。各平台支持的数据范围见下表。CSQAQ 通过 `PriceProvider` 提供行情。

## BUFF (buff.163.com)

### 认证

Cookie-based 认证。用户提供 `session` cookie，客户端自动管理 `csrf_token`（从 API 响应的 Set-Cookie 中提取，用于写操作的 `X-CSRFToken` header）。

### 已实现端点

- **凭证验证**：GET 用户信息接口，返回 `code: "OK"` 表示有效
- **余额**：GET 资产摘要接口，`balance` → available_balance，`frozen_balance` → purchase_balance
- **买入历史**：分页 GET，参数 `game=csgo`，按 `state=SUCCESS` 筛选，`income` 字段为元需 ×100 转分。响应含 `goods_infos` 用于解析物品名称
- **卖出历史**：分页 GET `/api/market/sell_order/history`，参数 `appid=730&mode=1`，不需 CSRF。响应结构与买入历史类似，含 `goods_infos`
- **在售物品**：GET 当前挂售列表（含售价、上架时间）

### 反爬措施

- 分页请求间隔 ≥ 2 秒
- 出现验证码时暂停同步并通知用户
- BUFF 同步只读取平台数据

## 悠悠有品 YouPin (api.youpin898.com)

### 认证

Token-based（JWT Bearer）。用户在悠悠有品 App 中抓包获取 `Authorization: Bearer {token}`。客户端模拟 Android App 请求头（okhttp User-Agent、app-version、devicetoken 等）。

### 已实现端点

- **凭证验证**：POST 用户信息接口，存在 `Data` 或 `code == 0` 表示有效
- **买入历史**：分页 POST，`orderStatus=340`（已完成），`paymentAmount` 单位为分
- **卖出历史**：分页 POST，结构与买入相同
- **余额和账单**：`GetBalance` 查询账户余额，`GetBillHistory` 拉取资金流水。租赁收益以同步到本地的账单为准。
- **持仓收益**：仅悠悠账号在同步时读取 `POST /api/youpin/commodity-agg/inventory/trend/data`，使用 `queryType=1`、每页 50 条，从第 1 页读取到 `lastPageFlag=1`。按 `templateUniqueKey` 识别合并明细。购入价、市场价、涨跌和涨跌幅分别来自 `assetBuyPrice`、`marketPrice`、`profitAndLossPrice`、`profitAndLossRange`。空值保留为未知。账号汇总直接使用首页的总额和收益率，独立于持仓列表的 CSQAQ 行情设置。分页或保存失败时保留上次结果并返回同步警告。
- **租赁接口**：悠悠有品通过 `LeaseReader` 读取库存、订单、转租资格、普通/0CD/临期 0CD 挂单和行情，通过 `LeaseWriter` 提交普通上架、挂单调价及订单开启转租，通过可选 `LeaseUrger` 提交转租催发货。勾选 0CD 时上架与调价同步携带动态定价配置并回查；租售同挂调价仍受限。转租调价在未勾选 0CD 时可能关闭挂单的 0CD 配置，详见[平台实测记录](youpin-lease-gray-runbook.md)。

## C5 (openapi.c5game.com)

### 认证

API Key 认证。用户在 C5Game 网站 `https://www.c5game.com/user/user/open-api` 获取 AppKey，作为 HTTP header `app-key` 传递。最简洁的认证方式——无 Cookie、无 CSRF、无加密。

[C5 客户端](../pkg/platform/c5/client.go) 通过 HTTPS 获取余额、买入订单及详情、卖出订单。

## IGXE / ECOsteam (openapi.ecosteam.cn)

### 认证

RSA-SHA256 签名认证。用户提供 PartnerId 和 RSA 私钥（PEM 格式）。每个请求在 JSON body 中附带 `PartnerId`、`Timestamp`（unix 秒）、`Sign`（对所有参数按键名排序后拼接 `key=value&...`、SHA256 哈希、RSA PKCS1v15 签名、Base64 编码）。

[ECO 客户端](../pkg/platform/eco/client.go) 分别查询买入和卖出订单，通过 `GetFundFlow` 获取资金流水。[IGXE 客户端](../pkg/platform/igxe/client.go) 支持查询余额和卖出订单。

## 客户端能力

| 平台 | 买入历史 | 卖出历史 | 余额 | 账单 | 租赁托管 |
| --- | --- | --- | --- | --- | --- |
| BUFF | 支持 | 支持 | 支持 | — | — |
| 悠悠有品 | 支持 | 支持 | 支持 | 支持 | 支持 |
| C5 | 支持 | 支持 | 支持 | — | — |
| ECO | 支持 | 支持 | 支持 | 支持 | — |
| IGXE | — | 支持 | 支持 | — | — |

## 同步策略

### 增量同步流程

1. 加载账户信息（platform、credential、last_sync_at）
2. 通过工厂创建对应平台客户端
3. 验证凭证有效性，失败则标记账户为 expired
4. 并发拉取：buy history、sell history、balance（使用 WaitGroup）
5. 买入写入 trade_records（external_id 去重）+ 创建 inventory
6. 卖出写入 trade_records（external_id 去重）
7. 调用 PnL ProcessPending 做增量 FIFO 匹配和盈亏计算
8. 更新账户余额和 last_sync_at

### 频率限制

| 操作 | 最小间隔 | 说明 |
|------|---------|------|
| BUFF 分页请求 | 2 s | 反爬要求 |
| YouPin 分页请求 | 1 s | App 模拟 |
| 全量同步 | 30 min | 避免频繁请求 |
| 手动同步 | 10 min | 用户主动触发 |

## 错误场景处理

| 场景 | BUFF 检测 | YouPin 检测 | 处理 |
|------|----------|------------|------|
| 凭证过期 | `code != "OK"` 或重定向登录 | JWT 过期（code 84101） | 标记 status='expired'，提示用户 |
| 平台不可用 | 5xx / timeout | 同 | 返回 error，不标记账户 |
| 风控/验证码 | 响应体异常或空 data | 同 | 暂停同步，提示用户手动解除 |
| 频率限制 | 空 items 或异常 | 同 | 等待后重试 |
| 格式变化 | JSON 解析失败 | 同 | 记录原始响应，告警 |
