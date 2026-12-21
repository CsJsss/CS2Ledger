# Database Schema

## 概述

使用 SQLite，默认连接 `file:data.db`，路径由本地数据库配置决定。账本、行情和租赁托管分别存表，共用 `schema_version`。WAL 模式下备份运行中的库应使用 SQLite 备份接口，单独复制主文件可能遗漏已提交的数据。

## 表设计

### `accounts` — 平台账户

存储用户添加的每个平台账户。关键字段：

- **name**（唯一）：账户别名
- **platform**：平台标识（buff / youpin / c5 / igxe）
- **cookie**：平台凭证，账号模型通过 `json:"-"` 将其排除在前端返回值之外。
- **available_balance / purchase_balance**：平台余额，以分为单位
- **status**：账户状态（active / expired / error），同步失败时标记为 expired
- **last_sync_at**：最后同步时间（unix 毫秒），作为增量拉取的 since 参数
- **auto_sync**：是否参与后台自动同步（由 `migrations/007_account_auto_sync.sql` 添加；CSQAQ 与失效账户除外），全局同步间隔由 `config.yaml` 的 `auto_sync_interval_min` 控制（1–1440 分钟，默认 30）

name 上有唯一索引。

### `trade_records` — 交易记录

所有买卖记录的完整账本，是 P&L 计算的核心数据源。关键字段：

- **account_id**：所属账户
- **asset_id**：平台资产 ID（饰品唯一标识）
- **item_name**：物品名称
- **trade_type**：buy 或 sell
- **unit_price / total_price / fee**：单价、总价、手续费，均以分为单位
- **trade_at**：交易时间（unix 毫秒）
- **source**：数据来源（platform 自动拉取 / manual 手动录入）
- **external_id**：平台交易 ID，用于去重（`(account_id, external_id)` 部分唯一索引）
- **matched_buy_trade_id**：自引用外键，卖出记录指向其 FIFO 匹配的买入记录。NULL 表示尚未匹配

辅助索引：account+时间（列表查询）、asset_id（FIFO 匹配）、account+type（买入/卖出筛选）、matched_buy_trade_id（已匹配查询）。

### `inventory_profits` 与 `inventory_profit_snapshots` — 平台持仓收益

迁移 `012_inventory_profits.sql` 新增两张表。每次完整同步后，在一个事务内按账号替换明细并写入当天的账号汇总。明细主键为账号和平台合并键，快照主键为账号和本地日期。同日重复同步覆盖当天快照。金额以分存储，涨跌幅以基点存储（100 基点为 1%），缺失值为 NULL。同步时间 `synced_at` 为 Unix 毫秒。无同步的日期不补值。

### `inventory` — 当前库存

追踪用户当前持有的物品。每个物品由 `(account_id, asset_id)` 唯一标识。关键字段：

- **exterior / paint_seed**：饰品磨损和图案信息
- **buy_trade_id**：关联到买入交易记录
- **status**：物品状态枚举
  - `in_inventory`：仓库中
  - `listed`：已在平台挂售（含 listed_price 和 listed_at）
- **listed_price / listed_at**：挂售价格和时间

库存生命周期：

```
买入 → INSERT (status='in_inventory')
   ├── 上架 → UPDATE status='listed', listed_price, listed_at
   ├── 卖出 → DELETE（同时 trade_records 新增 sell → 触发 P&L 计算）
   └── 下架 → UPDATE status='in_inventory'
```

### `rental_records` — 出租记录

记录物品的出租历史。实时租赁状态由 `lease_targets` 跟踪，收益分析使用 `bill_records`。

- **asset_id / item_name**：关联的物品
- **income**：租金收入（分）
- **duration_days**：出租天数
- **start_at / end_at**：起止时间（unix 毫秒）
- **external_id**：平台记录 ID，`(account_id, external_id)` 部分唯一索引用于去重

### `pnl_daily` — 每日盈亏汇总

按 `(account_id, date)` 唯一聚合每日盈亏数据。关键字段：

- **date**：日期字符串（YYYY-MM-DD）
- **trade_count**：当日完成的卖出笔数
- **gross_pl**：毛利（分）
- **fee**：手续费合计（分）
- **net_pl**：净利（分）

写入使用 `INSERT ... ON CONFLICT` 累加模式：同一日多次匹配时，trade_count / gross_pl / fee / net_pl 累加而非覆盖。

### 行情与账单

- `market_prices` 保存库存估值使用的市场报价。`goods_prices`、`goods_price_history` 分别保存排行当前快照和历史行情，按商品及变体区分。`user_config` 保存排行配置。
- `bill_records` 保存平台账单。租金、续租与带符号的服务费之和为净租金。`accounts.bill_last_sync_at` 标记上次同步，未同步和已同步但收入为零须分开显示。账单按账号、平台、类型、金额、订单号和时间唯一（`idx_bill_unique`，见 [013_bill_unique.sql](../migrations/013_bill_unique.sql)），增量同步重叠拉取的记录不会重复写入。

