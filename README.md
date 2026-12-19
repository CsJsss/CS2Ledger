# CS2 Ledger

跨平台 CS2 饰品资产管理与盈亏追踪桌面应用 —— 帮助多平台、多账号的 CS2 饰品持有者回答：**我到底赚了多少钱。**

账本保存在本地 SQLite。应用直接连接你配置的平台，获取行情、同步交易和账单，并按你的授权执行租赁操作。

> **Alpha 阶段提醒：** 本项目目前仍处于 Alpha 开发阶段，功能可能随时变动。
>
> **安全警告：** 请务必保管好自己的 Token / Cookie / API Key 等平台凭据，**切勿上传至任何第三方平台或交付给他人**。任何因凭据泄露或自行上传数据导致的账号风险与财产损失，本项目概不负责。

## 支持的平台

| 平台 | 标识 | 凭据类型 | 说明 |
|------|------|----------|------|
| BUFF | `buff` | Cookie | 网页版登录后的 Cookie |
| 悠悠有品 | `youpin` | Token | 网页版登录后的 Authorization Bearer Token |
| C5 | `c5` | API Key | 商户后台 Open API 的 app-key |
| ECO | `eco` | Partner ID + RSA私钥 |  |
| CSQAQ | `csqaq` | API Token | 行情数据源，用于获取市场价（[csqaq.com](https://www.csqaq.com)） |

## 各平台凭据获取方法

### BUFF — 网页 Cookie

1. 打开浏览器并登录 [buff.163.com](https://buff.163.com)
2. 按 `F12` 打开开发者工具，切换到 **Network（网络）** 标签
3. 刷新页面，点击任意发往 `buff.163.com` 的请求
4. 在 **Request Headers** 中找到 `Cookie` 字段，复制完整的 Cookie 字符串

> **注意：** Cookie 会过期。如果数据同步失败，大概率是 Cookie 失效，重新获取即可。

### 悠悠有品 — 网页 Token

1. 打开浏览器并登录 [youpin898.com](https://www.youpin898.com)
2. 按 `F12` 打开开发者工具，切换到 **Network（网络）** 标签
3. 刷新页面，点击任意发往 `api.youpin898.com` 的请求
4. 在 **Request Headers** 中找到 `Authorization` 字段，复制 `Bearer` 后面的 Token 字符串

### C5 — Open API Key

1. 登录 [C5 开放平台](https://www.c5game.com/open)
2. 进入 **申请开通 → 前往API管理** [页面](https://www.c5game.com/user/user/open-api)
3. 复制 **app-key**（即 API Key）

### ECO — Partner ID + RSA 私钥

ECO 使用开放平台 API，凭据格式为 `PartnerId:私钥PEM`。

1. 手机登录 ECO, 在**我的 -> 开放平台**中, 申请入驻
2. 生成RSA公钥私钥: 请妥善保管RSA私钥
   ```bash
    openssl genrsa -out private_key.pem 2048
    openssl rsa -in private_key.pem -pubout -out public_key.pem
    ```
3. 在ECO 开放平台设置中, 开启签名验证, 并上传RSA公钥
4. 找到 **Partner ID** 和 **RSA 私钥**（通常为 PEM 格式），添加到ECO账号

> 私钥中的换行可以用 `\n` 表示，直接写在一行或多行粘贴均可。

### CSQAQ — API Token

1. 前往 [csqaq.com](https://www.csqaq.com) 注册账号
2. 在个人中心获取 API Token
3. 在 CS2Ledger 中添加 csqaq 账户，输入 Token 即可

## 功能概览

- **账户管理：** 连接多平台、多账号，统一管理，支持按账户开启自动同步
- **库存管理：** 库存快照、对比、详情查看、导出（按物品名称 + 磨损程度分组，点击物品名称上的 CSQAQ 图标可在浏览器中快速跳转查看饰品详情）
- **交易记录：** 买入/卖出历史自动拉取，成本基准追踪
- **行情接入：** 接入 [CSQAQ](https://www.csqaq.com) 行情，BUFF/悠悠有品/Steam 售价与成交量
- **盈亏计算：** 已实现盈亏、浮动盈亏（持仓成本 vs 市场价）、综合 P&L
- **仪表盘：** 钱包余额、已实现盈亏、持仓市值、未实现盈亏
- **资金流水：** 按账号、时间和账单类型查看余额变动
- **排行榜：** 刷新行情、筛选跨平台价差、收藏饰品和查看价格历史
- **租赁：** 查看出租收益、出租趋势与在租饰品分析，配置悠悠有品的普通出租、0CD 转租及临期 0CD 挂单调价

更多详情见 [ROADMAP.md](ROADMAP.md)。

## 悠悠有品租赁

在「租赁」页右上角选择一个悠悠有品账号，打开「策略配置」。勾选「启用租赁策略」，选择运行模式，然后核对授权、范围、排除项、日租底价和每轮上限。

| 模式 | 运行方式 | 平台操作 |
| --- | --- | --- |
| 只读预览 | 点击「立即预览」查看库存、挂单、订单和建议价 | 只读 |
| 模拟运行 | 保存后立即模拟，随后按周期复查，也可手动触发 | 只读，结果记入操作历史 |
| 真实自动托管 | 确认并保存后按周期执行，也可点击「立即执行托管」 | 向悠悠提交已授权操作 |

真实托管至少要授权一项租赁自动操作（普通上架、普通调价、转租挂单调价或开启 0CD 转租）。自动上架还须选择赔付方式。切换至真实托管时，每轮上限默认填入 50 件，保存前可调整。退出应用会停止调度，已生效的挂单仍留在平台。重新启动时，已启用的账号会按当前模式运行一轮。

**0CD 开关。** 勾选「开启 0CD 转租」后，符合策略范围的普通上架与挂单调价会同时提交 0CD 配置并回查开关：新上架默认动态定价系数 95；已有挂单调价沿用预检返回的动态定价配置（`pricingType=0`）与当前系数（例如 90）；`pricingType=1`（自定义短长租价）视为用户固定价格，不自动调价，首次发现后暂停该挂单的自动托管（改为动态定价后可在界面手动恢复）；账号下符合资格且未排除的租出订单仍可单独开启 0CD 转租。未勾选时转租调价可能关闭挂单的 0CD 配置，需在悠悠核对。即将到期的 0CD 挂单沿用与普通上架、转租相同的定价与调价规则（该列表失败不会阻塞其他挂单操作，但会阻止新上架并避免误判挂单消失）。当前不支持租售同挂调价。

**自动催发货。** 托管模式下，转租待老租客发货的订单会自动催发货（「托管预览」显示为计划动作，「模拟」只做条件复查）。策略配置中的「催发货间隔」默认 60 分钟，必须大于平台 30 分钟冷却，距上次自动或手动催发货超过该间隔才会再次发送；仍可手动点击「催发货」。

**定价与范围。** 模板规则可填写数字模板 ID 或名称通配（如 `M4A1消音版 | 渐变之色*`）；免费租模板强制贴地策略并封顶 ¥0.71，范围上限优先于账号比例底价。策略配置的物品选择器会显示磨损外观与磨损值。「临期 0CD 调价」分组只展示即将到期的 0CD 列表接口返回的挂单，未获资格的临期订单仅在后台复查开启资格。

「托管预览」按账号保留本次打开应用后最近一次手动运行的快照。切换页面不会重新执行，保存策略或暂停、恢复单件会清空该账号的快照。定时执行结果请看「操作历史」，以「已确认」判断写入是否生效。

「收益分析」可单独选择账号或汇总全部账号。净租金按已同步账单中的租金、续租和带符号的服务费相加，押金和建议价不计入收益。「出租分析」按所选账号展示已租出趋势和当前在租饰品分析，两个区域均可折叠：已租出趋势按小时保留最近一次完整订单快照，记录已租出订单的日租金、参考价值与日租售比（千分比，保留 3 位小数）曲线，图表支持拖动滑块或滚轮缩放查看历史采样；汇总优先使用订单列表响应的 `statisticsDataDesc`（与悠悠 App 口径一致），缺失时回退逐单汇总。在租饰品分析按当前出租订单快照展示类型与单件排行、订单状态、0CD 开启状态、日租金、参考价值、日租售比和估算年化收益率（待发货/转交中订单不计入），该口径不是历史已实现收益；单件排行可合并同名饰品（展示件数、总租金、平均日租金和平均参考价值），结果按账号缓存在本地，默认每 24 小时自动刷新，可在「出租分析」中修改刷新间隔（小时），也可手动立即刷新。可按用户输入的租赁服务费（默认 10%）与转租率（默认 80%）估算年化收益率。详见[租赁设计](design/youpin-lease-automation.md)。

## 自动同步

在「账户管理」中可为单个交易账户开启「自动同步」；「设置」中的「自动同步间隔」统一控制所有已开启账户的同步周期，范围为 1–1440 分钟，默认 30 分钟（也可通过 `config.yaml` 的 `auto_sync_interval_min` 配置）。应用运行期间按间隔依次同步已启用且状态正常的账户，完成后自动刷新页面数据；CSQAQ 账户不参与自动同步，应用退出后停止。

## Examples

见 [examples/examples.md](examples/examples.md)。

## 技术栈

- **桌面壳：** Wails v2 (Go + React/TypeScript)
- **前端：** React 19 + TypeScript + Vite + MUI v5 + TanStack Query + Zustand
- **后端：** Go + GORM + SQLite (WAL) + Uber Fx
- **平台对接：** 模拟 HTTP 请求，无官方 API（C5/IGXE/ECO 除外）

## 快速开始

### 前置条件

- Go 1.25+
- Node.js 22+
- Wails CLI（可选，`make install-wails` 自动安装）

### 开发

悠悠有品 Go SDK 由 Git 子模块 `third_party/cs2-uuyp-sdk` 提供，上游仓库见 [CsJsss/cs2-uuyp-sdk](https://github.com/CsJsss/cs2-uuyp-sdk)。首次克隆可用 `git clone --recurse-submodules`。已有工作区运行 `git submodule update --init`，或使用下面的 `make setup`。切换 SDK 提交后，如本地已有 vendor 目录，运行 `go mod vendor` 刷新依赖。

```bash
make setup        # 安装依赖 + git hooks
make dev          # 启动 Wails 开发服务器（热重载）
```

### 构建

```bash
make build        # 生产构建 → build/bin/
make build-dev    # 调试构建
```

### 测试 & 检查

```bash
make test         # 运行所有测试
make lint         # golangci-lint 检查
make fmt          # 格式化代码
make vet          # go vet 检查
```

## 项目结构

```
cs2-ledger/
├── main.go              # Wails 入口
├── app.go               # Wails Bind 方法（前端调用的 Go 函数）
├── cmd/platform-cli/    # 命令行工具（平台调试验证）
├── pkg/
│   ├── model/           # 数据模型
│   ├── orm/             # 数据访问层 (GORM)
│   ├── platform/        # 外部平台客户端 (BUFF/悠悠/C5/IGXE/ECO/csqaq)
│   ├── service/         # 业务逻辑层
│   └── utils/           # 基础设施 (数据库、日志)
├── frontend/            # React 前端
├── migrations/          # 数据库迁移
└── design/              # 架构设计文档
```

## 贡献指南

### 开发流程

1. Fork 本仓库
2. 创建功能分支：`git checkout -b feat/your-feature`
3. 运行 `make setup` 安装开发依赖
4. 开发并确保 `make lint test` 通过
5. 提交代码并创建 PR

### 代码规范

- Go 代码遵循标准 Go 风格，使用 `gofmt` 格式化
- TypeScript/React 代码使用 Vite 默认配置
- 提交信息使用 [Conventional Commits](https://www.conventionalcommits.org/) 格式：
  - `feat:` 新功能
  - `fix:` 修复
  - `refactor:` 重构
  - `chore:` 杂项

### 添加新平台

如需对接新的交易平台，实现 `platform.Client` 接口即可：

参考 `pkg/platform/buff/` 或 `pkg/platform/c5/` 的实现，并在 `pkg/platform/factory/` 中注册新平台。

### 数据库迁移

```bash
make db-new NAME=add_xxx_table   # 创建新迁移文件
```

应用启动时按文件名顺序执行 `migrations/` 中编号大于当前版本的 SQL。详见[迁移策略](design/database-schema.md#迁移策略)。

## 参考

- [cs2-uuyp-sdk](https://github.com/CsJsss/cs2-uuyp-sdk) — 悠悠有品 Go SDK
- [CSQAQ](https://csqaq.com/) — 行情数据
