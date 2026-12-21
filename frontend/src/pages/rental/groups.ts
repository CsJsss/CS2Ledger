import type { leaseauto } from '../../lib/wails';

export type LeaseGroupKey =
  | 'todo'
  | 'delivery'
  | 'normal'
  | 'sublet'
  | 'expiring'
  | 'review'
  | 'delisted';

export const GROUP_LABELS: Record<LeaseGroupKey, string> = {
  todo: '我的待办',
  delivery: '待老租客发货',
  normal: '普通出租',
  sublet: '可直接转租',
  expiring: '临期 0CD 调价',
  review: '待核对',
  delisted: '暂停上架',
};

export function isExcluded(entry: leaseauto.PlanEntry) {
  return entry.Reason === '已排除';
}

/**
 * 互斥分组：todo > delivery > delisted > review > sublet > expiring > normal。
 * - review: manual_review、暂停或冲突待核对
 * - sublet: zero_cd 挂单，或 Eligible 的可开启订单（含未授权）
 * - expiring: 临期 0CD 挂单（来自即将到期的 0CD 列表）
 * - normal: 空闲资产或普通挂单
 * 订单临期仅用于后台复查资格；无资格或非临期的订单无发货提示时不展示（仅作为调度目标）。
 */
export function groupEntries(
  entries: leaseauto.PlanEntry[],
  { showOutOfScope = false, hideExcluded = true } = {},
): Record<LeaseGroupKey, leaseauto.PlanEntry[]> {
  const groups: Record<LeaseGroupKey, leaseauto.PlanEntry[]> = {
    todo: [],
    delivery: [],
    normal: [],
    sublet: [],
    expiring: [],
    review: [],
    delisted: [],
  };
  for (const e of entries) {
    if (e.Kind === 'todo') {
      groups.todo.push(e);
      continue;
    }
    if (hideExcluded && isExcluded(e)) continue;
    if (!showOutOfScope && e.OutOfScope) continue;
    if (e.Kind === 'order' && e.DeliveryState === 'sublet_pending') {
      groups.delivery.push(e);
    } else if (e.Kind === 'asset' && e.PausedReason === '挂单消失，暂停重新上架') {
      groups.delisted.push(e);
    } else if (e.DeliveryState === 'check' || e.Action === 'manual_review' || e.PausedReason) {
      groups.review.push(e);
    } else if (e.Kind === 'listing' && e.Expiring) {
      groups.expiring.push(e);
    } else if (e.Kind === 'listing' && e.Channel === 'zero_cd') {
      groups.sublet.push(e);
    } else if (e.Kind === 'order' && e.Eligible) {
      groups.sublet.push(e);
    } else if (e.Kind === 'asset' || (e.Kind === 'listing' && e.Channel === 'lease')) {
      groups.normal.push(e);
    }
    // 其余非临期、无资格订单仅保留为调度目标
  }
  return groups;
}

export const ACTION_STATUS_LABELS: Record<string, string> = {
  preview: '预计划',
  simulated: '模拟通过',
  simulation_blocked: '模拟未通过',
  pending: '待执行',
  sending: '已提交',
  accepted: '已受理',
  confirmed: '已确认',
  rejected: '已拒绝',
  unknown: '结果未知',
  expired: '已废弃',
};

export function actionStatusLabel(status: string): string {
  return ACTION_STATUS_LABELS[status] ?? status;
}

export const ACTION_LABELS: Record<string, string> = {
  reprice: '调价',
  enable_sublet: '开启转租',
  list_asset: '上架出租',
  urge_delivery: '催发货',
  manual_review: '人工复核',
  none: '无操作',
};

export function actionLabel(action: string): string {
  return ACTION_LABELS[action] ?? action;
}

export const OPERATION_LABELS: Record<string, string> = {
  simulation_round: '模拟检查',
  reprice: '调价',
  enable_sublet: '开启转租',
  list_asset: '上架出租',
  urge_delivery: '催发货',
};

export function operationLabel(op: string): string {
  return OPERATION_LABELS[op] ?? op;
}

export function actionItemLabel(name: string): string {
  return name || '—';
}
