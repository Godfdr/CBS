import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { customerDisplayName, formatDateTime, formatNaira } from '../lib/format';

export default function CustomerDetail() {
  const { id } = useParams<{ id: string }>();
  const [customer, setCustomer] = useState<api.Customer | null>(null);
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [balances, setBalances] = useState<Record<string, api.Balance>>({});
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!id) return;
    let mounted = true;
    async function load() {
      try {
        const [cust, acctRes] = await Promise.all([
          api.getCustomer(id!),
          api.listCustomerAccounts(id!),
        ]);
        if (!mounted) return;
        setCustomer(cust);
        setAccounts(acctRes.data ?? []);

        const balMap: Record<string, api.Balance> = {};
        await Promise.all(
          (acctRes.data ?? []).map(async (a) => {
            try {
              balMap[a.id] = await api.getBalance(a.id);
            } catch { /* ignore individual failures */ }
          })
        );
        if (mounted) setBalances(balMap);
      } finally {
        if (mounted) setLoading(false);
      }
    }
    load();
    return () => { mounted = false; };
  }, [id]);

  if (loading) {
    return (
      <DashboardLayout>
        <div className="text-center py-20 text-slate-400">Loading customer…</div>
      </DashboardLayout>
    );
  }

  if (!customer) {
    return (
      <DashboardLayout>
        <div className="text-center py-20 text-slate-400">Customer not found.</div>
      </DashboardLayout>
    );
  }

  return (
    <DashboardLayout>
      <div className="text-xs text-slate-400 mb-2">
        <Link to="/customers" className="hover:underline">Customers</Link> / <b className="text-brand-600">{customerDisplayName(customer)}</b>
      </div>

      <div className="flex items-center gap-4 mb-7">
        <div className="w-14 h-14 rounded-full bg-info-bg text-info flex items-center justify-center font-bold text-lg">
          {customer.customer_type === 'CORPORATE' ? 'CO' : 'IN'}
        </div>
        <div>
          <h1 className="text-[20px] font-bold tracking-tight">{customerDisplayName(customer)}</h1>
          <div className="text-sm text-slate-500 font-mono">{customer.cif_number}</div>
        </div>
        <div className="ml-auto flex gap-2">
          <StatusPill status={customer.status} />
          <StatusPill status={customer.kyc_status} />
        </div>
      </div>

      <div className="grid grid-cols-[1fr_320px] gap-5">
        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="text-[15px] font-bold mb-4">Accounts</div>
          {accounts.length === 0 ? (
            <div className="text-center py-10 text-slate-400 text-sm">No accounts opened for this customer yet.</div>
          ) : (
            <table className="w-full">
              <thead>
                <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold">
                  <th className="pb-2.5">Account</th>
                  <th className="pb-2.5">Type</th>
                  <th className="pb-2.5 text-right">Balance</th>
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
                    <td className="py-3 text-[13px] text-right font-mono font-semibold">
                      {balances[a.id] ? formatNaira(balances[a.id].balance_kobo) : '—'}
                    </td>
                    <td className="py-3"><StatusPill status={a.status} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="text-[15px] font-bold mb-4">Details</div>
          <InfoRow label="Customer Type" value={customer.customer_type} />
          <InfoRow label="KYC Tier" value={`Tier ${customer.kyc_tier}`} />
          <InfoRow label="Risk Rating" value={customer.risk_rating} />
          <InfoRow label="Created" value={formatDateTime(customer.created_at)} />
        </div>
      </div>
    </DashboardLayout>
  );
}

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between py-2.5 border-b border-slate-50 last:border-0 text-[12.5px]">
      <span className="text-slate-500">{label}</span>
      <span className="font-semibold">{value}</span>
    </div>
  );
}
