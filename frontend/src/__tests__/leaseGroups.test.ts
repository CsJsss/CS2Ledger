import { describe, expect, it } from 'vitest';
import type { leaseauto } from '../lib/wails';
import {
  actionItemLabel,
  actionStatusLabel,
  groupEntries,
  operationLabel,
} from '../pages/rental/groups';

function entry(partial: Partial<leaseauto.PlanEntry>): leaseauto.PlanEntry {
  return {
    Kind: 'listing',
    ExternalID: 'c-1',
    ItemName: 'AK-47 | Redline',
    AssetID: 'a-1',
    TemplateID: 'tpl-1',
    Expiring: false,
    ExpiresAt: 0,
    Category: 'unknown',
    PricingMode: 'median5',
    QuotedAt: 0,
    PricingReason: '',
    Channel: 'lease',
    Action: 'none',
    Reason: '',
    OutOfScope: false,
    NextCheckAt: 0,
    PausedReason: '',
    ...partial,
  } as leaseauto.PlanEntry;
}

describe('groupEntries', () => {
  it('shows pending deliveries before sublet eligibility and keeps uncertain rows in review', () => {
    const pending = entry({ Kind: 'order', Eligible: true, DeliveryState: 'pending' });
    const check = entry({ Kind: 'asset', DeliveryState: 'check' });
    const groups = groupEntries([pending, check]);
    expect(groups.delivery).toEqual([pending]);
    expect(groups.review).toEqual([check]);
    expect(groups.sublet).toEqual([]);
    expect(groups.normal).toEqual([]);
  });

  it('puts sublet pending delivery orders into the delivery group', () => {
    const pending = entry({
      Kind: 'order',
      ExternalID: 'o-sublet',
      DeliveryState: 'sublet_pending',
    });
    const groups = groupEntries([pending]);
    expect(groups.delivery).toEqual([pending]);
    expect(groups.review).toEqual([]);
  });

  it('hides only out-of-scope rows by default and restores them on demand', () => {
    const outside = entry({ Kind: 'asset', Reason: '未纳入范围', OutOfScope: true });
    const excluded = entry({ Kind: 'asset', Reason: '已排除' });
    const normal = entry({ Kind: 'asset', Action: 'list_asset' });
    const rows = [outside, excluded, normal];
    expect(groupEntries(rows).normal).toEqual([excluded, normal]);
    expect(groupEntries(rows, true).normal).toEqual(rows);
  });

  it('puts manual_review entries into review group', () => {
    const groups = groupEntries([
      entry({ Action: 'manual_review' }),
      entry({ ExternalID: 'c-2', Action: 'manual_review' }),
    ]);
    expect(groups.review).toHaveLength(2);
    expect(groups.normal).toHaveLength(0);
  });

  it('puts paused entries into review group', () => {
    const groups = groupEntries([entry({ PausedReason: 'asset_conflict' })]);
    expect(groups.review).toHaveLength(1);
  });

  it('puts zero_cd listings into sublet group', () => {
    const groups = groupEntries([entry({ Channel: 'zero_cd' })]);
    expect(groups.sublet).toHaveLength(1);
    expect(groups.normal).toHaveLength(0);
  });

  it('puts eligible orders into sublet group, including unauthorized ones', () => {
    const groups = groupEntries([
      entry({ Kind: 'order', ExternalID: 'o-1', Eligible: true, Action: 'none', Reason: '未授权' }),
    ]);
    expect(groups.sublet).toHaveLength(1);
  });

  it('hides expiring unqualified orders from the soon-due 0CD group', () => {
    const order = entry({ Kind: 'order', ExternalID: 'o-2', Eligible: false, Expiring: true });
    const groups = groupEntries([order]);
    expect(groups.expiring).toHaveLength(0);
    expect(groups.sublet).toHaveLength(0);
    expect(groups.normal).toHaveLength(0);
    expect(groups.review).toHaveLength(0);
    expect(groups.delivery).toHaveLength(0);
  });

  it('puts soon-due 0CD listings into the expiring group', () => {
    const listing = entry({ ExternalID: 'c-due', Channel: 'zero_cd', Expiring: true });
    const groups = groupEntries([listing]);
    expect(groups.expiring).toEqual([listing]);
    expect(groups.sublet).toHaveLength(0);
  });

  it('excludes non-expiring unqualified orders from all groups', () => {
    const groups = groupEntries([
      entry({ Kind: 'order', ExternalID: 'o-3', Eligible: false, Expiring: false }),
    ]);
    expect(groups.normal).toHaveLength(0);
    expect(groups.sublet).toHaveLength(0);
    expect(groups.expiring).toHaveLength(0);
    expect(groups.review).toHaveLength(0);
  });

  it('prioritizes review over sublet for expiring eligible orders with manual_review', () => {
    const groups = groupEntries([
      entry({
        Kind: 'order',
        ExternalID: 'o-4',
        Eligible: true,
        Expiring: true,
        Action: 'manual_review',
      }),
    ]);
    expect(groups.review).toHaveLength(1);
    expect(groups.sublet).toHaveLength(0);
  });

  it('puts idle assets and lease-channel listings into normal group', () => {
    const groups = groupEntries([
      entry({ Kind: 'asset', ExternalID: 'a-9' }),
      entry({ ExternalID: 'c-3', Channel: 'lease' }),
    ]);
    expect(groups.normal).toHaveLength(2);
  });
});

describe('labels', () => {
  it('maps action statuses to Chinese labels', () => {
    expect(actionStatusLabel('preview')).toBe('预计划');
    expect(actionStatusLabel('confirmed')).toBe('已确认');
    expect(actionStatusLabel('expired')).toBe('已废弃');
    expect(actionStatusLabel('unknown')).toBe('结果未知');
    expect(actionStatusLabel('weird')).toBe('weird');
  });

  it('distinguishes a simulation from a confirmed operation', () => {
    expect(actionStatusLabel('simulated')).toBe('模拟通过');
    expect(actionStatusLabel('simulation_blocked')).toBe('模拟未通过');
    expect(operationLabel('simulation_round')).toBe('模拟检查');
  });

  it('labels the item column, falling back to a dash', () => {
    expect(actionItemLabel('')).toBe('—');
    expect(actionItemLabel('AK-47 (久经沙场)')).toBe('AK-47 (久经沙场)');
  });

  it('maps operations', () => {
    expect(operationLabel('reprice')).toBe('调价');
    expect(operationLabel('enable_sublet')).toBe('开启转租');
    expect(operationLabel('urge_delivery')).toBe('催发货');
  });
});
