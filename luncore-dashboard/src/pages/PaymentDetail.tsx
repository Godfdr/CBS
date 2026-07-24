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

  if (loading) {
    return (
      <DashboardLayout>
        <Breadcrumbs items={[{ label: 'Payments', to: '/payments' }, { label: 'Loading…' }]} />
        <SkeletonRows rows={4} />
      </DashboardLayout>
    );
  }
  if (error || !payment) {
    return (
      <DashboardLayout>
        <Breadcrumbs items={[{ label: 'Payments', to: '/payments' }, { label: 'Not found' }]} />
        <EmptyState title={error ?? 'Payment not found.'} />
      </DashboardLayout>
    );
  }

  const steps = timelineSteps([
    { label: 'Instructed', done: true },
    { label: 'Processing', done: payment.status === 'SETTLED' || payment.status === 'FAILED' || !!payment.processing_at },
    { label: 'Settled', done: payment.status === 'SETTLED' },
  ]);

  return (
    <DashboardLayout>
      <Breadcrumbs items={[{ label: 'Payments', to: '/payments' }, { label: payment.payment_reference, mono: true }]} />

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

      <div className="mb-7"><StepBar steps={steps} /></div>

      {payment.status === 'FAILED' && payment.failure_reason && (
        <div className="bg-danger-bg text-danger text-sm rounded-xl px-4 py-3 mb-5 border border-red-100">
          <b>Failure reason:</b> {payment.failure_reason}
        </div>
      )}

      <div className="grid grid-cols-[1fr_320px] gap-5">
        <div>
          <Card className="text-center mb-5">
            <div className="text-xs text-slate-500 mb-2">Amount</div>
            <div className="text-[36px] font-extrabold font-mono tracking-tight text-brand-600">{formatNaira(payment.amount_kobo)}</div>
            {payment.settlement_reference && (
              <div className="text-[11.5px] text-slate-400 font-mono mt-2">{payment.settlement_reference}</div>
            )}
          </Card>

          <Card>
            <div className="text-[15px] font-bold mb-3">Counterparty</div>
            <InfoRow label="Bank" value={payment.counterparty_bank_name} />
            <InfoRow label="Bank Code" value={payment.counterparty_bank_code} mono />
            <InfoRow label="Account Number" value={payment.counterparty_account_number} mono />
            {payment.counterparty_name && <InfoRow label="Account Name" value={payment.counterparty_name} />}
          </Card>
        </div>

        <div>
          <Card className="mb-4">
            <div className="text-[15px] font-bold mb-3">Payment Details</div>
            <InfoRow label="Reference" value={payment.payment_reference} mono />
            <InfoRow label="Direction" value={payment.direction} />
            <InfoRow label="Rail" value={payment.rail_type} />
            <InfoRow label="Currency" value={payment.currency} />
            <div className="flex justify-between py-2.5 text-[12.5px]">
              <span className="text-slate-500">Status</span>
              <StatusPill status={payment.status} />
            </div>
          </Card>

          <Card>
            <div className="text-[15px] font-bold mb-3">Timeline</div>
            <InfoRow label="Instructed" value={formatDateTime(payment.instructed_at)} />
            {payment.processing_at && <InfoRow label="Processing" value={formatDateTime(payment.processing_at)} />}
            {payment.settled_at && <InfoRow label="Settled" value={formatDateTime(payment.settled_at)} />}
            {payment.failed_at && <InfoRow label="Failed" value={formatDateTime(payment.failed_at)} />}
          </Card>
        </div>
      </div>
    </DashboardLayout>
  );
}
