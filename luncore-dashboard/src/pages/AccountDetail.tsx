import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { formatNaira, formatDateTime } from '../lib/format';

export default function AccountDetail() {
  const { id } = useParams<{ id: string }>();
  const [account, setAccount] = useState<api.Account | null>(null);
  const [balance, setBalance] = useState<api.Balance | null>(null);
  const [entries, setEntries] = useState<api.LedgerEntry[]>([]);
  const [transactions, setTransactions] = useState<api.Transaction[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!id) return;
    let mounted = true;
    async function load() {
      try {
        const [acct, bal, entriesRes, txnRes] = await Promise.all([
          api.getAccount(id!),
          api.getBalance(id!),
          api.listAccountEntries(id!),
          api.getAccountTransactions(id!),
        ]);
        if (!mounted) return;
        setAccount(acct);
        setBalance(bal);
        setEntries(entriesRes.data ?? []);
        setTransactions(txnRes.data ?? []);
      } finally {
        if (mounted) setLoading(false);
      }
    }
    load();
    const interval = setInterval(load, 6000);
    return () => { mounted = false; clearInterval(interval); };
  }, [id]);

  if (loading) return <DashboardLayout><div className="text-center py-20 text-slate-400">Loading account…</div></DashboardLayout>;
  if (!account) return <DashboardLayout><div className="text-center py-20 text-slate-400">Account not found.</div></DashboardLayout>;

  return (
    <DashboardLayout>
      <div className="text-xs text-slate-400 mb-2">
        <Link to="/accounts" className="hover:underline">Accounts</Link> / <b className="text-brand-600 font-mono">{account.account_number}</b>
      </div>

      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[20px] font-bold tracking-tight font-mono">{account.account_number}</h1>
          <div className="text-sm text-slate-500">{account.account_type} · {account.currency}</div>
        </div>
        <StatusPill status={account.status} />
      </div>

      <div className="bg-white border border-border rounded-2xl p-6 mb-5 text-center">
        <div className="text-xs text-slate-500 mb-2">Available Balance</div>
        <div className="text-[36px] font-extrabold font-mono tracking-tight text-brand-600">
          {balance ? formatNaira(balance.balance_kobo) : '—'}
        </div>
        <div className="text-[11.5px] text-slate-400 mt-2">
          {balance ? `${balance.entry_count} settled entries` : ''} · computed live from the ledger, never stored
        </div>
      </div>

      <div className="grid grid-cols-2 gap-5">
        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="text-[15px] font-bold mb-4">Ledger Entries</div>
          {entries.length === 0 ? (
            <div className="text-center py-8 text-slate-400 text-sm">No entries posted yet.</div>
          ) : (
            <div className="space-y-0">
              {entries.map((e) => (
                <div key={e.id} className="flex items-center justify-between py-3 border-t border-slate-50 first:border-t-0">
                  <div className="flex items-center gap-3">
                    <div className={`w-8 h-8 rounded-lg flex items-center justify-center text-xs font-bold ${e.direction === 'DEBIT' ? 'bg-danger-bg text-danger' : 'bg-success-bg text-success'}`}>
                      {e.direction === 'DEBIT' ? '↑' : '↓'}
                    </div>
                    <div>
                      <div className="text-[12.5px] font-semibold">{e.description || e.direction}</div>
                      <div className="text-[11px] text-slate-400 font-mono">{formatDateTime(e.posting_date)}</div>
                    </div>
                  </div>
                  <div className={`font-mono font-bold text-[13px] ${e.direction === 'DEBIT' ? 'text-danger' : 'text-success'}`}>
                    {e.direction === 'DEBIT' ? '−' : '+'}{formatNaira(e.amount_kobo)}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="text-[15px] font-bold mb-4">Transactions</div>
          {transactions.length === 0 ? (
            <div className="text-center py-8 text-slate-400 text-sm">No transactions yet.</div>
          ) : (
            <div className="space-y-0">
              {transactions.map((t) => (
                <Link to={`/transactions/${t.id}`} key={t.id} className="flex items-center justify-between py-3 border-t border-slate-50 first:border-t-0 hover:bg-surface -mx-1 px-1 rounded">
                  <div>
                    <div className="text-[12.5px] font-semibold">{t.type}</div>
                    <div className="text-[11px] text-slate-400">{t.narration || t.id.slice(0, 8)}</div>
                  </div>
                  <div className="text-right">
                    <div className="font-mono font-bold text-[13px]">{formatNaira(t.amount_kobo)}</div>
                    <StatusPill status={t.status} />
                  </div>
                </Link>
              ))}
            </div>
          )}
        </div>
      </div>

      <div className="grid grid-cols-2 gap-5 mt-5">
        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="text-[15px] font-bold mb-3">Limits</div>
          <InfoRow label="Balance Floor" value={formatNaira(account.balance_floor)} />
          <InfoRow label="Single Txn Limit" value={account.single_txn_limit ? formatNaira(account.single_txn_limit) : 'No limit'} />
          <InfoRow label="Daily Debit Limit" value={account.daily_debit_limit ? formatNaira(account.daily_debit_limit) : 'No limit'} />
          <InfoRow label="Balance Ceiling" value={account.balance_ceiling ? formatNaira(account.balance_ceiling) : 'No ceiling'} />
        </div>
        <div className="bg-white border border-border rounded-2xl p-5">
          <div className="text-[15px] font-bold mb-3">Details</div>
          <InfoRow label="Account ID" value={account.id} mono />
          <InfoRow label="Product ID" value={account.product_id} mono />
          <InfoRow label="Opened" value={formatDateTime(account.opened_at)} />
        </div>
      </div>
    </DashboardLayout>
  );
}

function InfoRow({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="flex justify-between py-2.5 border-b border-slate-50 last:border-0 text-[12.5px] gap-3">
      <span className="text-slate-500 flex-shrink-0">{label}</span>
      <span className={`font-semibold text-right truncate ${mono ? 'font-mono text-[11px]' : ''}`}>{value}</span>
    </div>
  );
}
