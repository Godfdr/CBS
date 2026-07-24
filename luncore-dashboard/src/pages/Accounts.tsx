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
import Pagination from '../components/ui/Pagination';
import SortableHeader, { type SortDir } from '../components/ui/SortableHeader';
import StepBar, { wizardSteps } from '../components/ui/StepBar';
import FormField, { inputClass } from '../components/ui/FormField';
import { ReviewRow } from '../components/ui/ReviewRow';
import SuccessPanel from '../components/ui/SuccessPanel';
import { IconPlus, IconAccounts } from '../components/ui/icons';
import * as api from '../lib/api';
import { formatNaira, generateIdempotencyKey } from '../lib/format';

const LIMIT = 20;
const STATUS_OPTIONS = ['All', 'ACTIVE', 'FROZEN', 'CLOSED'];

export default function Accounts() {
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [balances, setBalances] = useState<Record<string, api.Balance>>({});
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [showWizard, setShowWizard] = useState(false);
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('All');
  const [sortKey, setSortKey] = useState<'balance' | null>(null);
  const [sortDir, setSortDir] = useState<SortDir>('desc');

  async function load(nextOffset = offset) {
    setLoading(true);
    try {
      const res = await api.listAccounts(LIMIT, nextOffset);
      setAccounts(res.data ?? []);
      setTotal(res.total ?? 0);
      setOffset(nextOffset);

      const balMap: Record<string, api.Balance> = {};
      await Promise.all(
        (res.data ?? []).map(async (a) => {
          try { balMap[a.id] = await api.getBalance(a.id); } catch { /* ignore */ }
        })
      );
      setBalances(balMap);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load accounts');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(0); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, []);

  const visible = useMemo(() => {
    const filtered = accounts.filter((a) => {
      if (statusFilter !== 'All' && a.status.toUpperCase() !== statusFilter) return false;
      if (!search.trim()) return true;
      return a.account_number.toLowerCase().includes(search.trim().toLowerCase());
    });
    if (sortKey === 'balance') {
      filtered.sort((a, b) => {
        const diff = (balances[a.id]?.balance_kobo ?? 0) - (balances[b.id]?.balance_kobo ?? 0);
        return sortDir === 'asc' ? diff : -diff;
      });
    }
    return filtered;
  }, [accounts, search, statusFilter, sortKey, sortDir, balances]);

  function handleSort(key: 'balance') {
    if (sortKey === key) setSortDir((d) => (d === 'asc' ? 'desc' : 'asc'));
    else { setSortKey(key); setSortDir('desc'); }
  }

  return (
    <DashboardLayout>
      <Breadcrumbs items={[{ label: 'Accounts' }]} />
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Accounts</h1>
          <p className="text-sm text-slate-500">{total} accounts across all customers</p>
        </div>
        <Button variant="primary" onClick={() => setShowWizard(true)}>
          <IconPlus size={14} /> Open Account
        </Button>
      </div>

      {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-4 py-3 mb-5">{error}</div>}

      <div className="flex items-center gap-3 mb-4">
        <SearchInput value={search} onChange={setSearch} placeholder="Search by account number…" />
        <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} className={`${inputClass()} max-w-[160px]`}>
          {STATUS_OPTIONS.map((s) => <option key={s} value={s}>{s === 'All' ? 'All statuses' : s}</option>)}
        </select>
      </div>

      <Card padding="none" className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
                <th className="px-5 py-3">Account Number</th>
                <th className="px-5 py-3">Type</th>
                <th className="px-5 py-3">Currency</th>
                <SortableHeader label="Balance" sortKey="balance" activeKey={sortKey} dir={sortDir} onSort={handleSort} align="right" />
                <th className="px-5 py-3">Status</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <SkeletonTableRows colCount={5} />
              ) : visible.length === 0 ? (
                <tr>
                  <td colSpan={5}>
                    <EmptyState
                      icon={<IconAccounts size={18} />}
                      title={accounts.length === 0 ? 'No accounts opened yet' : 'No accounts match your filters'}
                      description={accounts.length === 0 ? 'Open one to get started.' : 'Try a different search term or status.'}
                    />
                  </td>
                </tr>
              ) : (
                visible.map((a) => (
                  <tr key={a.id} className="border-t border-slate-50 hover:bg-surface">
                    <td className="px-5 py-3.5">
                      <Link to={`/accounts/${a.id}`} className="font-mono text-[13px] font-semibold text-brand-600 hover:underline">{a.account_number}</Link>
                    </td>
                    <td className="px-5 py-3.5 text-[13px] text-slate-600">{a.account_type}</td>
                    <td className="px-5 py-3.5 text-[13px] text-slate-600">{a.currency}</td>
                    <td className="px-5 py-3.5 text-right font-mono font-semibold text-[13px]">
                      {balances[a.id] ? formatNaira(balances[a.id].balance_kobo) : '—'}
                    </td>
                    <td className="px-5 py-3.5"><StatusPill status={a.status} /></td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <Pagination offset={offset} limit={LIMIT} total={total} onPrev={() => load(Math.max(0, offset - LIMIT))} onNext={() => load(offset + LIMIT)} />
      </Card>

      {showWizard && <OpenAccountWizard onClose={() => setShowWizard(false)} onCreated={() => { setShowWizard(false); load(0); }} />}
    </DashboardLayout>
  );
}

type Step = 1 | 2 | 3 | 4;

function OpenAccountWizard({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const [step, setStep] = useState<Step>(1);
  const [customers, setCustomers] = useState<api.Customer[]>([]);
  const [products, setProducts] = useState<api.Product[]>([]);
  const [customerId, setCustomerId] = useState('');
  const [productId, setProductId] = useState('');
  const [currency, setCurrency] = useState('NGN');
  const [dailyDebitLimit, setDailyDebitLimit] = useState('500000');
  const [singleTxnLimit, setSingleTxnLimit] = useState('250000');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ id: string; account_number: string } | null>(null);

  useEffect(() => {
    api.listCustomers(100, 0).then((r) => setCustomers(r.data ?? []));
    api.listProducts().then((r) => setProducts(r.data ?? []));
  }, []);

  const selectedCustomer = customers.find((c) => c.id === customerId);
  const selectedProduct = products.find((p) => p.id === productId);

  function next(e: FormEvent) { e.preventDefault(); setStep((s) => (s < 4 ? ((s + 1) as Step) : s)); }
  function back() { setStep((s) => (s > 1 ? ((s - 1) as Step) : s)); }

  async function handleConfirm() {
    setSubmitting(true);
    setError(null);
    try {
      const res = await api.openAccount(
        {
          customer_id: customerId,
          product_id: productId,
          account_type: 'ASSET',
          currency,
          daily_debit_limit: Math.round(parseFloat(dailyDebitLimit || '0') * 100),
          single_txn_limit: Math.round(parseFloat(singleTxnLimit || '0') * 100),
        },
        generateIdempotencyKey('acct')
      );
      setResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to open account');
      setStep(1);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
      <div className="bg-white rounded-2xl w-full max-w-4xl max-h-[92vh] overflow-hidden flex flex-col">
        <div className="px-7 py-5 border-b border-slate-100 flex items-center justify-between">
          <div>
            <div className="text-[11px] text-slate-400 mb-0.5">Accounts &nbsp;/&nbsp; Open New Account</div>
            <h2 className="text-lg font-bold">Open New Account</h2>
          </div>
          <button onClick={onClose} className="text-slate-400 hover:text-slate-600 text-xl leading-none">×</button>
        </div>

        <div className="grid grid-cols-[1fr_300px] flex-1 overflow-hidden">
          <div className="p-7 overflow-y-auto">
            <StepBar steps={wizardSteps(['Customer', 'Product', 'Limits & Controls', 'Review & Confirm'], step - 1)} />

            {!result ? (
              <>
                {step === 1 && (
                  <form onSubmit={next} className="space-y-4 mt-6">
                    <FormField label="Customer" required>
                      <select required value={customerId} onChange={(e) => setCustomerId(e.target.value)} className={inputClass()}>
                        <option value="">Select customer…</option>
                        {customers.map((c) => (
                          <option key={c.id} value={c.id}>
                            {c.customer_type === 'CORPORATE' ? c.company_name : `${c.first_name} ${c.last_name}`} — {c.cif_number}
                          </option>
                        ))}
                      </select>
                    </FormField>
                    <div className="flex justify-end pt-3">
                      <Button type="submit" variant="primary" disabled={!customerId}>Continue →</Button>
                    </div>
                  </form>
                )}

                {step === 2 && (
                  <form onSubmit={next} className="space-y-4 mt-6">
                    <div className="text-[13px] font-bold mb-1">Choose Product</div>
                    <div className="space-y-2">
                      {products.map((p) => (
                        <button
                          type="button"
                          key={p.id}
                          onClick={() => setProductId(p.id)}
                          className={`w-full text-left p-3.5 rounded-xl border-2 flex items-center justify-between transition-colors ${
                            productId === p.id ? 'border-brand-600 bg-info-bg' : 'border-border hover:bg-surface'
                          }`}
                        >
                          <div>
                            <div className="text-[13.5px] font-bold">{p.product_name}</div>
                            <div className="text-[11.5px] text-slate-400">{p.product_type} · {p.currency} · Min KYC Tier {p.min_kyc_tier}</div>
                          </div>
                          <div className="font-mono text-[11px] text-slate-400">{p.product_code}</div>
                        </button>
                      ))}
                      {products.length === 0 && <EmptyState title="No products available" description="Seed products first." compact />}
                    </div>
                    <FormField label="Account Currency">
                      <select value={currency} onChange={(e) => setCurrency(e.target.value)} className={inputClass()}>
                        <option value="NGN">NGN — Nigerian Naira</option>
                        <option value="USD">USD — US Dollar</option>
                      </select>
                    </FormField>
                    <div className="flex justify-between pt-3">
                      <Button type="button" variant="secondary" onClick={back}>← Back</Button>
                      <Button type="submit" variant="primary" disabled={!productId}>Continue →</Button>
                    </div>
                  </form>
                )}

                {step === 3 && (
                  <form onSubmit={next} className="space-y-4 mt-6">
                    <FormField label="Daily Debit Limit (₦)">
                      <input type="number" min="0" value={dailyDebitLimit} onChange={(e) => setDailyDebitLimit(e.target.value)} className={inputClass()} />
                    </FormField>
                    <FormField label="Single Transaction Limit (₦)">
                      <input type="number" min="0" value={singleTxnLimit} onChange={(e) => setSingleTxnLimit(e.target.value)} className={inputClass()} />
                    </FormField>
                    <div className="flex justify-between pt-3">
                      <Button type="button" variant="secondary" onClick={back}>← Back</Button>
                      <Button type="submit" variant="primary">Continue →</Button>
                    </div>
                  </form>
                )}

                {step === 4 && (
                  <div className="mt-6">
                    <div className="text-[13px] font-bold mb-3">Review Details</div>
                    <div className="bg-surface rounded-xl p-4 space-y-2.5 mb-5">
                      <ReviewRow label="Customer" value={selectedCustomer ? (selectedCustomer.customer_type === 'CORPORATE' ? selectedCustomer.company_name! : `${selectedCustomer.first_name} ${selectedCustomer.last_name}`) : '—'} bold />
                      <ReviewRow label="Product" value={selectedProduct?.product_name ?? '—'} />
                      <ReviewRow label="Currency" value={currency} />
                      <ReviewRow label="Daily Debit Limit" value={formatNaira(Math.round(parseFloat(dailyDebitLimit || '0') * 100))} />
                      <ReviewRow label="Single Txn Limit" value={formatNaira(Math.round(parseFloat(singleTxnLimit || '0') * 100))} />
                    </div>
                    {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2 mb-4">{error}</div>}
                    <div className="flex justify-between">
                      <Button variant="secondary" onClick={back}>← Back</Button>
                      <Button variant="primary" onClick={handleConfirm} disabled={submitting}>
                        {submitting ? 'Opening…' : 'Confirm & Open Account'}
                      </Button>
                    </div>
                  </div>
                )}
              </>
            ) : (
              <SuccessPanel title="Account Opened" headline={result.account_number} subline="Balance: ₦0.00">
                <Link to={`/accounts/${result.id}`} className="block bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold mb-2">View Account</Link>
                <Button variant="secondary" className="w-full" onClick={onCreated}>Done</Button>
              </SuccessPanel>
            )}
          </div>

          <div className="bg-surface border-l border-border p-6">
            <div className="text-[11px] uppercase tracking-wide text-slate-400 font-bold mb-3">Selected Customer</div>
            {selectedCustomer ? (
              <>
                <div className="w-11 h-11 rounded-full bg-info-bg text-info flex items-center justify-center font-bold text-sm mb-3">
                  {selectedCustomer.customer_type === 'CORPORATE' ? 'CO' : 'IN'}
                </div>
                <div className="text-[14px] font-bold mb-1">
                  {selectedCustomer.customer_type === 'CORPORATE' ? selectedCustomer.company_name : `${selectedCustomer.first_name} ${selectedCustomer.last_name}`}
                </div>
                <div className="text-[11.5px] text-slate-400 font-mono mb-5">{selectedCustomer.cif_number}</div>
              </>
            ) : (
              <div className="text-[12.5px] text-slate-400 mb-5">No customer selected yet</div>
            )}

            {selectedProduct && (
              <div className="bg-white border border-border rounded-xl p-3.5 mb-3">
                <div className="text-[11px] font-bold text-slate-500 mb-1">Product</div>
                <div className="text-[13px] font-bold">{selectedProduct.product_name}</div>
                <div className="text-[11px] text-slate-400 font-mono">{selectedProduct.product_code}</div>
              </div>
            )}

            <div className="space-y-3 text-[12.5px] mt-4">
              <ReviewRow label="Currency" value={currency} />
              <ReviewRow label="Daily Limit" value={formatNaira(Math.round(parseFloat(dailyDebitLimit || '0') * 100))} />
              <ReviewRow label="Single Txn Limit" value={formatNaira(Math.round(parseFloat(singleTxnLimit || '0') * 100))} />
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
