import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import Breadcrumbs from '../components/ui/Breadcrumbs';
import Card from '../components/ui/Card';
import Button from '../components/ui/Button';
import StatusPill from '../components/ui/StatusPill';
import EmptyState from '../components/ui/EmptyState';
import { SkeletonTableRows } from '../components/ui/SkeletonRows';
import SearchInput from '../components/ui/SearchInput';
import SortableHeader, { type SortDir } from '../components/ui/SortableHeader';
import FormField, { inputClass } from '../components/ui/FormField';
import SuccessPanel from '../components/ui/SuccessPanel';
import { IconSend, IconPayments } from '../components/ui/icons';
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

const DIRECTION_OPTIONS = ['All', 'OUTBOUND', 'INBOUND'];

export default function Payments() {
  const [payments, setPayments] = useState<api.Payment[]>([]);
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [loading, setLoading] = useState(true);
  const [showForm, setShowForm] = useState(false);
  const [search, setSearch] = useState('');
  const [direction, setDirection] = useState('All');
  const [sortKey, setSortKey] = useState<'amount' | null>(null);
  const [sortDir, setSortDir] = useState<SortDir>('desc');

  async function load() {
    setLoading(true);
    try {
      const [payRes, acctRes] = await Promise.all([
        api.listPayments(direction === 'All' ? undefined : direction),
        api.listAccounts(100, 0),
      ]);
      setPayments(payRes.data ?? []);
      setAccounts(acctRes.data ?? []);
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [direction]);

  const visible = useMemo(() => {
    let filtered = payments;
    if (search.trim()) {
      const q = search.trim().toLowerCase();
      filtered = filtered.filter((p) =>
        p.payment_reference.toLowerCase().includes(q) ||
        p.counterparty_bank_name.toLowerCase().includes(q) ||
        (p.counterparty_name ?? '').toLowerCase().includes(q)
      );
    }
    if (sortKey === 'amount') {
      filtered = [...filtered].sort((a, b) => (sortDir === 'asc' ? a.amount_kobo - b.amount_kobo : b.amount_kobo - a.amount_kobo));
    }
    return filtered;
  }, [payments, search, sortKey, sortDir]);

  function handleSort(key: 'amount') {
    if (sortKey === key) setSortDir((d) => (d === 'asc' ? 'desc' : 'asc'));
    else { setSortKey(key); setSortDir('desc'); }
  }

  return (
    <DashboardLayout>
      <Breadcrumbs items={[{ label: 'Payments' }]} />
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Payments</h1>
          <p className="text-sm text-slate-500">Interbank transfers via simulated NIP rail — nostro/vostro settlement.</p>
        </div>
        <Button variant="primary" onClick={() => setShowForm(true)}>
          <IconSend size={14} /> Send Payment
        </Button>
      </div>

      <div className="flex items-center gap-3 mb-4">
        <SearchInput value={search} onChange={setSearch} placeholder="Search by reference or counterparty…" />
        <select value={direction} onChange={(e) => setDirection(e.target.value)} className={`${inputClass()} max-w-[160px]`}>
          {DIRECTION_OPTIONS.map((d) => <option key={d} value={d}>{d === 'All' ? 'All directions' : d}</option>)}
        </select>
      </div>

      <Card padding="none" className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
                <th className="px-5 py-3">Reference</th>
                <th className="px-5 py-3">Direction</th>
                <th className="px-5 py-3">Counterparty</th>
                <SortableHeader label="Amount" sortKey="amount" activeKey={sortKey} dir={sortDir} onSort={handleSort} align="right" />
                <th className="px-5 py-3">Settlement Ref</th>
                <th className="px-5 py-3">Status</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <SkeletonTableRows colCount={6} />
              ) : visible.length === 0 ? (
                <tr>
                  <td colSpan={6}>
                    <EmptyState
                      icon={<IconPayments size={18} />}
                      title={payments.length === 0 ? 'No payments yet' : 'No payments match your filters'}
                      description={payments.length === 0 ? 'Send one to see it here.' : 'Try a different search term or direction.'}
                    />
                  </td>
                </tr>
              ) : (
                visible.map((p) => (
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
      </Card>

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
  const [touched, setTouched] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ settlement_reference: string; amount_naira: number } | null>(null);

  const amountValue = parseFloat(amount);
  const errors = {
    customerAccountId: !customerAccountId ? 'Select the account to debit' : undefined,
    amount: !amount ? 'Enter an amount' : !(amountValue > 0) ? 'Amount must be greater than zero' : undefined,
    counterpartyAcct: !counterpartyAcct ? 'Enter the receiving account number' : counterpartyAcct.length !== 10 ? 'Nigerian account numbers are 10 digits' : undefined,
  };
  const hasErrors = Object.values(errors).some(Boolean);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (hasErrors) return;
    setSubmitting(true);
    setError(null);
    try {
      const bank = NIGERIAN_BANKS.find((b) => b.code === bankCode)!;
      const res = await api.sendPayment(
        {
          customer_account_id: customerAccountId,
          amount_naira: amountValue,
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
        <div className="bg-white rounded-2xl w-full max-w-md p-6">
          <SuccessPanel title="Payment Settled" headline={formatNaira(Math.round(result.amount_naira * 100))} subline={result.settlement_reference}>
            <Button variant="primary" className="w-full" onClick={onSent}>Done</Button>
          </SuccessPanel>
        </div>
      </div>
    );
  }

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
      <div className="bg-white rounded-2xl w-full max-w-md p-6">
        <h2 className="text-lg font-bold mb-4">Send Interbank Payment</h2>
        <form onSubmit={handleSubmit} className="space-y-3.5" noValidate>
          <FormField label="From Account" required error={touched ? errors.customerAccountId : undefined}>
            <select value={customerAccountId} onChange={(e) => setCustomerAccountId(e.target.value)} className={inputClass(touched && !!errors.customerAccountId)}>
              <option value="">Select account…</option>
              {accounts.map((a) => <option key={a.id} value={a.id}>{a.account_number} · {a.account_type}</option>)}
            </select>
          </FormField>
          <FormField label="Amount (₦)" required error={touched ? errors.amount : undefined}>
            <input type="number" min="0.01" step="0.01" value={amount} onChange={(e) => setAmount(e.target.value)} className={inputClass(touched && !!errors.amount)} placeholder="0.00" />
          </FormField>
          <FormField label="Receiving Bank">
            <select value={bankCode} onChange={(e) => setBankCode(e.target.value)} className={inputClass()}>
              {NIGERIAN_BANKS.map((b) => <option key={b.code} value={b.code}>{b.name}</option>)}
            </select>
          </FormField>
          <FormField label="Receiving Account Number" required error={touched ? errors.counterpartyAcct : undefined}>
            <input value={counterpartyAcct} onChange={(e) => setCounterpartyAcct(e.target.value)} className={inputClass(touched && !!errors.counterpartyAcct)} placeholder="0123456789" maxLength={10} />
          </FormField>
          <FormField label="Receiving Account Name">
            <input value={counterpartyName} onChange={(e) => setCounterpartyName(e.target.value)} className={inputClass()} placeholder="Beneficiary name" />
          </FormField>

          {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2">{error}</div>}

          <div className="flex gap-2 pt-2">
            <Button type="button" variant="secondary" className="flex-1" onClick={onClose}>Cancel</Button>
            <Button type="submit" variant="primary" className="flex-1" disabled={submitting}>
              {submitting ? 'Sending…' : 'Send Payment'}
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}
