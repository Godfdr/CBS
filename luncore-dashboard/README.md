# LunCore Dashboard

React + TypeScript + Tailwind v4 admin dashboard for the LunCore Core Banking System.
Talks to your real Go API — no mock data.

## Prerequisites

- Node.js 18+
- Your LunCore Go API running locally on `http://localhost:8000` (see the main CBS repo)

## Setup

```bash
npm install
npm run dev
```

Open **http://localhost:5173**

The dev server proxies `/api`, `/auth`, and `/health` to `localhost:8000` automatically
(see `vite.config.ts`) — this avoids CORS issues entirely since the browser only ever
talks to `localhost:5173`.

## Login

Use the account-type tabs on the sign-in screen (Staff / Customer / Administrator) —
clicking a tab auto-fills the matching demo credential seeded by your backend's
`003_production_gaps.sql` migration:

| Tab | Client ID | Secret |
|---|---|---|
| Staff | `cbs-operator` | `demo_operator_secret` |
| Customer | `cbs-viewer` | `demo_viewer_secret` |
| Administrator | `cbs-admin` | `demo_admin_secret` |

## What's wired to the live API

- **Dashboard** — trial balance, recent accounts, recent customers (polls every 8s)
- **Customers** — list + create (individual/corporate)
- **Customer detail** — linked accounts with live balances
- **Accounts** — list with live balances
- **Account detail** — balance, ledger entries, transaction history (polls every 6s)
- **Transactions** — 3-step transfer wizard (Details -> Review -> Confirm), idempotency-keyed
- **Transaction detail** — T-account double-entry visualization, event stream, compliance panel
- **Payments** — interbank payment list + send form (nostro/vostro simulation)
- **Ledger** — live trial balance with auto-refresh every 5s

## Build for production

```bash
npm run build
```

Outputs to `dist/`. Note: the Vite proxy only works in dev mode (`npm run dev`).
For a production build, either serve it behind the same reverse proxy as your Go API,
or set the API base URL via environment config before building.

## Brand assets

Logo files are in `public/luncore-mark.png` (white version, used on dark backgrounds)
and `public/luncore-mark-navy.png` (for light backgrounds).
