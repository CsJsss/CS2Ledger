# 悠悠有品租赁联调与实测记录

截至 2026-12-19，桌面端真实托管已支持普通上架、普通与转租挂单调价、订单开启转租，以及临期 0CD 挂单调价、上架/调价提交 0CD 配置和转租催发货（真实账号验证进度见下文）。见[授权与定价规则](youpin-lease-automation.md)。下文只记录已做过的单件验证，不能据此推断所有账号的赔付资格或平台定价规则。

## 能力与实测结果

| 操作 | 2026-12-16 至 17 日的实测 | 当前处理 |
| --- | --- | --- |
| 普通挂单调价 | 短租 424 → 423 分，长租 399 分、押金 500000 分、最长 30 天和赔付代码 7 保持不变。另一次通过托管执行器调价，短租 423 → 381 分、长租 399 → 360 分，回查已确认 | 调价前复核条款，租售同挂及普通渠道预检发现 0CD 开关非零时拒绝 |
| 普通库存上架 | 首次因行情变化在发送前停止。重新规划后上架，短租 328 分、长租 300 分、押金 419440 分、最长 30 天，按资产回查成功 | 普通上架需明确赔付方式。V3 样本的代码 7 表示押金赔付，不能据此推断会员等级或其他账号资格 |
| 订单开启 0CD | `order/sublet/open` 受理后，租出订单的 `enabledSubletStatus` 由 0 变为 1，订单从可开启列表消失 | 按订单开关回查。发送 `pricingMinPercent=95`，实际定价由平台决定 |
| 上架时开启 0CD | 2026-12-17 旧假设字段上架成功但回查 `zeroCDRentSwitch=0` | 2026-12-19 起按 SDK 嵌套 `ZeroCDConfig` 提交并回查开关；新上架默认系数 95，真实账号待验证 |
| 转租挂单调价 | 两件样本的短租分别从 39 降至 38 分、71 降至 70 分。租金生效，但挂单 0CD 配置关闭 | 勾选「开启 0CD 转租」时调价沿用预检系数（如 90）重新提交配置并回查；未勾选时需在悠悠核对 |

## 0CD 回查要点

- 订单用租出列表的 `enabledSubletStatus` 判断。可开启候选列表的同名字段可能与订单状态不同。
- 挂单用调价初始化接口 `change/price/v3/init/info` 的 `zeroCDRentConfigMap[商品ID].zeroCDRentSwitch` 核对。商品仍在 `zeroCDLease` 列表、`openSublet=1` 或订单已开启，均不能证明挂单配置仍开启。
- `zeroCDRentConfigMap` 的 `pricingType` 可能为 0（市场动态定价，配 `marketDynamicPricingMinCoefficient`）或 1（自定义短长租价，配 `shortRentPrice`/`longRentPrice`）。桌面端只自动调价动态定价（0）；`pricingType=1` 视为用户固定价格，预检后直接跳过并暂停该挂单托管，不发送调价请求。
- 2026-12-17 实测 `PriceChangeWithLeaseV2` 即使回传 `ZeroCDRentSwitch`、`PricingType` 和报价等旧字段，开关仍从 1 变为 0。2026-12-19 起改用 SDK 契约中的 `SupportZeroCD` + 嵌套 `ZeroCDConfig`，需在真实账号重新验证。调价成功后订单可能仍显示已开启且无可开启候选。不要据此重复提交订单开启请求。
- 调价预检的 `sellingProductPropMap` 可缺少租金、押金、租期，核对时同时查看完整挂单与 `normalLeaseCompensationMap`。普通挂单缺失 0CD 配置行时仍可能调价，需留意响应变化。

## 单件普通调价验证

`platform-cli lease gray-reprice` 默认只读，仅接受日租变化 1 分。桌面调度器独立运行，验证前应暂停同一资产的其他写入来源。

### 前置检查

1. 选择自己的普通出租挂单，排除租售同挂、已租出、待发货和 0CD 挂单。记录商品 ID、资产 ID、短租价、长租价、押金、租期及赔付方式。
2. 在项目根目录执行 `go build -o build/bin/platform-cli.exe ./cmd/platform-cli`，在当前 PowerShell 会话中用 `$env:YOUPIN_TOKEN` 提供凭据。

### 只读预检

以商品 `123456` 当前日租 `4.24` 元、目标 `4.23` 元为例，金额参数单位为**分**。

```powershell
build/bin/platform-cli.exe lease snapshot youpin --inspect listing:123456
build/bin/platform-cli.exe lease pricetest youpin 123456
build/bin/platform-cli.exe lease gray-reprice youpin 123456 --expected-current-fen 424 --new-short-fen 423
```

在悠悠 App 逐项核对预检输出。挂单列表不完整、条款缺失或与预期不符时，停止验证。

### 单次真实提交

确认只读输出后，执行一次：

```powershell
build/bin/platform-cli.exe lease gray-reprice youpin 123456 --expected-current-fen 424 --new-short-fen 423 --execute --confirm 123456
```

工具重新核对挂单和条款，提交一次调价请求。平台受理后，按商品 ID 最多回查三次。请在悠悠 App 确认短租价已更新，长租价、押金、租期、赔付和出售状态保持不变。结果不明时先核对挂单，避免重复提交。

## 后续验证

1. 核实不同会员等级在新上架时可用的赔付方案、代码和押金要求。
2. 对照悠悠客户端验证上架时开启 0CD、调价保留配置、配置恢复和平台最低定价比例的实际含义。分别回查订单与挂单。SDK 契约已包含嵌套 `ZeroCDConfig`（`PricingType=0`、`MinCoefficient` 字符串），桌面端现已在勾选「开启 0CD 转租」时为上架和调价提交该配置并回查 `zeroCDRentSwitch`；该链路尚未在真实账号验证。
3. 用真账号抓包确认 `lease/out/list` 在订单进入归还中/转交中后是否仍返回该订单；已按抓包接入 `orderSubStatus=1065` 识别与 `order/lease/button/check?type=3` → `order/lease/urge/return` 链路，还需验证按钮业务码与频率限制。
4. 租售同挂需要验证调价前后售价、出售开关及租赁条款均保持一致。
5. 桌面端按账号检查手动与周期执行、暂停恢复和重启后未决动作回查。Debug 日志包含快照统计、计划条目和执行结果，对外分享前移除账号及资产、订单、商品标识。
