import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { formatNaira, formatTime, formatCompactNaira } from '../lib/format';

export default function Dashboard() {
  const [trialBalance, setTrialBalance] = useState<api.TrialBalance | null>(null);
  const [customers, setCustomers] = useState<api.Customer[]>([]);
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let mounted = true;
    async function load() {
      try {
        const [tb, custRes, acctRes] = await Promise.all([
          api.getTrialBalance(),
          api.listCustomers(5, 0),
          api.listAccounts(5, 0),
        ]);
        if (!mounted) return;
        setTrialBalance(tb);
        setCustomers(custRes.data ?? []);
        setAccounts(acctRes.data ?? []);
      } catch (err) {
        if (mounted) setError(err instanceof Error ? err.message : 'Failed to load dashboard data');
      } finally {
        if (mounted) setLoading(false);
      }
    }
    load();
    const interval = setInterval(load, 8000);
    return () => {
      mounted = false;
      clearInterval(interval);
    };
  }, []);

  return (
    <DashboardLayout>
      <div className="mb-6">
        <h1 className="text-[22px] font-bold tracking-tight mb-1">Overview</h1>
        <p className="text-sm text-slate-500">Here's what's moving through LunCore right now.</p>
      </div>

      {error && (
        <div className="bg-danger-bg text-danger text-sm rounded-lg px-4 py-3 mb-5 border border-red-100">
          {error} — is the API running on <code className="font-mono">localhost:8000</code>?
        </div>
      )}

      <div className="grid grid-cols-4 gap-4 mb-5">
        <KpiCard label="Total Customers" value={loading ? '—' : customers.length.toString()} icon={<IconUsers />} tint="blue" delta="Live from API" />
        <KpiCard label="Open Accounts" value={loading ? '—' : accounts.length.toString()} icon={<IconAccounts />} tint="purple" delta={`${accounts.filter((a) => a.status === 'ACTIVE').length} active`} />
        <KpiCard label="Settled Entries" value={loading ? '—' : (trialBalance?.total_entries ?? 0).toLocaleString()} icon={<IconFlow />} tint="amber" delta="All time" />
        <KpiCard label="Trial Balance" value={loading ? '—' : formatNaira(trialBalance?.difference_kobo ?? 0)} icon={<IconCheck />} tint="green" delta={trialBalance?.is_balanced ? 'Balanced' : 'Investigate'} />
      </div>

      <div className="grid grid-cols-[1.65fr_1fr] gap-4 mb-5">
        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="flex items-center justify-between mb-4">
            <div>
              <div className="text-[15px] font-bold">Recent Accounts</div>
              <div className="text-xs text-slate-400">Latest accounts opened on the platform</div>
            </div>
            <Link to="/accounts" className="text-[12.5px] font-semibold text-brand-600">View all</Link>
          </div>

          {loading ? (
            <SkeletonRows />
          ) : accounts.length === 0 ? (
            <EmptyState label="No accounts yet — open one from the Accounts page." />
          ) : (
            <table className="w-full">
              <thead>
                <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold">
                  <th className="pb-2.5">Account</th>
                  <th className="pb-2.5">Type</th>
                  <th className="pb-2.5">Currency</th>
                  <th className="pb-2.5 text-right">Opened</th>
                  <th className="pb-2.5">Status</th>
                </tr>
              </thead>
              <tbody>
                {accounts.map((a) => (
                  <tr key={a.id} className="border-t border-slate-50">
                    <td className="py-3">
                      <Link to={`/accounts/${a.id}`} className="font-mono text-[12.5px] text-brand-600 hover:underline">{a.account_number}</Link>
                    </td>
                    <td className="py-3 text-[13px] text-slate-600">{a.account_type}</td>
                    <td className="py-3 text-[13px] text-slate-600">{a.currency}</td>
                    <td className="py-3 text-[12px] text-slate-400 text-right">{formatTime(a.opened_at)}</td>
                    <td className="py-3"><StatusPill status={a.status} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="text-[15px] font-bold mb-4">Trial Balance</div>
          <div className="text-center py-4">
            <div className="text-xs text-slate-500 mb-2.5">Debits − Credits</div>
            <div className={`text-[34px] font-extrabold font-mono tracking-tight ${trialBalance?.is_balanced ? 'text-success' : 'text-danger'}`}>
              {loading ? '—' : formatCompactNaira(trialBalance?.difference_kobo ?? 0)}
            </div>
            <div className="text-[11.5px] text-slate-400 mt-2.5">
              {loading ? 'Loading…' : `${(trialBalance?.total_entries ?? 0).toLocaleString()} settled entries checked`}
            </div>
            {!loading && (
              <div className={`inline-flex items-center gap-1.5 mt-3.5 text-[11.5px] font-bold px-3.5 py-1.5 rounded-full ${trialBalance?.is_balanced ? 'bg-success-bg text-success' : 'bg-danger-bg text-danger'}`}>
                <IconCheck small /> {trialBalance?.is_balanced ? 'Balanced' : 'Out of balance'}
              </div>
            )}
          </div>

          <div className="h-px bg-slate-100 my-4" />

          <div className="text-[13px] font-bold mb-2.5">Recent Customers</div>
          {loading ? (
            <SkeletonRows compact />
          ) : customers.length === 0 ? (
            <EmptyState label="No customers yet." compact />
          ) : (
            customers.map((c) => (
              <Link to={`/customers/${c.id}`} key={c.id} className="flex items-center justify-between py-2.5 border-t border-slate-50 first:border-t-0 hover:bg-surface -mx-1 px-1 rounded">
                <div className="flex items-center gap-2.5">
                  <div className="w-7 h-7 rounded-full bg-info-bg text-info flex items-center justify-center font-bold text-[11px]">
                    {c.customer_type === 'CORPORATE' ? 'CO' : 'IN'}
                  </div>
                  <div>
                    <div className="text-[12.5px] font-semibold">{c.customer_type === 'CORPORATE' ? c.company_name : `${c.first_name} ${c.last_name}`}</div>
                    <div className="text-[11px] text-slate-400">{c.cif_number}</div>
                  </div>
                </div>
                <StatusPill status={c.kyc_status} />
              </Link>
            ))
          )}
        </div>
      </div>
    </DashboardLayout>
  );
}

function KpiCard({ label, value, icon, tint, delta }: { label: string; value: string; icon: React.ReactNode; tint: 'blue' | 'purple' | 'amber' | 'green'; delta: string }) {
  const tints: Record<string, string> = {
    blue: 'bg-info-bg text-info',
    purple: 'bg-[#f2edfd] text-[#7c3aed]',
    amber: 'bg-warning-bg text-warning',
    green: 'bg-success-bg text-success',
  };
  return (
    <div className="bg-white border border-border rounded-2xl p-4.5">
      <div className="flex items-start justify-between mb-3">
        <div className="text-[12.5px] text-slate-500 font-medium">{label}</div>
        <div className={`w-9 h-9 rounded-[10px] flex items-center justify-center ${tints[tint]}`}>{icon}</div>
      </div>
      <div className="text-[25px] font-bold tracking-tight mb-1.5 truncate">{value}</div>
      <div className="text-xs font-semibold text-success">{delta}</div>
    </div>
  );
}

function SkeletonRows({ compact }: { compact?: boolean }) {
  return (
    <div className="space-y-3">
      {[1, 2, 3].map((i) => (
        <div key={i} className={`bg-slate-100 rounded animate-pulse ${compact ? 'h-8' : 'h-10'}`} />
      ))}
    </div>
  );
}

function EmptyState({ label, compact }: { label: string; compact?: boolean }) {
  return <div className={`text-center text-slate-400 text-[12.5px] ${compact ? 'py-4' : 'py-10'}`}>{label}</div>;
}

function IconUsers() { return <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M17 21v-2a4 4 0 00-4-4H5a4 4 0 00-4 4v2"/><circle cx="9" cy="7" r="4"/></svg>; }
function IconAccounts() { return <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M3 21h18M5 21V7l7-4 7 4v14"/></svg>; }
function IconFlow() { return <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M17 1l4 4-4 4M3 11V9a4 4 0 014-4h14M7 23l-4-4 4-4M21 13v2a4 4 0 01-4 4H3"/></svg>; }
function IconCheck({ small }: { small?: boolean }) {
  const s = small ? 12 : 16;
  return <svg width={s} height={s} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={small ? 3 : 2}><path d="M20 6L9 17l-5-5"/></svg>;
}
