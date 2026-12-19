import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import {
  DEFAULT_LEASE_ACTIVE_REFRESH_HOURS,
  DEFAULT_LEASE_SERVICE_FEE_PCT,
  DEFAULT_LEASE_SUBLET_RATE_PCT,
} from '../lib/constants';

export type ThemeMode = 'light' | 'dark';

interface UIStore {
  selectedAccountId: number | null;
  setSelectedAccount: (id: number | null) => void;
  themeMode: ThemeMode;
  toggleThemeMode: () => void;
  sidebarCollapsed: boolean;
  toggleSidebar: () => void;
  leaseServiceFeePct: number;
  setLeaseServiceFeePct: (value: number) => void;
  leaseSubletRatePct: number;
  setLeaseSubletRatePct: (value: number) => void;
  leaseActiveRefreshHours: number;
  setLeaseActiveRefreshHours: (value: number) => void;
}

export const useUIStore = create<UIStore>()(
  persist(
    (set) => ({
      selectedAccountId: null,
      setSelectedAccount: (id) => set({ selectedAccountId: id }),
      themeMode: 'dark',
      toggleThemeMode: () => set((s) => ({ themeMode: s.themeMode === 'dark' ? 'light' : 'dark' })),
      sidebarCollapsed: false,
      toggleSidebar: () => set((s) => ({ sidebarCollapsed: !s.sidebarCollapsed })),
      leaseServiceFeePct: DEFAULT_LEASE_SERVICE_FEE_PCT,
      setLeaseServiceFeePct: (value) => set({ leaseServiceFeePct: value }),
      leaseSubletRatePct: DEFAULT_LEASE_SUBLET_RATE_PCT,
      setLeaseSubletRatePct: (value) => set({ leaseSubletRatePct: value }),
      leaseActiveRefreshHours: DEFAULT_LEASE_ACTIVE_REFRESH_HOURS,
      setLeaseActiveRefreshHours: (value) => set({ leaseActiveRefreshHours: value }),
    }),
    {
      name: 'cs2-ledger-ui',
      partialize: (s) => ({
        themeMode: s.themeMode,
        sidebarCollapsed: s.sidebarCollapsed,
        leaseServiceFeePct: s.leaseServiceFeePct,
        leaseSubletRatePct: s.leaseSubletRatePct,
        leaseActiveRefreshHours: s.leaseActiveRefreshHours,
      }),
    },
  ),
);
