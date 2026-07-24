import { type ReactNode, useEffect, useState } from 'react';
import { NavLink, useNavigate } from 'react-router-dom';
import { useAuth } from '../../hooks/useAuth';
import * as api from '../../lib/api';
import { getRoleProfile, isNavVisible } from '../../lib/roles';
import {
  IconGrid, IconUsers, IconAccounts, IconTransactions, IconPayments, IconProducts,
  IconLedger, IconRecon, IconApprovals, IconSearch, IconMenu, IconX,
} from '../ui/icons';

const NAV_ITEMS = [
  { to: '/dashboard', label: 'Dashboard', icon: <IconGrid size={16} /> },
  { to: '/customers', label: 'Customers', icon: <IconUsers size={16} /> },
  { to: '/accounts', label: 'Accounts', icon: <IconAccounts size={16} /> },
  { to: '/transactions', label: 'Transactions', icon: <IconTransactions size={16} /> },
  { to: '/payments', label: 'Payments', icon: <IconPayments size={16} /> },
  { to: '/approvals', label: 'Approvals', icon: <IconApprovals size={16} /> },
  { to: '/products', label: 'Products', icon: <IconProducts size={16} /> },
];

const SYSTEM_ITEMS = [
  { to: '/ledger', label: 'Ledger & Trial Balance', icon: <IconLedger size={16} /> },
  { to: '/reconciliation', label: 'Reconciliation', icon: <IconRecon size={16} /> },
];

