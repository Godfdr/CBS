import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { formatNaira, generateIdempotencyKey } from '../lib/format';

const NIGERIAN_BANKS = [
  { code: '000033', name: 'First Bank of Nigeria' },
  { code: '000017', name: 'Zenith Bank' },
  { code: '000019', name: 'United Bank for Africa' },
  { code: '000013', name: 'GTBank' },
  { code: '000014', name: 'Access Bank Nigeria' },
  { code: '000007', name: 'Fidelity Bank' },
];

export default function Payments() {
  const [payments, setPayments] = useState<api.Payment[]>([]);
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [loading, setLoading] = useState(true);
  const [showForm, setShowForm] = useState(false);

  async function load() {
    setLoading(true);
    try {
      const [payRes, acctRes] = await Promise.all([api.listPayments(), api.listAccounts(100, 0)]);
      setPayments(payRes.data ?? []);
      setAccounts(acctRes.data ?? []);
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(); }, []);

  return (
    <DashboardLayout>
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Payments</h1>
          <p className="text-sm text-slate-500">Interbank transfers via simulated NIP rail — nostro/vostro settlement.</p>
        </div>
        <button onClick={() => setShowForm(true)} className="bg-brand-600 hover:bg-brand-500 text-white text-sm font-semibold px-4 py-2.5 rounded-lg flex items-center gap-2">
          <IconSend /> Send Payment
        </button>
      </div>

      <div className="bg-white border border-border rounded-2xl overflow-hidden">
        <table className="w-full">
          <thead>
            <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
              <th className="px-5 py-3">Reference</th>
              <th className="px-5 py-3">Direction</th>
              <th className="px-5 py-3">Counterparty</th>
              <th className="px-5 py-3 text-right">Amount</th>
              <th className="px-5 py-3">Settlement Ref</th>
              <th className="px-5 py-3">Status</th>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr><td colSpan={6} className="text-center py-10 text-slate-400 text-sm">Loading payments…</td></tr>
            ) : payments.length === 0 ? (
              <tr><td colSpan={6} className="text-center py-10 text-slate-400 text-sm">No payments yet — send one to see it here.</td></tr>
            ) : (
              payments.map((p) => (
                <tr key={p.id} className="border-t border-slate-50 hover:bg-surface">
                  <td className="px-5 py-3.5">
                    <Link to={`/payments/${p.id}`} className="font-mono text-[12.5px] text-brand-600 hover:underline">{p.payment_reference}</Link>
                  </td>
                  <td className="px-5 py-3.5">
                    <span className={`inline-flex items-center gap-1 text-[11.5px] font-bold ${p.direction === 'OUTBOUND' ? 'text-danger' : 'text-success'}`}>
                      {p.direction === 'OUTBOUND' ? '↑' : '↓'} {p.direction}
                    </span>
                  </td>
                  <td className="px-5 py-3.5 text-[13px] text-slate-600">{p.counterparty_bank_name}</td>
                  <td className="px-5 py-3.5 text-right font-mono font-semibold text-[13px]">{formatNaira(p.amount_kobo)}</td>
                  <td className="px-5 py-3.5 font-mono text-[11.5px] text-slate-500">{p.settlement_reference ?? '—'}</td>
                  <td className="px-5 py-3.5"><StatusPill status={p.status} /></td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {showForm && (
        <SendPaymentModal
          accounts={accounts}
          onClose={() => setShowForm(false)}
          onSent={() => { setShowForm(false); load(); }}
        />
      )}
    </DashboardLayout>
  );
}

function SendPaymentModal({ accounts, onClose, onSent }: { accounts: api.Account[]; onClose: () => void; onSent: () => void }) {
  const [customerAccountId, setCustomerAccountId] = useState('');
  const [amount, setAmount] = useState('');
  const [bankCode, setBankCode] = useState(NIGERIAN_BANKS[0].code);
  const [counterpartyAcct, setCounterpartyAcct] = useState('');
  const [counterpartyName, setCounterpartyName] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ settlement_reference: string; amount_naira: number } | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      const bank = NIGERIAN_BANKS.find((b) => b.code === bankCode)!;
      const res = await api.sendPayment(
        {
          customer_account_id: customerAccountId,
          amount_naira: parseFloat(amount),
          counterparty_account_number: counterpartyAcct,
          counterparty_bank_code: bank.code,
          counterparty_bank_name: bank.name,
          counterparty_name: counterpartyName,
        },
        generateIdempotencyKey('payment')
      );
      setResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Payment failed');
    } finally {
      setSubmitting(false);
    }
  }

  if (result) {
    return (
      <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
        <div className="bg-white rounded-2xl w-full max-w-md p-6 text-center">
          <div className="w-14 h-14 rounded-full bg-success-bg text-success flex items-center justify-center mx-auto mb-4">
            <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3"><path d="M20 6L9 17l-5-5"/></svg>
          </div>
          <h2 className="text-lg font-bold mb-1">Payment Settled</h2>
          <div className="text-2xl font-extrabold font-mono text-brand-600 my-3">
            ₦{result.amount_naira.toLocaleString('en-NG', { minimumFractionDigits: 2 })}
          </div>
          <div className="text-xs text-slate-400 font-mono mb-6">{result.settlement_reference}</div>
          <button onClick={onSent} className="w-full bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold">Done</button>
        </div>
      </div>
    );
  }

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
      <div className="bg-white rounded-2xl w-full max-w-md p-6">
        <h2 className="text-lg font-bold mb-4">Send Interbank Payment</h2>
        <form onSubmit={handleSubmit} className="space-y-3.5">
          <Field label="From Account">
            <select required value={customerAccountId} onChange={(e) => setCustomerAccountId(e.target.value)} className="input">
              <option value="">Select account…</option>
              {accounts.map((a) => <option key={a.id} value={a.id}>{a.account_number} · {a.account_type}</option>)}
            </select>
          </Field>
          <Field label="Amount (₦)">
            <input required type="number" min="0.01" step="0.01" value={amount} onChange={(e) => setAmount(e.target.value)} className="input" placeholder="0.00" />
          </Field>
          <Field label="Receiving Bank">
            <select value={bankCode} onChange={(e) => setBankCode(e.target.value)} className="input">
              {NIGERIAN_BANKS.map((b) => <option key={b.code} value={b.code}>{b.name}</option>)}
            </select>
          </Field>
          <Field label="Receiving Account Number">
            <input required value={counterpartyAcct} onChange={(e) => setCounterpartyAcct(e.target.value)} className="input" placeholder="0123456789" maxLength={10} />
          </Field>
          <Field label="Receiving Account Name">
            <input value={counterpartyName} onChange={(e) => setCounterpartyName(e.target.value)} className="input" placeholder="Beneficiary name" />
          </Field>

          {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2">{error}</div>}

          <div className="flex gap-2 pt-2">
            <button type="button" onClick={onClose} className="flex-1 border border-border rounded-lg py-2.5 text-sm font-semibold">Cancel</button>
            <button type="submit" disabled={submitting} className="flex-1 bg-brand-600 hover:bg-brand-500 disabled:opacity-60 text-white rounded-lg py-2.5 text-sm font-semibold">
              {submitting ? 'Sending…' : 'Send Payment'}
            </button>
          </div>
        </form>
      </div>
      <style>{`.input { width: 100%; border: 1px solid #e6eaf0; border-radius: 8px; padding: 9px 12px; font-size: 13.5px; } .input:focus { outline: none; box-shadow: 0 0 0 3px rgba(27,79,216,0.15); border-color: #1B4FD8; }`}</style>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return <div><label className="block text-[12.5px] font-semibold mb-1.5">{label}</label>{children}</div>;
}
function IconSend() { return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M22 2L11 13M22 2l-7 20-4-9-9-4 20-7z"/></svg>; }
