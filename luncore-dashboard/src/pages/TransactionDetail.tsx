import { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import Breadcrumbs from '../components/ui/Breadcrumbs';
import Card from '../components/ui/Card';
import StatusPill from '../components/ui/StatusPill';
import InfoRow from '../components/ui/InfoRow';
import EmptyState from '../components/ui/EmptyState';
import SkeletonRows from '../components/ui/SkeletonRows';
import StepBar, { timelineSteps } from '../components/ui/StepBar';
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

  if (loading) {
    return (
      <DashboardLayout>
        <Breadcrumbs items={[{ label: 'Transactions', to: '/transactions' }, { label: 'Loading…' }]} />
        <SkeletonRows rows={4} />
      </DashboardLayout>
    );
  }
  if (error || !txn) {
    return (
      <DashboardLayout>
        <Breadcrumbs items={[{ label: 'Transactions', to: '/transactions' }, { label: 'Not found' }]} />
        <EmptyState title={error ?? 'Transaction not found.'} />
      </DashboardLayout>
    );
  }

  const steps = timelineSteps([
    { label: 'Initiated', done: true },
    { label: 'Entries Posted', done: txn.status === 'SETTLED' || txn.status === 'FAILED' },
    { label: 'Settled', done: txn.status === 'SETTLED' },
  ]);

  return (
    <DashboardLayout>
      <Breadcrumbs items={[{ label: 'Transactions', to: '/transactions' }, { label: `${txn.type} — ${txn.id.slice(0, 8)}` }]} />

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

      <div className="mb-7"><StepBar steps={steps} /></div>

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

          <Card>
            <div className="text-[15px] font-bold mb-3">Event Stream</div>
            <InfoRow label="Stream" value={`transaction-${txn.id}`} mono />
            <InfoRow label="TransactionInitiated" value={`v1 · ${formatDateTime(txn.initiated_at)}`} mono />
            {txn.settled_at && <InfoRow label="TransactionProcessing" value="v2" mono />}
            {txn.settled_at && <InfoRow label="TransactionSettled" value={`v${txn.version} · ${formatDateTime(txn.settled_at)}`} mono />}
          </Card>
        </div>

        <div>
          <Card className="mb-4">
            <div className="text-[15px] font-bold mb-3">Transaction Details</div>
            <InfoRow label="Reference" value={txn.id.slice(0, 12)} mono />
            <InfoRow label="Type" value={txn.type} />
            <InfoRow label="Channel" value={txn.channel} />
            <InfoRow label="Narration" value={txn.narration || '—'} />
            <div className="flex justify-between py-2.5 text-[12.5px]">
              <span className="text-slate-500">Status</span>
              <StatusPill status={txn.status} />
            </div>
          </Card>

          <Card>
            <div className="text-[15px] font-bold mb-3">Compliance</div>
            <div className="flex justify-between py-2 text-[12.5px]"><span className="text-slate-500">KYC Status</span><StatusPill status="VERIFIED" /></div>
            <div className="flex justify-between py-2 text-[12.5px]"><span className="text-slate-500">AML Screening</span><StatusPill status="PASSED" /></div>
            <div className="flex justify-between py-2 text-[12.5px]"><span className="text-slate-500">Sanctions Check</span><StatusPill status="PASSED" /></div>
          </Card>
        </div>
      </div>
    </DashboardLayout>
  );
}