export default function DashboardLayout({ children }: { children: ReactNode }) {
  const { signOut, role } = useAuth();
  const navigate = useNavigate();
  const [health, setHealth] = useState<api.HealthResponse | null>(null);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);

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
  const profile = getRoleProfile(role);
  const visibleNavItems = NAV_ITEMS.filter((item) => isNavVisible(role, item.to));
  const visibleSystemItems = SYSTEM_ITEMS.filter((item) => isNavVisible(role, item.to));

  const sidebarContent = (
    <>
      <div className="flex items-center justify-between px-2 pb-5 mb-2 border-b border-navy-700">
        <div className="flex items-center gap-2.5">
          <img src="/luncore-mark.png" alt="LunCore" className="w-8 h-8 object-contain flex-shrink-0" />
          <div className="leading-tight">
            <div className="font-extrabold text-[15px] text-white tracking-tight">LunCore</div>
            <div className="text-[9px] text-slate-500 tracking-[0.14em] font-semibold">CORE BANKING</div>
          </div>
        </div>
        <button
          onClick={() => setMobileNavOpen(false)}
          className="lg:hidden text-slate-400 hover:text-white p-1"
          aria-label="Close navigation"
        >
          <IconX size={18} />
        </button>
      </div>

      <div className="text-[10px] text-slate-600 uppercase tracking-[0.12em] font-bold px-3 pb-1.5">Workspace</div>
      <nav className="space-y-0.5 mb-4">
        {visibleNavItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            onClick={() => setMobileNavOpen(false)}
            className={({ isActive }) =>
              `flex items-center gap-2.5 px-3 py-2.5 rounded-lg text-[13.5px] font-medium transition-colors ${
                isActive ? 'bg-brand-600 text-white font-semibold' : 'text-slate-400 hover:bg-navy-800 hover:text-slate-200'
              }`
            }
          >
            <span className="w-4 h-4 opacity-90 flex-shrink-0">{item.icon}</span>
            {item.label}
          </NavLink>
        ))}
      </nav>

      {visibleSystemItems.length > 0 && (
        <div className="mb-4">
          <div className="text-[10px] text-slate-600 uppercase tracking-[0.12em] font-bold px-3 pb-1.5">Back Office</div>
          {visibleSystemItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              onClick={() => setMobileNavOpen(false)}
              className={({ isActive }) =>
                `flex items-center gap-2.5 px-3 py-2 rounded-lg text-[13px] font-medium transition-colors ${
                  isActive ? 'bg-brand-600 text-white font-semibold' : 'text-slate-500 hover:bg-navy-800 hover:text-slate-200'
                }`
              }
            >
              <span className="w-4 h-4 opacity-80 flex-shrink-0">{item.icon}</span>
              {item.label}
            </NavLink>
          ))}
        </div>
      )}

      <div className="mt-auto space-y-3">
        {/* Persistent "who am I" identity chip — every screen in the design
            reference carries this at the sidebar foot so role never has to
            be inferred from context. */}
        <div className="flex items-center gap-2.5 bg-navy-800 rounded-xl p-3">
          <div className="w-8 h-8 rounded-full bg-brand-600 text-white flex items-center justify-center font-bold text-xs flex-shrink-0">
            {profile.label[0]}
          </div>
          <div className="leading-tight min-w-0">
            <div className="text-[12.5px] font-semibold text-white truncate">{profile.label}</div>
            <div className="text-[10.5px] text-slate-400">{profile.scope} access</div>
          </div>
        </div>

        <div className="bg-navy-800 rounded-xl p-4">
          <div className="text-[12.5px] font-semibold text-slate-200 mb-0.5">Sandbox environment</div>
          <div className="text-[11px] text-slate-500 leading-relaxed mb-3">
            Simulated data on the demo rail. No live funds move.
          </div>
          <button
            onClick={handleSignOut}
            className="w-full bg-brand-600 hover:bg-brand-500 text-white text-xs font-semibold py-2 rounded-lg transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-400"
          >
            Sign Out
          </button>
        </div>
      </div>
    </>
  );

  return (
    <div className="lg:grid lg:grid-cols-[240px_1fr] min-h-screen">
      {/* Mobile off-canvas overlay */}
      {mobileNavOpen && (
        <div className="lg:hidden fixed inset-0 bg-black/40 z-40" onClick={() => setMobileNavOpen(false)} />
      )}
      <aside
        className={`bg-navy-950 text-slate-300 flex flex-col p-3.5 fixed lg:static inset-y-0 left-0 w-[240px] z-50 transition-transform lg:translate-x-0 ${
          mobileNavOpen ? 'translate-x-0' : '-translate-x-full'
        }`}
      >
        {sidebarContent}
      </aside>

      <div className="flex flex-col min-w-0">
        <header className="bg-white border-b border-border px-4 sm:px-7 py-3.5 flex items-center gap-3 sm:gap-5">
          <button
            onClick={() => setMobileNavOpen(true)}
            className="lg:hidden text-slate-500 hover:text-navy-950 p-1.5 -ml-1.5 flex-shrink-0"
            aria-label="Open navigation"
          >
            <IconMenu size={20} />
          </button>

          <div className="flex-1 max-w-[480px] hidden sm:flex items-center gap-2.5 bg-surface border border-border rounded-lg px-3.5 py-2.5 text-slate-400 text-[13px]">
            <IconSearch size={15} />
            <span className="truncate">Search customers, accounts, transactions…</span>
            <kbd className="ml-auto bg-white border border-border rounded px-1.5 py-0.5 text-[10px] font-mono text-slate-400">⌘K</kbd>
          </div>

          <div className="flex items-center gap-4 ml-auto">
            <div className="hidden sm:flex items-center gap-1.5 text-xs font-semibold bg-[#eef2f9] border border-[#e2e8f5] rounded-full px-3 py-1.5">
              <span className={`w-1.5 h-1.5 rounded-full ${allUp ? 'bg-success' : 'bg-warning'}`} />
              {allUp ? 'Sandbox' : health === null ? 'Connecting…' : 'Degraded'}
            </div>

            <div className="flex items-center gap-2.5 pl-3.5 border-l border-border">
              <div className="w-8 h-8 rounded-full bg-brand-600 text-white flex items-center justify-center font-bold text-xs flex-shrink-0">
                {profile.label[0]}
              </div>
              <div className="leading-tight hidden sm:block">
                <div className="text-[13px] font-semibold">{profile.label}</div>
                <div className="text-[11px] text-slate-400">{profile.scope}{profile.canApprove ? ' · Approver' : ''}</div>
              </div>
            </div>
          </div>
        </header>

        <main className="flex-1 p-4 sm:p-7 pb-16 min-w-0">{children}</main>
      </div>
    </div>
  );
}
