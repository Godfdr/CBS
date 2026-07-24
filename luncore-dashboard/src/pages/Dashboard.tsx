import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import Card from '../components/ui/Card';
import Button from '../components/ui/Button';
import StatusPill from '../components/ui/StatusPill';
import EmptyState from '../components/ui/EmptyState';
import SkeletonRows from '../components/ui/SkeletonRows';
import { useAuth } from '../hooks/useAuth';
import { getRoleProfile } from '../lib/roles';
import { TXN_TYPE_LABELS } from './Approvals';
import * as api from '../lib/api';
import { formatNaira, formatTime, formatCompactNaira } from '../lib/format';
import {
  IconUsers, IconAccounts, IconCheck, IconApprovals, IconTransfer, IconSend, IconInbox,
} from '../components/ui/icons';

export default function Dashboard() {
  const { role } = useAuth();
  const profile = getRoleProfile(role);

  const [trialBalance, setTrialBalance] = useState<api.TrialBalance | null>(null);
  const [customers, setCustomers] = useState<api.Customer[]>([]);
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [pendingApprovals, setPendingApprovals] = useState<api.PendingApproval[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let mounted = true;
    async function load() {
      try {
        const calls: Promise<unknown>[] = [
          api.getTrialBalance(),
          api.listCustomers(5, 0),
          api.listAccounts(5, 0),
        ];
        if (profile.canApprove) calls.push(api.listApprovals(5, 0));

        const results = await Promise.all(calls);
        if (!mounted) return;
        setTrialBalance(results[0] as api.TrialBalance);
        setCustomers(((results[1] as { data: api.Customer[] }).data) ?? []);
        setAccounts(((results[2] as { data: api.Account[] }).data) ?? []);
        if (profile.canApprove) {
          setPendingApprovals(((results[3] as { data: api.PendingApproval[] }).data) ?? []);
        }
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
  }, [profile.canApprove]);

  const activeAccounts = accounts.filter((a) => a.status === 'ACTIVE').length;

  return (
    <DashboardLayout>
      <div className="mb-6">
        <h1 className="text-[22px] font-bold tracking-tight mb-1">{headline(profile.dashboardVariant)}</h1>
        <p className="text-sm text-slate-500">{subheadline(profile.dashboardVariant)}</p>
      </div>

      {error && (
        <div className="bg-danger-bg text-danger text-sm rounded-lg px-4 py-3 mb-5 border border-red-100">
          {error} — is the API running on <code className="font-mono">localhost:8000</code>?
        </div>
      )}

      {/* Second Signatory: dedicated checker — approvals lead, everything else secondary */}
      {profile.dashboardVariant === 'checker' && (
        <div className="mb-5">
          <ApprovalsWidget approvals={pendingApprovals} loading={loading} prominent />
        </div>
      )}

      {/* Teller: maker-only, transaction-entry-focused home — no approvals visibility */}
      {profile.dashboardVariant === 'teller' && (
        <Card className="mb-5">
          <div className="text-[15px] font-bold mb-1">Quick Actions</div>
          <div className="text-xs text-slate-400 mb-4">Front-desk transaction entry</div>
          <div className="grid grid-cols-3 gap-3">
            <Link to="/transactions" className="flex flex-col items-center gap-2 border border-border rounded-xl py-4 hover:bg-surface hover:border-brand-500 transition-colors">
              <span className="w-9 h-9 rounded-lg bg-info-bg text-info flex items-center justify-center"><IconTransfer size={16} /></span>
              <span className="text-[12.5px] font-semibold">New Transfer</span>
            </Link>
            <Link to="/payments" className="flex flex-col items-center gap-2 border border-border rounded-xl py-4 hover:bg-surface hover:border-brand-500 transition-colors">
              <span className="w-9 h-9 rounded-lg bg-[#f2edfd] text-[#7c3aed] flex items-center justify-center"><IconSend size={16} /></span>
              <span className="text-[12.5px] font-semibold">Send Payment</span>
            </Link>
            <Link to="/accounts" className="flex flex-col items-center gap-2 border border-border rounded-xl py-4 hover:bg-surface hover:border-brand-500 transition-colors">
              <span className="w-9 h-9 rounded-lg bg-success-bg text-success flex items-center justify-center"><IconAccounts size={16} /></span>
              <span className="text-[12.5px] font-semibold">Open Account</span>
            </Link>
          </div>
        </Card>
      )}

      <div className={`grid gap-4 mb-5 ${profile.dashboardVariant === 'readonly' ? 'grid-cols-2' : 'grid-cols-4'}`}>
        <KpiCard label="Total Customers" value={loading ? '—' : customers.length.toString()} icon={<IconUsers size={16} />} tint="blue" delta="Live from API" />
        <KpiCard label="Open Accounts" value={loading ? '—' : accounts.length.toString()} icon={<IconAccounts size={16} />} tint="purple" delta={`${activeAccounts} active`} />
        {profile.dashboardVariant !== 'readonly' && (
          <KpiCard label="Settled Entries" value={loading ? '—' : (trialBalance?.total_entries ?? 0).toLocaleString()} icon={<IconTransfer size={16} />} tint="amber" delta="All time" />
        )}
        {profile.canApprove ? (
          <Link to="/approvals" className="block">
            <KpiCard
              label="Pending Approvals"
              value={loading ? '—' : pendingApprovals.length.toString()}
              icon={<IconApprovals size={16} />}
              tint={pendingApprovals.length > 0 ? 'warn' : 'green'}
              delta={pendingApprovals.length > 0 ? 'Needs your review' : 'Queue is clear'}
            />
          </Link>
        ) : (
          <KpiCard label="Trial Balance" value={loading ? '—' : formatNaira(trialBalance?.difference_kobo ?? 0)} icon={<IconCheck size={16} />} tint="green" delta={trialBalance?.is_balanced ? 'Balanced' : 'Investigate'} />
        )}
      </div>

      {(profile.dashboardVariant === 'executive' || profile.dashboardVariant === 'operations' || profile.dashboardVariant === 'branch') && profile.canApprove && pendingApprovals.length > 0 && (
        <div className="mb-5">
          <ApprovalsWidget approvals={pendingApprovals} loading={loading} />
        </div>
      )}

      <div className="grid grid-cols-[1.65fr_1fr] gap-4 mb-5">
        <Card>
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
            <EmptyState icon={<IconAccounts size={18} />} title="No accounts yet" description="Open one from the Accounts page." compact />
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
        </Card>

        <Card>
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
                <IconCheck size={12} /> {trialBalance?.is_balanced ? 'Balanced' : 'Out of balance'}
              </div>
            )}
          </div>

          <div className="h-px bg-slate-100 my-4" />

          <div className="text-[13px] font-bold mb-2.5">Recent Customers</div>
          {loading ? (
            <SkeletonRows compact />
          ) : customers.length === 0 ? (
            <EmptyState icon={<IconUsers size={18} />} title="No customers yet" compact />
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
        </Card>
      </div>
    </DashboardLayout>
  );
}

function headline(variant: string): string {
  switch (variant) {
    case 'executive': return 'Executive Overview';
    case 'operations': return 'Operations Overview';
    case 'branch': return 'Branch Overview';
    case 'checker': return 'Approvals Queue';
    case 'teller': return 'Teller Desk';
    default: return 'Overview';
  }
}

function subheadline(variant: string): string {
  switch (variant) {
    case 'executive': return "Bank-wide performance and operational status.";
    case 'operations': return "Cross-branch operations and approvals.";
    case 'branch': return "Your branch's accounts, transactions, and pending approvals.";
    case 'checker': return 'Requests awaiting your signoff, across your scope.';
    case 'teller': return 'Front-desk transactions and account servicing.';
    default: return "Here's what's moving through LunCore right now.";
  }
}

function ApprovalsWidget({ approvals, loading, prominent }: { approvals: api.PendingApproval[]; loading: boolean; prominent?: boolean }) {
  return (
    <Card padding="none" className="overflow-hidden">
      <div className="px-5 py-4 border-b border-slate-50 flex items-center justify-between">
        <div>
          <div className="text-[15px] font-bold">Pending Approvals</div>
          <div className="text-xs text-slate-400">Requests waiting on your signoff</div>
        </div>
        <Link to="/approvals" className="text-[12.5px] font-semibold text-brand-600">Open queue</Link>
      </div>
      {loading ? (
        <div className="p-5"><SkeletonRows compact rows={prominent ? 4 : 2} /></div>
      ) : approvals.length === 0 ? (
        <EmptyState icon={<IconInbox size={18} />} title="No pending approvals" description="You're all caught up." compact />
      ) : (
        <div>
          {approvals.slice(0, prominent ? 8 : 4).map((a) => (
            <div key={a.id} className="flex items-center justify-between px-5 py-3 border-t border-slate-50 first:border-t-0 bg-warning-bg/20">
              <div>
                <div className="text-[12.5px] font-semibold">{TXN_TYPE_LABELS[a.transaction_type] ?? a.transaction_type}</div>
                <div className="text-[11px] text-slate-400 capitalize">{a.initiator_role.replace(/_/g, ' ')} · {a.required_approvals === 2 ? 'dual control' : 'single approval'}</div>
              </div>
              <div className="flex items-center gap-3">
                <span className="font-mono text-[13px] font-semibold">{formatNaira(a.amount_kobo)}</span>
                <Link to="/approvals"><Button size="sm" variant="primary">Review</Button></Link>
              </div>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}

function KpiCard({ label, value, icon, tint, delta }: { label: string; value: string; icon: React.ReactNode; tint: 'blue' | 'purple' | 'amber' | 'green' | 'warn'; delta: string }) {
  const tints: Record<string, string> = {
    blue: 'bg-info-bg text-info',
    purple: 'bg-[#f2edfd] text-[#7c3aed]',
    amber: 'bg-warning-bg text-warning',
    green: 'bg-success-bg text-success',
    warn: 'bg-warning-bg text-warning',
  };
  const deltaTint = tint === 'warn' ? 'text-warning' : 'text-success';
  return (
    <Card padding="sm" className="hover:border-brand-500/40 transition-colors">
      <div className="flex items-start justify-between mb-3">
        <div className="text-[12.5px] text-slate-500 font-medium">{label}</div>
        <div className={`w-9 h-9 rounded-[10px] flex items-center justify-center flex-shrink-0 ${tints[tint]}`}>{icon}</div>
      </div>
      <div className="text-[25px] font-bold tracking-tight mb-1.5 truncate">{value}</div>
      <div className={`text-xs font-semibold ${deltaTint}`}>{delta}</div>
    </Card>
  );
}
