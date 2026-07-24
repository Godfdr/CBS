import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import Breadcrumbs from '../components/ui/Breadcrumbs';
import Card from '../components/ui/Card';
import Button from '../components/ui/Button';
import StatusPill from '../components/ui/StatusPill';
import EmptyState from '../components/ui/EmptyState';
import StepBar, { wizardSteps } from '../components/ui/StepBar';
import FormField, { inputClass } from '../components/ui/FormField';
import { ReviewRow } from '../components/ui/ReviewRow';
import SuccessPanel from '../components/ui/SuccessPanel';
import { IconTransfer, IconTransactions } from '../components/ui/icons';
import * as api from '../lib/api';
import { formatNaira, formatDateTime, generateIdempotencyKey } from '../lib/format';

export default function Transactions() {
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [recentTxns, setRecentTxns] = useState<api.Transaction[]>([]);
  const [showForm, setShowForm] = useState(false);
  const [loading, setLoading] = useState(true);

  async function loadAccounts() {
    const res = await api.listAccounts(100, 0);
    setAccounts(res.data ?? []);
  }

  useEffect(() => {
    loadAccounts().finally(() => setLoading(false));
  }, []);

  return (
    <DashboardLayout>
      <Breadcrumbs items={[{ label: 'Transactions' }]} />
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Transactions</h1>
          <p className="text-sm text-slate-500">Move money between accounts — every posting is atomic and idempotent.</p>
        </div>
        <Button variant="primary" onClick={() => setShowForm(true)}>
          <IconTransfer size={14} /> New Transfer
        </Button>
      </div>

      <Card padding="none" className="overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-50">
          <div className="text-[15px] font-bold">This Session's Transfers</div>
          <div className="text-[11.5px] text-slate-400">Transactions you post below appear here; open an account for its full history.</div>
        </div>
        {loading ? (
          <div className="p-5"><EmptyState title="Loading…" compact /></div>
        ) : recentTxns.length === 0 ? (
          <EmptyState
            icon={<IconTransactions size={18} />}
            title="No transfers posted yet this session"
            description="Use New Transfer to move money between two accounts."
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
                  <th className="px-5 py-3">Reference</th>
                  <th className="px-5 py-3">Type</th>
                  <th className="px-5 py-3 text-right">Amount</th>
                  <th className="px-5 py-3">Status</th>
                  <th className="px-5 py-3">Settled</th>
                </tr>
              </thead>
              <tbody>
                {recentTxns.map((t) => (
                  <tr key={t.id} className="border-t border-slate-50 hover:bg-surface">
                    <td className="px-5 py-3.5">
                      <Link to={`/transactions/${t.id}`} className="font-mono text-[12.5px] text-brand-600 hover:underline">{t.id.slice(0, 8)}</Link>
                    </td>
                    <td className="px-5 py-3.5 text-[13px]">{t.type}</td>
                    <td className="px-5 py-3.5 text-right font-mono font-semibold text-[13px]">{formatNaira(t.amount_kobo)}</td>
                    <td className="px-5 py-3.5"><StatusPill status={t.status} /></td>
                    <td className="px-5 py-3.5 text-[12px] text-slate-400">{t.settled_at ? formatDateTime(t.settled_at) : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {showForm && (
        <TransferWizard
          accounts={accounts}
          onClose={() => setShowForm(false)}
          onCompleted={(txn) => {
            setRecentTxns((prev) => [txn, ...prev]);
            setShowForm(false);
          }}
        />
      )}
    </DashboardLayout>
  );
}

type Step = 'details' | 'review' | 'result';

function TransferWizard({ accounts, onClose, onCompleted }: {
  accounts: api.Account[];
  onClose: () => void;
  onCompleted: (t: api.Transaction) => void;
}) {
  const [step, setStep] = useState<Step>('details');
  const [debitId, setDebitId] = useState('');
  const [creditId, setCreditId] = useState('');
  const [amount, setAmount] = useState('');
  const [narration, setNarration] = useState('');
  const [touched, setTouched] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ transaction_id: string; status: string; amount_naira: number; settled_at: string } | null>(null);

  const debitAccount = accounts.find((a) => a.id === debitId);
  const creditAccount = accounts.find((a) => a.id === creditId);
  const amountValue = parseFloat(amount);

  const errors = {
    debitId: !debitId ? 'Select the sending account' : undefined,
    creditId: !creditId ? 'Select the receiving account' : creditId === debitId ? 'Sender and receiver must differ' : undefined,
    amount: !amount ? 'Enter an amount' : !(amountValue > 0) ? 'Amount must be greater than zero' : undefined,
  };
  const hasErrors = Object.values(errors).some(Boolean);

  function goToReview(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (hasErrors) return;
    setStep('review');
  }

  async function handleConfirm() {
    setSubmitting(true);
    setError(null);
    try {
      const res = await api.transfer(
        {
          debit_account_id: debitId,
          credit_account_id: creditId,
          amount_naira: amountValue,
          narration,
        },
        generateIdempotencyKey('transfer')
      );
      setResult(res);
      setStep('result');
      onCompleted({
        id: res.transaction_id,
        idempotency_key: '',
        type: 'TRANSFER',
        channel: 'DASHBOARD',
        amount_kobo: res.amount_kobo,
        amount_naira: res.amount_naira,
        currency: 'NGN',
        debit_account_id: debitId,
        credit_account_id: creditId,
        status: res.status,
        narration,
        initiated_at: new Date().toISOString(),
        settled_at: res.settled_at,
        version: 3,
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Transfer failed');
      setStep('details');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
      <div className="bg-white rounded-2xl w-full max-w-lg p-6 max-h-[90vh] overflow-y-auto">
        <StepBar
          steps={wizardSteps(['Details', 'Review', 'Result'], step === 'details' ? 0 : step === 'review' ? 1 : 2)}
        />

        {step === 'details' && (
          <form onSubmit={goToReview} className="space-y-3.5 mt-6" noValidate>
            <h2 className="text-lg font-bold mb-1">New Transfer</h2>

            <FormField label="Debit Account (Sender)" required error={touched ? errors.debitId : undefined}>
              <select value={debitId} onChange={(e) => setDebitId(e.target.value)} className={inputClass(touched && !!errors.debitId)}>
                <option value="">Select account…</option>
                {accounts.map((a) => <option key={a.id} value={a.id}>{a.account_number} · {a.account_type}</option>)}
              </select>
            </FormField>

            <FormField label="Credit Account (Receiver)" required error={touched ? errors.creditId : undefined}>
              <select value={creditId} onChange={(e) => setCreditId(e.target.value)} className={inputClass(touched && !!errors.creditId)}>
                <option value="">Select account…</option>
                {accounts.filter((a) => a.id !== debitId).map((a) => <option key={a.id} value={a.id}>{a.account_number} · {a.account_type}</option>)}
              </select>
            </FormField>

            <FormField label="Amount (₦)" required error={touched ? errors.amount : undefined}>
              <input type="number" min="0.01" step="0.01" value={amount} onChange={(e) => setAmount(e.target.value)} className={inputClass(touched && !!errors.amount)} placeholder="0.00" />
            </FormField>

            <FormField label="Narration">
              <input value={narration} onChange={(e) => setNarration(e.target.value)} className={inputClass()} placeholder="Payment for…" />
            </FormField>

            {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2">{error}</div>}

            <div className="flex gap-2 pt-2">
              <Button type="button" variant="secondary" className="flex-1" onClick={onClose}>Cancel</Button>
              <Button type="submit" variant="primary" className="flex-1">Review Transfer</Button>
            </div>
          </form>
        )}

        {step === 'review' && (
          <div className="mt-6">
            <h2 className="text-lg font-bold mb-4">Review &amp; Confirm</h2>
            <div className="bg-surface rounded-xl p-4 mb-4 space-y-2.5">
              <ReviewRow label="From" value={`${debitAccount?.account_number} (${debitAccount?.account_type})`} />
              <ReviewRow label="To" value={`${creditAccount?.account_number} (${creditAccount?.account_type})`} />
              <ReviewRow label="Amount" value={formatNaira(Math.round(amountValue * 100))} bold />
              <ReviewRow label="Narration" value={narration || '—'} />
            </div>
            {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2 mb-3">{error}</div>}
            <div className="flex gap-2">
              <Button variant="secondary" className="flex-1" onClick={() => setStep('details')}>Back</Button>
              <Button variant="primary" className="flex-1" onClick={handleConfirm} disabled={submitting}>
                {submitting ? 'Processing…' : 'Confirm Transfer'}
              </Button>
            </div>
          </div>
        )}

        {step === 'result' && result && (
          <div className="mt-6">
            <SuccessPanel title="Transfer Settled" headline={formatNaira(Math.round(result.amount_naira * 100))} subline={result.transaction_id}>
              <Link to={`/transactions/${result.transaction_id}`} className="block bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold mb-2">
                View Transaction Details
              </Link>
              <Button variant="secondary" className="w-full" onClick={onClose}>Close</Button>
            </SuccessPanel>
          </div>
        )}
      </div>
    </div>
  );
}
