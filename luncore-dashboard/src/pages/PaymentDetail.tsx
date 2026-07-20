import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { formatNaira, formatDateTime } from '../lib/format';

export default function PaymentDetail() {
  const { id } = useParams<{ id: string }>();
  const [payment, setPayment] = useState<api.Payment | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!id) return;
    let mounted = true;
    async function load() {
      try {
        const p = await api.getPayment(id!);
        if (mounted) setPayment(p);
      } catch (err) {
        if (mounted) setError(err instanceof Error ? err.message : 'Failed to load payment');
      } finally {
        if (mounted) setLoading(false);
      }
    }
    load();
    return () => { mounted = false; };
  }, [id]);

  if (loading) return <DashboardLayout><div className="text-center py-20 text-slate-400">Loading payment…</div></DashboardLayout>;
  if (error || !payment) return <DashboardLayout><div className="text-center py-20 text-slate-400">{error ?? 'Payment not found.'}</div></DashboardLayout>;

  const steps: { label: string; done: boolean }[] = [
    { label: 'Instructed', done: true },
    { label: 'Processing', done: payment.status === 'SETTLED' || payment.status === 'FAILED' || !!payment.processing_at },
    { label: 'Settled', done: payment.status === 'SETTLED' },
  ];

  return (
    <DashboardLayout>
      <div className="text-xs text-slate-400 mb-2">
        <Link to="/payments" className="hover:underline">Payments</Link> / <b className="text-brand-600 font-mono">{payment.payment_reference}</b>
      </div>

      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[19px] font-bold tracking-tight font-mono">{payment.payment_reference}</h1>
          <div className="text-sm text-slate-500">
            {payment.direction === 'OUTBOUND' ? 'Outbound to' : 'Inbound from'} {payment.counterparty_bank_name}
            {payment.settled_at && ` · Settled ${formatDateTime(payment.settled_at)}`}
          </div>
        </div>
        <StatusPill status={payment.status} />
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

      {payment.status === 'FAILED' && payment.failure_reason && (
        <div className="bg-danger-bg text-danger text-sm rounded-xl px-4 py-3 mb-5 border border-red-100">
          <b>Failure reason:</b> {payment.failure_reason}
        </div>
      )}

      <div className="grid grid-cols-[1fr_320px] gap-5">
        <div>
          <div className="bg-white border border-border rounded-2xl p-6 text-center mb-5">
            <div className="text-xs text-slate-500 mb-2">Amount</div>
            <div className="text-[36px] font-extrabold font-mono tracking-tight text-brand-600">{formatNaira(payment.amount_kobo)}</div>
            {payment.settlement_reference && (
              <div className="text-[11.5px] text-slate-400 font-mono mt-2">{payment.settlement_reference}</div>
            )}
          </div>

          <div className="bg-white border border-border rounded-2xl p-5">
            <div className="text-[15px] font-bold mb-3">Counterparty</div>
            <InfoRow label="Bank" value={payment.counterparty_bank_name} />
            <InfoRow label="Bank Code" value={payment.counterparty_bank_code} mono />
            <InfoRow label="Account Number" value={payment.counterparty_account_number} mono />
            {payment.counterparty_name && <InfoRow label="Account Name" value={payment.counterparty_name} />}
          </div>
        </div>

        <div>
          <div className="bg-white border border-border rounded-2xl p-5 mb-4">
            <div className="text-[15px] font-bold mb-3">Payment Details</div>
            <InfoRow label="Reference" value={payment.payment_reference} mono />
            <InfoRow label="Direction" value={payment.direction} />
            <InfoRow label="Rail" value={payment.rail_type} />
            <InfoRow label="Currency" value={payment.currency} />
            <div className="flex justify-between py-2.5 text-[12.5px]">
              <span className="text-slate-500">Status</span>
              <StatusPill status={payment.status} />
            </div>
          </div>

          <div className="bg-white border border-border rounded-2xl p-5">
            <div className="text-[15px] font-bold mb-3">Timeline</div>
            <InfoRow label="Instructed" value={formatDateTime(payment.instructed_at)} />
            {payment.processing_at && <InfoRow label="Processing" value={formatDateTime(payment.processing_at)} />}
            {payment.settled_at && <InfoRow label="Settled" value={formatDateTime(payment.settled_at)} />}
            {payment.failed_at && <InfoRow label="Failed" value={formatDateTime(payment.failed_at)} />}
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
