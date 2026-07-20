import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { formatNaira, generateIdempotencyKey } from '../lib/format';

export default function Accounts() {
  const [accounts, setAccounts] = useState<api.Account[]>([]);
  const [balances, setBalances] = useState<Record<string, api.Balance>>({});
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [showWizard, setShowWizard] = useState(false);

  async function load() {
    setLoading(true);
    try {
      const res = await api.listAccounts(50, 0);
      setAccounts(res.data ?? []);
      setTotal(res.total ?? 0);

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

  useEffect(() => { load(); }, []);

  return (
    <DashboardLayout>
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Accounts</h1>
          <p className="text-sm text-slate-500">{total} accounts across all customers</p>
        </div>
        <button onClick={() => setShowWizard(true)} className="bg-brand-600 hover:bg-brand-500 text-white text-sm font-semibold px-4 py-2.5 rounded-lg flex items-center gap-2">
          <IconPlus /> Open Account
        </button>
      </div>

      {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-4 py-3 mb-5">{error}</div>}

      <div className="bg-white border border-border rounded-2xl overflow-hidden">
        <table className="w-full">
          <thead>
            <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
              <th className="px-5 py-3">Account Number</th>
              <th className="px-5 py-3">Type</th>
              <th className="px-5 py-3">Currency</th>
              <th className="px-5 py-3 text-right">Balance</th>
              <th className="px-5 py-3">Status</th>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr><td colSpan={5} className="text-center py-10 text-slate-400 text-sm">Loading accounts…</td></tr>
            ) : accounts.length === 0 ? (
              <tr><td colSpan={5} className="text-center py-10 text-slate-400 text-sm">No accounts opened yet.</td></tr>
            ) : (
              accounts.map((a) => (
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

      {showWizard && <OpenAccountWizard onClose={() => setShowWizard(false)} onCreated={() => { setShowWizard(false); load(); }} />}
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
            <StepBar step={step} labels={['Customer', 'Product', 'Limits & Controls', 'Review & Confirm']} />

            {!result ? (
              <>
                {step === 1 && (
                  <form onSubmit={next} className="space-y-4 mt-6">
                    <Field label="Customer *">
                      <select required value={customerId} onChange={(e) => setCustomerId(e.target.value)} className="input">
                        <option value="">Select customer…</option>
                        {customers.map((c) => (
                          <option key={c.id} value={c.id}>
                            {c.customer_type === 'CORPORATE' ? c.company_name : `${c.first_name} ${c.last_name}`} — {c.cif_number}
                          </option>
                        ))}
                      </select>
                    </Field>
                    <div className="flex justify-end pt-3">
                      <button type="submit" disabled={!customerId} className="bg-brand-600 hover:bg-brand-500 disabled:opacity-50 text-white text-sm font-semibold px-5 py-2.5 rounded-lg">Continue →</button>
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
                      {products.length === 0 && <div className="text-center py-6 text-slate-400 text-sm">No products available — seed products first.</div>}
                    </div>
                    <Field label="Account Currency">
                      <select value={currency} onChange={(e) => setCurrency(e.target.value)} className="input">
                        <option value="NGN">NGN — Nigerian Naira</option>
                        <option value="USD">USD — US Dollar</option>
                      </select>
                    </Field>
                    <div className="flex justify-between pt-3">
                      <button type="button" onClick={back} className="border border-border text-sm font-semibold px-5 py-2.5 rounded-lg">← Back</button>
                      <button type="submit" disabled={!productId} className="bg-brand-600 hover:bg-brand-500 disabled:opacity-50 text-white text-sm font-semibold px-5 py-2.5 rounded-lg">Continue →</button>
                    </div>
                  </form>
                )}

                {step === 3 && (
                  <form onSubmit={next} className="space-y-4 mt-6">
                    <Field label="Daily Debit Limit (₦)">
                      <input type="number" value={dailyDebitLimit} onChange={(e) => setDailyDebitLimit(e.target.value)} className="input" />
                    </Field>
                    <Field label="Single Transaction Limit (₦)">
                      <input type="number" value={singleTxnLimit} onChange={(e) => setSingleTxnLimit(e.target.value)} className="input" />
                    </Field>
                    <div className="flex justify-between pt-3">
                      <button type="button" onClick={back} className="border border-border text-sm font-semibold px-5 py-2.5 rounded-lg">← Back</button>
                      <button type="submit" className="bg-brand-600 hover:bg-brand-500 text-white text-sm font-semibold px-5 py-2.5 rounded-lg">Continue →</button>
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
                      <ReviewRow label="Daily Debit Limit" value={`₦${parseFloat(dailyDebitLimit || '0').toLocaleString()}`} />
                      <ReviewRow label="Single Txn Limit" value={`₦${parseFloat(singleTxnLimit || '0').toLocaleString()}`} />
                    </div>
                    {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2 mb-4">{error}</div>}
                    <div className="flex justify-between">
                      <button type="button" onClick={back} className="border border-border text-sm font-semibold px-5 py-2.5 rounded-lg">← Back</button>
                      <button onClick={handleConfirm} disabled={submitting} className="bg-brand-600 hover:bg-brand-500 disabled:opacity-60 text-white text-sm font-semibold px-5 py-2.5 rounded-lg">
                        {submitting ? 'Opening…' : 'Confirm & Open Account'}
                      </button>
                    </div>
                  </div>
                )}
              </>
            ) : (
              <div className="text-center py-10">
                <div className="w-14 h-14 rounded-full bg-success-bg text-success flex items-center justify-center mx-auto mb-4">
                  <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3"><path d="M20 6L9 17l-5-5"/></svg>
                </div>
                <h3 className="text-lg font-bold mb-1">Account Opened</h3>
                <div className="text-xl font-bold font-mono text-brand-600 mb-1">{result.account_number}</div>
                <div className="text-xs text-slate-400 mb-6">Balance: ₦0.00</div>
                <Link to={`/accounts/${result.id}`} className="block bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold mb-2">View Account</Link>
                <button onClick={onCreated} className="w-full border border-border rounded-lg py-2.5 text-sm font-semibold">Done</button>
              </div>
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
              <SummaryRow label="Currency" value={currency} />
              <SummaryRow label="Daily Limit" value={`₦${parseFloat(dailyDebitLimit || '0').toLocaleString()}`} />
              <SummaryRow label="Single Txn Limit" value={`₦${parseFloat(singleTxnLimit || '0').toLocaleString()}`} />
            </div>
          </div>
        </div>
      </div>
      <style>{`.input { width: 100%; border: 1px solid #e6eaf0; border-radius: 8px; padding: 9px 12px; font-size: 13.5px; } .input:focus { outline: none; box-shadow: 0 0 0 3px rgba(27,79,216,0.15); border-color: #1B4FD8; }`}</style>
    </div>
  );
}

function StepBar({ step, labels }: { step: Step; labels: string[] }) {
  return (
    <div className="flex items-center">
      {labels.map((label, i) => {
        const num = (i + 1) as Step;
        const done = step > num;
        const active = step === num;
        return (
          <div key={label} className="flex items-center flex-1 last:flex-none">
            <div className="flex items-center gap-2">
              <div className={`w-6.5 h-6.5 rounded-full flex items-center justify-center text-[11px] font-bold ${done ? 'bg-success text-white' : active ? 'bg-brand-600 text-white' : 'bg-slate-200 text-slate-400'}`}>
                {done ? '✓' : num}
              </div>
              <span className={`text-[12px] font-semibold whitespace-nowrap ${active || done ? 'text-navy-950' : 'text-slate-400'}`}>{label}</span>
            </div>
            {i < labels.length - 1 && <div className={`flex-1 h-[1.5px] mx-3 ${done ? 'bg-success' : 'bg-slate-200'}`} />}
          </div>
        );
      })}
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return <div><label className="block text-[12.5px] font-semibold mb-1.5">{label}</label>{children}</div>;
}
function ReviewRow({ label, value, bold }: { label: string; value: string; bold?: boolean }) {
  return <div className="flex justify-between text-[13px]"><span className="text-slate-500">{label}</span><span className={bold ? 'font-bold' : 'font-medium'}>{value}</span></div>;
}
function SummaryRow({ label, value }: { label: string; value: string }) {
  return <div className="flex justify-between border-b border-white pb-2.5"><span className="text-slate-500">{label}</span><span className="font-semibold">{value}</span></div>;
}
function IconPlus() { return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5"><path d="M12 5v14M5 12h14"/></svg>; }
