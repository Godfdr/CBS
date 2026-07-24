import { useEffect, useState } from 'react';
import DashboardLayout from '../components/layout/DashboardLayout';
import Breadcrumbs from '../components/ui/Breadcrumbs';
import Card from '../components/ui/Card';
import Button from '../components/ui/Button';
import StatusPill from '../components/ui/StatusPill';
import EmptyState from '../components/ui/EmptyState';
import { SkeletonTableRows } from '../components/ui/SkeletonRows';
import { useToast } from '../components/ui/Toast';
import { IconApprovals, IconCheck, IconX } from '../components/ui/icons';
import * as api from '../lib/api';
import { formatNaira, formatDateTime } from '../lib/format';

export const TXN_TYPE_LABELS: Record<string, string> = {
  TRANSFER: 'Internal Transfer',
  DEPOSIT: 'Deposit',
  WITHDRAWAL: 'Withdrawal',
  SEND_PAYMENT: 'Interbank Payment',
  RECEIVE_PAYMENT: 'Incoming Payment',
};

// GET /api/v1/approvals is a queue, not a history endpoint — it only ever
// returns PENDING rows (see CBS Phase 2 internal/approvals/repository.go,
// `WHERE status = 'PENDING'`). So this page shows the live queue, plus a
// session-local "just decided" list built from each decision's response —
// it is not a substitute for a real audit/history view.
export default function Approvals() {
  const [pending, setPending] = useState<api.PendingApproval[]>([]);
  const [decided, setDecided] = useState<api.PendingApproval[]>([]);
  const [loading, setLoading] = useState(true);
  const [target, setTarget] = useState<{ approval: api.PendingApproval; action: 'approve' | 'reject' } | null>(null);
  const { notify } = useToast();

  async function load() {
    setLoading(true);
    try {
      const res = await api.listApprovals(100, 0);
      setPending(res.data ?? []);
    } catch (err) {
      notify('error', err instanceof Error ? err.message : 'Failed to load approvals');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(); }, []);

  function handleDecided(updated: api.PendingApproval) {
    setPending((prev) => prev.filter((p) => p.id !== updated.id));
    setDecided((prev) => [updated, ...prev.filter((d) => d.id !== updated.id)].slice(0, 10));
    setTarget(null);
  }

  return (
    <DashboardLayout>
      <Breadcrumbs items={[{ label: 'Approvals' }]} />
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Approvals</h1>
          <p className="text-sm text-slate-500">Maker-checker queue — requests that exceeded the initiator's solo approval ceiling.</p>
        </div>
      </div>

      <Card padding="none" className="overflow-hidden mb-6">
        <div className="px-5 py-4 border-b border-slate-50 flex items-center justify-between">
          <div className="text-[15px] font-bold">Pending Queue</div>
          {!loading && pending.length > 0 && (
            <span className="text-[11px] font-bold px-2.5 py-1 rounded-full bg-warning-bg text-warning uppercase tracking-wide">
              {pending.length} awaiting decision
            </span>
          )}
        </div>
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
                <th className="px-5 py-3">Type</th>
                <th className="px-5 py-3 text-right">Amount</th>
                <th className="px-5 py-3">Initiated By</th>
                <th className="px-5 py-3">Control</th>
                <th className="px-5 py-3">Requested</th>
                <th className="px-5 py-3 text-right">Actions</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <SkeletonTableRows colCount={6} rows={4} />
              ) : pending.length === 0 ? (
                <tr>
                  <td colSpan={6}>
                    <EmptyState
                      icon={<IconApprovals size={20} />}
                      title="No pending approvals"
                      description="Requests that exceed a solo approval ceiling will queue up here."
                    />
                  </td>
                </tr>
              ) : (
                pending.map((a) => (
                  <tr key={a.id} className="border-t border-slate-50 hover:bg-surface bg-warning-bg/30">
                    <td className="px-5 py-3.5 text-[13px] font-medium">
                      {TXN_TYPE_LABELS[a.transaction_type] ?? a.transaction_type}
                      {a.narration && <div className="text-[11px] text-slate-400 font-normal">{a.narration}</div>}
                    </td>
                    <td className="px-5 py-3.5 text-right font-mono font-semibold text-[13px]">{formatNaira(a.amount_kobo)}</td>
                    <td className="px-5 py-3.5 text-[12.5px] text-slate-600 capitalize">{a.initiator_role.replace(/_/g, ' ')}</td>
                    <td className="px-5 py-3.5 text-[12px] text-slate-500">
                      {a.required_approvals === 2 ? 'Dual control · 2 signoffs' : 'Single approval'}
                    </td>
                    <td className="px-5 py-3.5 text-[12px] text-slate-400">{formatDateTime(a.created_at)}</td>
                    <td className="px-5 py-3.5 text-right">
                      <div className="flex justify-end gap-2">
                        <Button size="sm" variant="danger" onClick={() => setTarget({ approval: a, action: 'reject' })}>
                          <IconX size={13} /> Reject
                        </Button>
                        <Button size="sm" variant="primary" onClick={() => setTarget({ approval: a, action: 'approve' })}>
                          <IconCheck size={13} /> Approve
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </Card>

      {decided.length > 0 && (
        <Card padding="none" className="overflow-hidden">
          <div className="px-5 py-4 border-b border-slate-50">
            <div className="text-[15px] font-bold">Decided This Session</div>
            <div className="text-[11.5px] text-slate-400">Requests you just approved or rejected — not a full audit history.</div>
          </div>
          <div>
            {decided.map((a) => (
              <div key={a.id} className="flex items-center justify-between px-5 py-3 border-t border-slate-50 first:border-t-0">
                <div>
                  <div className="text-[12.5px] font-semibold">{TXN_TYPE_LABELS[a.transaction_type] ?? a.transaction_type}</div>
                  <div className="text-[11px] text-slate-400">{a.decided_at ? formatDateTime(a.decided_at) : ''}</div>
                </div>
                <div className="flex items-center gap-3">
                  <span className="font-mono text-[13px] font-semibold">{formatNaira(a.amount_kobo)}</span>
                  <StatusPill status={a.status} />
                </div>
              </div>
            ))}
          </div>
        </Card>
      )}

      {target && (
        <DecisionDialog
          approval={target.approval}
          action={target.action}
          onClose={() => setTarget(null)}
          onDecided={handleDecided}
        />
      )}
    </DashboardLayout>
  );
}

function DecisionDialog({ approval, action, onClose, onDecided }: {
  approval: api.PendingApproval;
  action: 'approve' | 'reject';
  onClose: () => void;
  onDecided: (updated: api.PendingApproval) => void;
}) {
  const [comment, setComment] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { notify } = useToast();
  const isApprove = action === 'approve';

  async function handleConfirm() {
    setSubmitting(true);
    setError(null);
    try {
      const updated = isApprove
        ? await api.approveRequest(approval.id, comment)
        : await api.rejectRequest(approval.id, comment);
      notify(
        'success',
        isApprove
          ? `${TXN_TYPE_LABELS[approval.transaction_type] ?? approval.transaction_type} approved — ${formatNaira(approval.amount_kobo)}`
          : `Request rejected — ${formatNaira(approval.amount_kobo)}`
      );
      onDecided(updated);
    } catch (err) {
      const message = err instanceof Error ? err.message : `Failed to ${action} request`;
      setError(message);
      notify('error', message);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
      <div className="bg-white rounded-2xl w-full max-w-md p-6">
        <div className={`w-12 h-12 rounded-full flex items-center justify-center mb-4 ${isApprove ? 'bg-success-bg text-success' : 'bg-danger-bg text-danger'}`}>
          {isApprove ? <IconCheck size={22} /> : <IconX size={22} />}
        </div>
        <h2 className="text-lg font-bold mb-1">{isApprove ? 'Approve request?' : 'Reject request?'}</h2>
        <p className="text-sm text-slate-500 mb-4">
          {TXN_TYPE_LABELS[approval.transaction_type] ?? approval.transaction_type} of{' '}
          <span className="font-semibold font-mono text-navy-950">{formatNaira(approval.amount_kobo)}</span>
          {approval.required_approvals === 2 && ' · requires a second signoff'}
        </p>

        <label className="block text-[12.5px] font-semibold mb-1.5">Comment (optional)</label>
        <textarea
          value={comment}
          onChange={(e) => setComment(e.target.value)}
          rows={2}
          className="w-full border border-border rounded-lg px-3 py-2.5 text-[13.5px] mb-4 focus:outline-none focus:ring-2 focus:ring-brand-500/30 focus:border-brand-500"
          placeholder={isApprove ? 'Add a note for the audit trail…' : 'Reason for rejection…'}
        />

        {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2 mb-4">{error}</div>}

        <div className="flex gap-2">
          <Button variant="secondary" className="flex-1" onClick={onClose} disabled={submitting}>Cancel</Button>
          <Button variant={isApprove ? 'primary' : 'danger'} className="flex-1" onClick={handleConfirm} disabled={submitting}>
            {submitting ? 'Submitting…' : isApprove ? 'Approve' : 'Reject'}
          </Button>
        </div>
      </div>
    </div>
  );
}