### 租赁托管

| 表 | 内容 | 唯一约束 |
| --- | --- | --- |
| `lease_policies` | 范围、版本、模式、权限、价格、押金、租期和调度 | 账号、范围类型、范围 ID |
| `lease_targets` | 资产、挂单或订单的观测状态，含自动上架标记、确认价格、暂停原因和下次检查时间 | 账号、对象类型、外部 ID |
| `lease_actions` | 每轮动作、饰品名称、资产 ID、平台回执商品 ID、原值、目标、状态和原因 | 动作 ID，全局唯一。未决动作另按账号和资源、账号和非空资产 ID 分别去重 |
| `lease_trend_points` | 每小时最近一次完整已租出快照：订单数、日租金/价值合计、匹配数与日租售比（千分比） | 账号、小时 |

两个部分唯一索引均覆盖 `pending`、`sending`、`accepted`、`unknown`。策略、目标和操作表的创建、更新、软删除时间为 `DATETIME`，调度与业务时间使用 Unix 毫秒。策略表的 `urge_interval_minutes` 与目标表的 `last_urge_at` 由 [009_lease_urge_automation.sql](../migrations/009_lease_urge_automation.sql) 添加，用于控制自动催发货间隔。[010_lease_pricing.sql](../migrations/010_lease_pricing.sql) 为策略表增加单次降价上限 `max_change_bp`（默认 1500）和单件日租售比下限 `rent_ratio_overrides`（资产 ID 到万分比的 JSON 映射）。预览快照保存在前端内存中，操作历史保存在数据库中。托管记录不参与账单收入汇总。趋势表见 [008_lease_trend.sql](../migrations/008_lease_trend.sql)。

### `schema_version` — 迁移版本

记录已应用的迁移编号和时间戳。应用启动时读取此表，按序执行未应用的 SQL 迁移文件。

## 数据关系图

```
accounts (1)
    │
    ├──< trade_records (N)       买卖记录（buy + sell）
    │       │
    │       │  sell 记录通过 matched_buy_trade_id 指向对应买入（FIFO）
    │       │
    │       └── pnl_daily (N)    每日盈亏汇总
    │
    ├──< inventory (N)           当前库存
    │       │ buy_trade_id → trade_records
    │       └── rental_records (N)  出租历史
    │
    └──< rental_records (N)      租金记录
```

## P&L 计算逻辑

### 匹配规则：FIFO by asset_id

每一笔**卖出**交易按 asset_id 匹配到最早的未匹配**买入**交易：

1. 查找该 asset_id 的所有买入记录（trade_type='buy'）
2. 筛选尚未被匹配的买入（未被任何 sell 的 matched_buy_trade_id 引用）
3. 按 trade_at 升序（FIFO）
4. 取最早的那笔买入作为成本基准
5. 更新 sell.matched_buy_trade_id = buy.id
6. 计算单笔盈亏：gross_pl = (卖价 - 买价) × 数量，net_pl = gross_pl - 买卖手续费之和
7. UPSERT pnl_daily，按 (account_id, date) 聚合累加（trade_count+1, gross_pl/fee/net_pl 累加）
8. 从 inventory 中删除该 asset_id（库存出库）

### 每日聚合

不单独存储单笔盈亏，而是按天聚合到 `pnl_daily` 表。`ProcessPending()` 遍历所有未匹配卖出 → FIFO 匹配买入 → 计算单笔 → UPSERT 到对应日期的聚合行。

### 增量更新

`SyncAccount()` 流程：拉取新交易（since last_sync_at）→ trade_records UPSERT（external_id 去重）→ 买入创建 inventory → 卖出写入 trade_records → ProcessPending() 做增量 P&L → 更新账户余额和 last_sync_at。

### 查询

- **总盈亏**：对 pnl_daily 按 account_id 聚合 SUM(trade_count / gross_pl / fee / net_pl)
- **按月分组**：对 date 字段取前 7 位（YYYY-MM）分组聚合
- **已完成交易明细**：trade_records 自连接（sell JOIN buy ON matched_buy_trade_id），计算每笔 net_pl

## 迁移策略

应用启动时读取 `MAX(schema_version.version)`，按文件名顺序执行编号更大的 SQL。每个文件与对应版本记录在同一事务中提交。`applied_at` 使用 Unix 秒。

行情排行的表和索引见 [005_goods_prices.sql](../migrations/005_goods_prices.sql)，租赁托管的表和索引见 [006_lease_auto.sql](../migrations/006_lease_auto.sql)。

## 价格精度

账单与租赁金额以整数分存储，前端转为元展示。行情表的 `REAL` 报价与托管定价字段分开处理。
