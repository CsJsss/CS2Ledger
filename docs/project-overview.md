# CS2 Ledger

跨平台 CS2 饰品资产管理与盈亏追踪桌面应用。

## 产品定位

个人本地交易终端 —— 帮助多平台、多账号的 CS2 饰品持有者回答一个问题：**我到底赚了多少钱。**

不替代 csqaq/steamdt（行情看板），不做中心化服务。

## 技术栈

- **桌面壳:** Wails (Go + React/TypeScript)
- **前端:** React 19 + TypeScript + Vite + MUI v5
- **后端:** Go (HTTP 客户端、SQLite、数据同步)
- **数据库:** SQLite (WAL 模式)，数据完全本地
- **前端状态:** TanStack Query + Zustand

## 架构原则

- 账本使用本地 SQLite，平台操作由 Go 客户端直接发起
- 用户提供平台 Cookie/Token，Go 后端以用户身份请求外部平台
- Wails Bind 通信 —— Go 暴露函数，前端直接调用，无需 REST 层
- 各平台的接口与认证方式见[平台接入文档](../design/platform-integration.md)

## Feature Phases

### Phase 1 · 资产管理与盈亏
- Module A: 账户与平台连接（BUFF/悠悠/C5/IGXE）
- Module B: 库存管理（快照、对比、详情、导出）
- Module C: 交易记录 & 成本基准（自动拉取 + 手动录入 + 批次追踪）
- Module D: 盈亏计算（已实现盈亏、浮动盈亏、租金收入、综合 P&L）
- Module E: 仪表盘（净值、分布图、排行榜、趋势图）
- Module F: 数据管理（备份/恢复）

### Phase 2 · 行情排行、租赁分析与自动化

- `analytics` 提供套利排行和价格历史，`leaseauto` 负责租赁策略、调度与操作回查。
- 悠悠租赁支持预览、模拟和真实托管。授权范围、0CD 限制和后续计划见 [ROADMAP.md](../ROADMAP.md) 与[租赁设计](../design/youpin-lease-automation.md)。

### Phase 3（规划中）: 策略引擎 + 风控
