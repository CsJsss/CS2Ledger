# Changelog

All notable changes to CS2 Ledger will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.1] - 2026-12-19

### Added

- Add per-account automatic sync with a configurable global interval in settings (default 30 minutes, range 1–1440 minutes).
- Add rental analytics: hourly leased-out trend charts with zoom, and current active-rental analysis with type/item rankings, order status, 0CD state, merged same-item totals, and configurable refresh interval.
- Submit inline 0CD dynamic pricing on listing and repricing with read-back verification; preserve existing dynamic coefficients and pause listings using custom fixed 0CD prices.
- Read soon-due 0CD listings through YouPin's dedicated API and apply the existing pricing rules.
- Add manual and automatic delivery reminders for sublet orders waiting on the previous renter.
- Support template name patterns and free-rent cap precedence in policy rules; show item wear and float in the policy asset picker.
- Integrate the shared UUYP Go SDK via `third_party/cs2-uuyp-sdk`.

### Changed

- Default the managed round cap to 50 and accept string commodity IDs in reprice receipts.
- Use shared rate-limit cooldowns and page pacing for YouPin lease requests.

### Fixed

- Cap the suggested long rent at the suggested short rent.
- Hide unqualified expiring orders from the soon-due 0CD pricing group.

### Known issues

- Repricing a sublet listing while "Enable 0CD sublet" is unchecked may still clear its 0CD setting. Verify the listing in YouPin after repricing.
- Listings using custom fixed 0CD pricing are not auto-repriced; switch to dynamic pricing in YouPin and resume the listing manually.
- Inline 0CD pricing on listing and repricing still needs validation with a live account.

## [0.2.0] - 2026-12-18

### Added

- Compare prices across marketplaces, filter by spread, save favorites, and view price history.
- Preview or simulate YouPin rentals before enabling live automation. Manage listings, adjust rents, and enable eligible 0CD sublets manually or on a schedule.
- Pause individual items, review action history, and keep the latest preview and run progress when switching pages.
- Track rental income, renewals, service fees, and net earnings by account and date range.

### Security

- Block automatic redirects on platform API requests to prevent credential forwarding and repeated writes.
- Keep raw platform responses out of rental and price errors, billing logs, and order diagnostics.

### Known issues

- Repricing a sublet listing can disable its 0CD setting. Check the listing in YouPin after repricing, even if subletting still appears enabled on the order.

## [0.1.4] - 2026-05-25

### Fixed

- Race condition in market price service by adding mutex lock
- Item name matching discrepancies between platform naming conventions
- CSQAQ client issues

## [0.1.3] - 2026-05-25

### Changed

- Merge feat/upgrade-ui (PR #7, #8)

## [0.1.2] - 2026-05-24

### Added

- Premium dark theme with orange accent, light/dark mode toggle
- Sidebar with collapsible toggle and active indicator
- Dashboard net worth hero card with monthly P&L sparkline
- Stat cards with gradient backgrounds, semantic P&L colors
- Dark-themed ECharts P&L chart (theme-aware)
- Market price update timestamp column in inventory
- P&L percentage column with server-side sorting
- Inventory group expand/collapse by item name + exterior
- CSS transitions for theme toggle, sidebar, and cards

### Changed

- Monospace numeric columns (JetBrains Mono) in all data tables
- Updated README and screenshots

### Fixed

- Missing `updated_at` in GetAllPrices Select

## [0.1.1] - 2026-05-23

### Added

- CSQAQ market price data integration for unrealized P&L calculation
- Server-side pagination for better performance
- Chinese (i18n) localization
- CSQAQ goods name resolution and unified HTTP client
- Per-exterior inventory grouping
- Account balance display features
- Sync-triggered data refresh

### Fixed

- `ensureProvider` on CSQAQ account addition
- Goods name normalization for cross-platform matching

### Changed

- Removed unused CI lint workflows

## [0.1.0] - 2026-05-16

### Added

- Multi-platform account management (BUFF / 悠悠有品 / C5 / ECO)
- Inventory management
- Trade record auto-fetch from platform buy/sell histories
- Realized P&L and comprehensive P&L summary
- Dashboard with net worth, distribution charts, and trend view
- Monthly P&L breakdown across all accounts
- CLI tool (`platform-cli`) for platform API debugging
- Wails-based desktop application shell (Go + React/TypeScript + MUI)
- Local SQLite (WAL mode) storage — all data stays on-device
