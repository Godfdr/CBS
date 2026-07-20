import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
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
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Transactions</h1>
          <p className="text-sm text-slate-500">Move money between accounts — every posting is atomic and idempotent.</p>
        </div>
        <button
          onClick={() => setShowForm(true)}
          className="bg-brand-600 hover:bg-brand-500 text-white text-sm font-semibold px-4 py-2.5 rounded-lg flex items-center gap-2"
        >
          <IconTransfer /> New Transfer
        </button>
      </div>

      {recentTxns.length > 0 && (
        <div className="bg-white border border-border rounded-2xl overflow-hidden mb-5">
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

      <div className="bg-white border border-border rounded-2xl p-10 text-center">
        <div className="text-slate-400 text-sm mb-2">
          {loading ? 'Loading…' : 'Transactions you create will appear here and in each account\'s history.'}
        </div>
        <div className="text-xs text-slate-300">Open an account's page to see its full transaction history.</div>
      </div>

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
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ transaction_id: string; status: string; amount_naira: number; settled_at: string } | null>(null);

  const debitAccount = accounts.find((a) => a.id === debitId);
  const creditAccount = accounts.find((a) => a.id === creditId);

  function goToReview(e: FormEvent) {
    e.preventDefault();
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
          amount_naira: parseFloat(amount),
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
        <div className="flex items-center gap-0 mb-6">
          <StepDot num={1} label="Details" active={step === 'details'} done={step !== 'details'} />
          <StepLine done={step !== 'details'} />
          <StepDot num={2} label="Review" active={step === 'review'} done={step === 'result'} />
          <StepLine done={step === 'result'} />
          <StepDot num={3} label="Result" active={step === 'result'} done={false} />
        </div>

        {step === 'details' && (
          <form onSubmit={goToReview} className="space-y-3.5">
            <h2 className="text-lg font-bold mb-1">New Transfer</h2>

            <Field label="Debit Account (Sender)">
              <select required value={debitId} onChange={(e) => setDebitId(e.target.value)} className="input">
                <option value="">Select account…</option>
                {accounts.map((a) => <option key={a.id} value={a.id}>{a.account_number} · {a.account_type}</option>)}
              </select>
            </Field>

            <Field label="Credit Account (Receiver)">
              <select required value={creditId} onChange={(e) => setCreditId(e.target.value)} className="input">
                <option value="">Select account…</option>
                {accounts.filter((a) => a.id !== debitId).map((a) => <option key={a.id} value={a.id}>{a.account_number} · {a.account_type}</option>)}
              </select>
            </Field>

            <Field label="Amount (₦)">
              <input required type="number" min="0.01" step="0.01" value={amount} onChange={(e) => setAmount(e.target.value)} className="input" placeholder="0.00" />
            </Field>

            <Field label="Narration">
              <input value={narration} onChange={(e) => setNarration(e.target.value)} className="input" placeholder="Payment for…" />
            </Field>

            {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2">{error}</div>}

            <div className="flex gap-2 pt-2">
              <button type="button" onClick={onClose} className="flex-1 border border-border rounded-lg py-2.5 text-sm font-semibold">Cancel</button>
              <button type="submit" className="flex-1 bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold">Review Transfer</button>
            </div>
          </form>
        )}

        {step === 'review' && (
          <div>
            <h2 className="text-lg font-bold mb-4">Review & Confirm</h2>
            <div className="bg-surface rounded-xl p-4 mb-4 space-y-2.5">
              <ReviewRow label="From" value={`${debitAccount?.account_number} (${debitAccount?.account_type})`} />
              <ReviewRow label="To" value={`${creditAccount?.account_number} (${creditAccount?.account_type})`} />
              <ReviewRow label="Amount" value={`₦${parseFloat(amount || '0').toLocaleString('en-NG', { minimumFractionDigits: 2 })}`} bold />
              <ReviewRow label="Narration" value={narration || '—'} />
            </div>
            {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2 mb-3">{error}</div>}
            <div className="flex gap-2">
              <button onClick={() => setStep('details')} className="flex-1 border border-border rounded-lg py-2.5 text-sm font-semibold">Back</button>
              <button onClick={handleConfirm} disabled={submitting} className="flex-1 bg-brand-600 hover:bg-brand-500 disabled:opacity-60 text-white rounded-lg py-2.5 text-sm font-semibold">
                {submitting ? 'Processing…' : 'Confirm Transfer'}
              </button>
            </div>
          </div>
        )}

        {step === 'result' && result && (
          <div className="text-center py-4">
            <div className="w-14 h-14 rounded-full bg-success-bg text-success flex items-center justify-center mx-auto mb-4">
              <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3"><path d="M20 6L9 17l-5-5"/></svg>
            </div>
            <h2 className="text-lg font-bold mb-1">Transfer Settled</h2>
            <div className="text-2xl font-extrabold font-mono text-brand-600 my-3">
              ₦{result.amount_naira.toLocaleString('en-NG', { minimumFractionDigits: 2 })}
            </div>
            <div className="text-xs text-slate-400 font-mono mb-6">{result.transaction_id}</div>
            <Link
              to={`/transactions/${result.transaction_id}`}
              className="block bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold mb-2"
            >
              View Transaction Details
            </Link>
            <button onClick={onClose} className="w-full border border-border rounded-lg py-2.5 text-sm font-semibold">Close</button>
          </div>
        )}
      </div>
      <style>{`.input { width: 100%; border: 1px solid #e6eaf0; border-radius: 8px; padding: 9px 12px; font-size: 13.5px; background: white; } .input:focus { outline: none; box-shadow: 0 0 0 3px rgba(27,79,216,0.15); border-color: #1B4FD8; }`}</style>
    </div>
  );
}

function StepDot({ num, label, active, done }: { num: number; label: string; active: boolean; done: boolean }) {
  return (
    <div className="flex items-center gap-2">
      <div className={`w-6.5 h-6.5 rounded-full flex items-center justify-center text-[11px] font-bold ${done ? 'bg-success text-white' : active ? 'bg-brand-600 text-white' : 'bg-slate-200 text-slate-400'}`}>
        {done ? '✓' : num}
      </div>
      <span className={`text-[12px] font-semibold ${active ? 'text-navy-950' : 'text-slate-400'}`}>{label}</span>
    </div>
  );
}
function StepLine({ done }: { done: boolean }) {
  return <div className={`flex-1 h-[1.5px] mx-2.5 ${done ? 'bg-success' : 'bg-slate-200'}`} />;
}
function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return <div><label className="block text-[12.5px] font-semibold mb-1.5">{label}</label>{children}</div>;
}
function ReviewRow({ label, value, bold }: { label: string; value: string; bold?: boolean }) {
  return (
    <div className="flex justify-between text-[13px]">
      <span className="text-slate-500">{label}</span>
      <span className={bold ? 'font-bold font-mono' : 'font-medium'}>{value}</span>
    </div>
  );
}
function IconTransfer() { return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M17 1l4 4-4 4M3 11V9a4 4 0 014-4h14M7 23l-4-4 4-4M21 13v2a4 4 0 01-4 4H3"/></svg>; }
