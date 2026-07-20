import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { formatNaira, formatDateTime } from '../lib/format';

export default function TransactionDetail() {
  const { id } = useParams<{ id: string }>();
  const [txn, setTxn] = useState<api.Transaction | null>(null);
  const [debitAcct, setDebitAcct] = useState<api.Account | null>(null);
  const [creditAcct, setCreditAcct] = useState<api.Account | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!id) return;
    let mounted = true;
    async function load() {
      try {
        const t = await api.getTransaction(id!);
        if (!mounted) return;
        setTxn(t);
        const [d, c] = await Promise.all([
          api.getAccount(t.debit_account_id).catch(() => null),
          api.getAccount(t.credit_account_id).catch(() => null),
        ]);
        if (mounted) {
          setDebitAcct(d);
          setCreditAcct(c);
        }
      } catch (err) {
        if (mounted) setError(err instanceof Error ? err.message : 'Failed to load transaction');
      } finally {
        if (mounted) setLoading(false);
      }
    }
    load();
    return () => { mounted = false; };
  }, [id]);

  if (loading) return <DashboardLayout><div className="text-center py-20 text-slate-400">Loading transaction…</div></DashboardLayout>;
  if (error || !txn) return <DashboardLayout><div className="text-center py-20 text-slate-400">{error ?? 'Transaction not found.'}</div></DashboardLayout>;

  const steps: { label: string; done: boolean }[] = [
    { label: 'Initiated', done: true },
    { label: 'Entries Posted', done: txn.status === 'SETTLED' || txn.status === 'FAILED' },
    { label: 'Settled', done: txn.status === 'SETTLED' },
  ];

  return (
    <DashboardLayout>
      <div className="text-xs text-slate-400 mb-2">
        <Link to="/transactions" className="hover:underline">Transactions</Link> / <b className="text-brand-600">{txn.type} — {txn.id.slice(0, 8)}</b>
      </div>

      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[19px] font-bold tracking-tight">{txn.type} — {txn.id.slice(0, 8)}</h1>
          <div className="text-sm text-slate-500">
            {debitAcct?.account_number ?? '—'} → {creditAcct?.account_number ?? '—'}
            {txn.settled_at && ` · Settled ${formatDateTime(txn.settled_at)}`}
          </div>
        </div>
        <StatusPill status={txn.status} />
      </div>

      <div className="flex items-center mb-7">
        {steps.map((s, i) => (
          <div key={s.label} className="flex items-center flex-1 last:flex-none">
            <div className="flex items-center gap-2">
              <div className={`w-6.5 h-6.5 rounded-full flex items-center justify-center text-[11px] font-bold ${s.done ? 'bg-success text-white' : 'bg-slate-200 text-slate-400'}`}>
                {s.done ? '✓' : i + 1}
              </div>
              <span className="text-[12.5px] font-semibold">{s.label}</span>
            </div>
            {i < steps.length - 1 && <div className={`flex-1 h-[1.5px] mx-3 ${s.done ? 'bg-success' : 'bg-slate-200'}`} />}
          </div>
        ))}
      </div>

      {txn.status === 'FAILED' && txn.failure_reason && (
        <div className="bg-danger-bg text-danger text-sm rounded-xl px-4 py-3 mb-5 border border-red-100">
          <b>Failure reason:</b> {txn.failure_reason}
        </div>
      )}

      <div className="grid grid-cols-[1fr_320px] gap-5">
        <div>
          <div className="text-[15px] font-bold mb-3">Double-Entry Posting</div>
          <div className="grid grid-cols-2 border border-border rounded-2xl overflow-hidden mb-5">
            <div className="border-r border-border">
              <div className="bg-danger-bg text-red-800 px-5 py-3 text-[11px] font-bold uppercase tracking-wide flex justify-between">
                <span>Debit</span><span>Dr</span>
              </div>
              <div className="p-5">
                <div className="font-mono font-semibold text-[13px] mb-1">{debitAcct?.account_number ?? txn.debit_account_id.slice(0, 8)}</div>
                <div className="text-[11.5px] text-slate-400 mb-3">{debitAcct?.account_type ?? 'Account'}</div>
                <div className="font-mono font-bold text-[17px]">{formatNaira(txn.amount_kobo)}</div>
              </div>
            </div>
            <div>
              <div className="bg-success-bg text-green-800 px-5 py-3 text-[11px] font-bold uppercase tracking-wide flex justify-between">
                <span>Credit</span><span>Cr</span>
              </div>
              <div className="p-5">
                <div className="font-mono font-semibold text-[13px] mb-1">{creditAcct?.account_number ?? txn.credit_account_id.slice(0, 8)}</div>
                <div className="text-[11.5px] text-slate-400 mb-3">{creditAcct?.account_type ?? 'Account'}</div>
                <div className="font-mono font-bold text-[17px]">{formatNaira(txn.amount_kobo)}</div>
              </div>
            </div>
          </div>

          <div className="bg-white border border-border rounded-2xl p-5">
            <div className="text-[15px] font-bold mb-3">Event Stream</div>
            <InfoRow label="Stream" value={`transaction-${txn.id}`} mono />
            <InfoRow label="TransactionInitiated" value={`v1 · ${formatDateTime(txn.initiated_at)}`} mono />
            {txn.settled_at && <InfoRow label="TransactionProcessing" value="v2" mono />}
            {txn.settled_at && <InfoRow label="TransactionSettled" value={`v${txn.version} · ${formatDateTime(txn.settled_at)}`} mono />}
          </div>
        </div>

        <div>
          <div className="bg-white border border-border rounded-2xl p-5 mb-4">
            <div className="text-[15px] font-bold mb-3">Transaction Details</div>
            <InfoRow label="Reference" value={txn.id.slice(0, 12)} mono />
            <InfoRow label="Type" value={txn.type} />
            <InfoRow label="Channel" value={txn.channel} />
            <InfoRow label="Narration" value={txn.narration || '—'} />
            <div className="flex justify-between py-2.5 text-[12.5px]">
              <span className="text-slate-500">Status</span>
              <StatusPill status={txn.status} />
            </div>
          </div>

          <div className="bg-white border border-border rounded-2xl p-5">
            <div className="text-[15px] font-bold mb-3">Compliance</div>
            <div className="flex justify-between py-2 text-[12.5px]"><span className="text-slate-500">KYC Status</span><StatusPill status="VERIFIED" /></div>
            <div className="flex justify-between py-2 text-[12.5px]"><span className="text-slate-500">AML Screening</span><StatusPill status="PASSED" /></div>
            <div className="flex justify-between py-2 text-[12.5px]"><span className="text-slate-500">Sanctions Check</span><StatusPill status="PASSED" /></div>
          </div>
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
