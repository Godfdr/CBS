import { useEffect, useState } from 'react';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { formatNaira } from '../lib/format';

export default function Products() {
  const [products, setProducts] = useState<api.Product[]>([]);
  const [selected, setSelected] = useState<api.Product | null>(null);
  const [interestRules, setInterestRules] = useState<api.InterestRule[]>([]);
  const [feeRules, setFeeRules] = useState<api.FeeRule[]>([]);
  const [loading, setLoading] = useState(true);
  const [rulesLoading, setRulesLoading] = useState(false);

  useEffect(() => {
    api.listProducts()
      .then((res) => {
        const data = res.data ?? [];
        setProducts(data);
        if (data.length > 0) setSelected(data[0]);
      })
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    if (!selected) return;
    setRulesLoading(true);
    Promise.all([
      api.listInterestRules(selected.id).catch(() => ({ data: [] })),
      api.listFeeRules(selected.id).catch(() => ({ data: [] })),
    ])
      .then(([ir, fr]) => {
        setInterestRules(ir.data ?? []);
        setFeeRules(fr.data ?? []);
      })
      .finally(() => setRulesLoading(false));
  }, [selected]);

  return (
    <DashboardLayout>
      <div className="mb-6">
        <h1 className="text-[22px] font-bold tracking-tight mb-1">Products</h1>
        <p className="text-sm text-slate-500">Financial product catalogue — the rules that govern every account.</p>
      </div>

      {loading ? (
        <div className="text-center py-16 text-slate-400 text-sm">Loading products…</div>
      ) : products.length === 0 ? (
        <div className="bg-white border border-border rounded-2xl p-10 text-center text-slate-400 text-sm">
          No products seeded yet. Create one via <code className="font-mono">POST /api/v1/products</code>.
        </div>
      ) : (
        <div className="grid grid-cols-[280px_1fr] gap-5">
          {/* Product list */}
          <div className="bg-white border border-border rounded-2xl p-3 h-fit">
            {products.map((p) => (
              <button
                key={p.id}
                onClick={() => setSelected(p)}
                className={`w-full text-left px-3.5 py-3 rounded-xl mb-1 transition-colors ${
                  selected?.id === p.id ? 'bg-brand-600 text-white' : 'hover:bg-surface'
                }`}
              >
                <div className={`text-[13px] font-semibold ${selected?.id === p.id ? 'text-white' : 'text-navy-950'}`}>{p.product_name}</div>
                <div className={`text-[11px] font-mono mt-0.5 ${selected?.id === p.id ? 'text-blue-100' : 'text-slate-400'}`}>{p.product_code}</div>
              </button>
            ))}
          </div>

          {/* Product detail */}
          {selected && (
            <div className="space-y-5">
              <div className="bg-white border border-border rounded-2xl p-5">
                <div className="flex items-start justify-between mb-4">
                  <div>
                    <div className="text-[17px] font-bold">{selected.product_name}</div>
                    <div className="text-[12.5px] text-slate-400 font-mono">{selected.product_code}</div>
                  </div>
                  <StatusPill status={selected.status} />
                </div>
                <div className="grid grid-cols-3 gap-4">
                  <MiniStat label="Type" value={selected.product_type} />
                  <MiniStat label="Currency" value={selected.currency} />
                  <MiniStat label="Min KYC Tier" value={`Tier ${selected.min_kyc_tier}`} />
                </div>
              </div>

              <div className="bg-white border border-border rounded-2xl p-5">
                <div className="text-[15px] font-bold mb-4">Interest Rules</div>
                {rulesLoading ? (
                  <div className="text-center py-6 text-slate-400 text-sm">Loading…</div>
                ) : interestRules.length === 0 ? (
                  <div className="text-center py-6 text-slate-400 text-sm">No interest rules configured for this product.</div>
                ) : (
                  <table className="w-full">
                    <thead>
                      <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold">
                        <th className="pb-2">Rule</th>
                        <th className="pb-2">Rate</th>
                        <th className="pb-2">Method</th>
                        <th className="pb-2">Accrual</th>
                        <th className="pb-2">Applies To</th>
                      </tr>
                    </thead>
                    <tbody>
                      {interestRules.map((r) => (
                        <tr key={r.id} className="border-t border-slate-50">
                          <td className="py-2.5 text-[13px] font-medium">{r.rule_name}</td>
                          <td className="py-2.5 text-[13px] font-mono font-semibold text-brand-600">{(r.annual_rate_bps / 100).toFixed(2)}% p.a.</td>
                          <td className="py-2.5 text-[13px] text-slate-600">{r.calculation_method}</td>
                          <td className="py-2.5 text-[13px] text-slate-600">{r.accrual_frequency}</td>
                          <td className="py-2.5 text-[13px] text-slate-600">{r.applies_to}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>

              <div className="bg-white border border-border rounded-2xl p-5">
                <div className="text-[15px] font-bold mb-4">Fee Rules</div>
                {rulesLoading ? (
                  <div className="text-center py-6 text-slate-400 text-sm">Loading…</div>
                ) : feeRules.length === 0 ? (
                  <div className="text-center py-6 text-slate-400 text-sm">No fee rules configured for this product.</div>
                ) : (
                  <table className="w-full">
                    <thead>
                      <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold">
                        <th className="pb-2">Fee</th>
                        <th className="pb-2">Code</th>
                        <th className="pb-2">Type</th>
                        <th className="pb-2">Trigger</th>
                        <th className="pb-2 text-right">Amount</th>
                      </tr>
                    </thead>
                    <tbody>
                      {feeRules.map((f) => (
                        <tr key={f.id} className="border-t border-slate-50">
                          <td className="py-2.5 text-[13px] font-medium">{f.fee_name}</td>
                          <td className="py-2.5 text-[12px] font-mono text-slate-500">{f.fee_code}</td>
                          <td className="py-2.5 text-[13px] text-slate-600">{f.fee_type}</td>
                          <td className="py-2.5 text-[13px] text-slate-600">{f.trigger_event}</td>
                          <td className="py-2.5 text-[13px] text-right font-mono font-semibold">
                            {f.fee_type === 'FLAT' && f.amount_kobo ? formatNaira(f.amount_kobo) : f.rate_bps ? `${(f.rate_bps / 100).toFixed(2)}%` : '—'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            </div>
          )}
        </div>
      )}
    </DashboardLayout>
  );
}

function MiniStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="bg-surface rounded-xl p-3">
      <div className="text-[10.5px] text-slate-400 uppercase tracking-wide font-bold mb-1">{label}</div>
      <div className="text-[13.5px] font-bold">{value}</div>
    </div>
  );
}
