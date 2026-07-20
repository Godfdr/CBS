import { type ReactNode, useEffect, useState } from 'react';
import { NavLink, useNavigate } from 'react-router-dom';
import { useAuth } from '../../hooks/useAuth';
import * as api from '../../lib/api';

const NAV_ITEMS = [
  { to: '/dashboard', label: 'Dashboard', icon: <IconGrid /> },
  { to: '/customers', label: 'Customers', icon: <IconUsers /> },
  { to: '/accounts', label: 'Accounts', icon: <IconAccounts /> },
  { to: '/transactions', label: 'Transactions', icon: <IconTransactions /> },
  { to: '/payments', label: 'Payments', icon: <IconPayments /> },
  { to: '/products', label: 'Products', icon: <IconProducts /> },
];

const SYSTEM_ITEMS = [
  { to: '/ledger', label: 'Ledger & Trial Balance', icon: <IconLedger /> },
  { to: '/reconciliation', label: 'Reconciliation', icon: <IconRecon /> },
];

export default function DashboardLayout({ children }: { children: ReactNode }) {
  const { signOut, role } = useAuth();
  const navigate = useNavigate();
  const [health, setHealth] = useState<api.HealthResponse | null>(null);

  useEffect(() => {
    let mounted = true;
    async function check() {
      try {
        const h = await api.getHealth();
        if (mounted) setHealth(h);
      } catch {
        if (mounted) setHealth(null);
      }
    }
    check();
    const interval = setInterval(check, 15000);
    return () => {
      mounted = false;
      clearInterval(interval);
    };
  }, []);

  function handleSignOut() {
    signOut();
    navigate('/login');
  }

  const allUp = health?.status === 'ok';

  return (
    <div className="grid grid-cols-[240px_1fr] min-h-screen">
      <aside className="bg-navy-950 text-slate-300 flex flex-col p-3.5">
        <div className="flex items-center gap-2.5 px-2 pb-5 mb-2 border-b border-navy-700">
          <img src="/luncore-mark.png" alt="LunCore" className="w-8 h-8 object-contain flex-shrink-0" />
          <div className="leading-tight">
            <div className="font-extrabold text-[15px] text-white tracking-tight">LunCore</div>
            <div className="text-[9px] text-slate-500 tracking-[0.14em] font-semibold">CORE BANKING</div>
          </div>
        </div>

        <nav className="space-y-0.5">
          {NAV_ITEMS.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              className={({ isActive }) =>
                `flex items-center gap-2.5 px-3 py-2.5 rounded-lg text-[13.5px] font-medium transition-colors ${
                  isActive ? 'bg-brand-600 text-white font-semibold' : 'text-slate-400 hover:bg-navy-800 hover:text-slate-200'
                }`
              }
            >
              <span className="w-4 h-4 opacity-90">{item.icon}</span>
              {item.label}
            </NavLink>
          ))}
        </nav>

        <div className="mt-4">
          <div className="text-[10px] text-slate-600 uppercase tracking-[0.1em] font-bold px-3 pb-1.5">System</div>
          {SYSTEM_ITEMS.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              className={({ isActive }) =>
                `flex items-center gap-2.5 px-3 py-2.5 rounded-lg text-[13.5px] font-medium transition-colors ${
                  isActive ? 'bg-brand-600 text-white font-semibold' : 'text-slate-400 hover:bg-navy-800 hover:text-slate-200'
                }`
              }
            >
              <span className="w-4 h-4 opacity-90">{item.icon}</span>
              {item.label}
            </NavLink>
          ))}
        </div>

        <div className="mt-auto bg-navy-800 rounded-xl p-4">
          <div className="text-[12.5px] font-semibold text-slate-200 mb-0.5">Sandbox environment</div>
          <div className="text-[11px] text-slate-500 leading-relaxed mb-3">
            Simulated data on the demo rail. No live funds move.
          </div>
          <button
            onClick={handleSignOut}
            className="w-full bg-brand-600 hover:bg-brand-500 text-white text-xs font-semibold py-2 rounded-lg transition-colors"
          >
            Sign Out
          </button>
        </div>
      </aside>

      <div className="flex flex-col min-w-0">
        <header className="bg-white border-b border-border px-7 py-3.5 flex items-center gap-5">
          <div className="flex-1 max-w-[480px] flex items-center gap-2.5 bg-surface border border-border rounded-lg px-3.5 py-2.5 text-slate-400 text-[13px]">
            <IconSearch />
            <span>Search customers, accounts, transactions…</span>
            <kbd className="ml-auto bg-white border border-border rounded px-1.5 py-0.5 text-[10px] font-mono text-slate-400">⌘K</kbd>
          </div>

          <div className="flex items-center gap-4 ml-auto">
            <div className="flex items-center gap-1.5 text-xs font-semibold bg-[#eef2f9] border border-[#e2e8f5] rounded-full px-3 py-1.5">
              <span className={`w-1.5 h-1.5 rounded-full ${allUp ? 'bg-success' : 'bg-warning'}`} />
              {allUp ? 'Sandbox' : health === null ? 'Connecting…' : 'Degraded'}
            </div>

            <div className="flex items-center gap-2.5 pl-3.5 border-l border-border">
              <div className="w-8 h-8 rounded-full bg-brand-600 text-white flex items-center justify-center font-bold text-xs">
                {role ? role[0].toUpperCase() : 'U'}
              </div>
              <div className="leading-tight">
                <div className="text-[13px] font-semibold">{role ?? 'User'}</div>
                <div className="text-[11px] text-slate-400 capitalize">{role ?? 'guest'}</div>
              </div>
            </div>
          </div>
        </header>

        <main className="flex-1 p-7 pb-16">{children}</main>
      </div>
    </div>
  );
}

function IconGrid() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></svg>; }
function IconUsers() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="2" y="6" width="20" height="14" rx="2"/><path d="M2 10h20"/></svg>; }
function IconAccounts() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M3 21h18M5 21V7l7-4 7 4v14M9 9h1M9 13h1M14 9h1M14 13h1"/></svg>; }
function IconTransactions() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M20 7h-9M14 17H5M17 21l3-4-3-4M7 3L4 7l3 4"/></svg>; }
function IconPayments() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="1" y="4" width="22" height="16" rx="2"/><path d="M1 10h22"/></svg>; }
function IconLedger() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M12 20V10M18 20V4M6 20v-4"/></svg>; }
function IconProducts() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="3" y="7" width="18" height="13" rx="2"/><path d="M16 3v4M8 3v4M3 11h18"/></svg>; }
function IconRecon() { return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/></svg>; }
function IconSearch() { return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="11" cy="11" r="8"/><path d="M21 21l-4.35-4.35"/></svg>; }
