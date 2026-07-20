import { useEffect, useState } from 'react';
import DashboardLayout from '../components/layout/DashboardLayout';
import * as api from '../lib/api';
import { formatNaira, formatDateTime } from '../lib/format';

const MAX_FEED_ENTRIES = 25;

export default function Ledger() {
  const [tb, setTb] = useState<api.TrialBalance | null>(null);
  const [loading, setLoading] = useState(true);
  const [lastChecked, setLastChecked] = useState<Date | null>(null);
  const [feed, setFeed] = useState<api.LedgerFeedEntry[]>([]);
  const [feedConnected, setFeedConnected] = useState(false);

  useEffect(() => {
    let mounted = true;
    async function load() {
      try {
        const res = await api.getTrialBalance();
        if (mounted) {
          setTb(res);
          setLastChecked(new Date());
        }
      } finally {
        if (mounted) setLoading(false);
      }
    }
    load();
    const interval = setInterval(load, 5000);
    return () => { mounted = false; clearInterval(interval); };
  }, []);

  useEffect(() => {
    setFeedConnected(true);
    const disconnect = api.connectLedgerStream((entry) => {
      setFeed((prev) => [entry, ...prev].slice(0, MAX_FEED_ENTRIES));
    });
    return () => {
      setFeedConnected(false);
      disconnect();
    };
  }, []);

  return (
    <DashboardLayout>
      <div className="mb-7">
        <h1 className="text-[22px] font-bold tracking-tight mb-1">Ledger &amp; Trial Balance</h1>
        <p className="text-sm text-slate-500">
          The mathematical heart of the system — debits always equal credits.
          {lastChecked && ` Last verified ${lastChecked.toLocaleTimeString()}.`}
        </p>
      </div>

      <div className="bg-white border border-border rounded-2xl p-12 text-center mb-6">
        <div className="text-sm text-slate-500 mb-3">System-wide Trial Balance</div>
        <div className={`text-[56px] font-extrabold font-mono tracking-tight ${tb?.is_balanced ? 'text-success' : 'text-danger'}`}>
          {loading ? '—' : formatNaira(tb?.difference_kobo ?? 0)}
        </div>
        <div className="text-sm text-slate-400 mt-3">
          {loading ? 'Checking…' : `${(tb?.total_entries ?? 0).toLocaleString()} settled entries checked`}
        </div>
        {!loading && (
          <div className={`inline-flex items-center gap-2 mt-5 text-sm font-bold px-5 py-2 rounded-full ${tb?.is_balanced ? 'bg-success-bg text-success' : 'bg-danger-bg text-danger'}`}>
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3"><path d="M20 6L9 17l-5-5"/></svg>
            {tb?.is_balanced ? 'System Balanced' : 'Out of Balance — Investigate Immediately'}
          </div>
        )}
      </div>

      <div className="grid grid-cols-2 gap-5">
        <div className="bg-white border border-border rounded-2xl p-6 text-center">
          <div className="text-xs text-slate-500 mb-2">Total Debits</div>
          <div className="text-2xl font-bold font-mono">{loading ? '—' : formatNaira(tb?.total_debits_kobo ?? 0)}</div>
        </div>
        <div className="bg-white border border-border rounded-2xl p-6 text-center">
          <div className="text-xs text-slate-500 mb-2">Total Credits</div>
          <div className="text-2xl font-bold font-mono">{loading ? '—' : formatNaira(tb?.total_credits_kobo ?? 0)}</div>
        </div>
      </div>

      <div className="bg-white border border-border rounded-2xl overflow-hidden mt-6">
        <div className="px-5 py-4 border-b border-slate-50 flex items-center justify-between">
          <div className="text-[15px] font-bold">Live Ledger Feed</div>
          <div className={`flex items-center gap-1.5 text-[11px] font-bold px-2.5 py-1 rounded-full uppercase tracking-wide ${feedConnected ? 'bg-success-bg text-success' : 'bg-slate-100 text-slate-500'}`}>
            <span className={`w-1.5 h-1.5 rounded-full ${feedConnected ? 'bg-success animate-pulse' : 'bg-slate-400'}`} />
            {feedConnected ? 'Live' : 'Connecting…'}
          </div>
        </div>
        {feed.length === 0 ? (
          <div className="text-center py-10 text-slate-400 text-sm">
            Waiting for entries to settle — post a transaction or payment to see it appear here in real time.
          </div>
        ) : (
          <div className="max-h-80 overflow-y-auto">
            {feed.map((e, i) => (
              <div key={`${e.id}-${i}`} className="flex items-center justify-between px-5 py-3 border-t border-slate-50 first:border-t-0">
                <div className="flex items-center gap-3">
                  <div className={`w-8 h-8 rounded-lg flex items-center justify-center text-xs font-bold ${e.direction === 'DEBIT' ? 'bg-danger-bg text-danger' : 'bg-success-bg text-success'}`}>
                    {e.direction === 'DEBIT' ? '↑' : '↓'}
                  </div>
                  <div>
                    <div className="text-[12.5px] font-semibold">{e.description || e.entry_code || e.direction}</div>
                    <div className="text-[11px] text-slate-400 font-mono">{e.account_id.slice(0, 8)} · {formatDateTime(e.settled_at)}</div>
                  </div>
                </div>
                <div className={`font-mono font-bold text-[13px] ${e.direction === 'DEBIT' ? 'text-danger' : 'text-success'}`}>
                  {e.direction === 'DEBIT' ? '−' : '+'}{formatNaira(e.amount_kobo)}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="bg-info-bg border border-blue-100 rounded-2xl p-5 mt-6 text-[13px] text-navy-950 leading-relaxed">
        <b>Why this matters:</b> Every transaction in LunCore posts exactly two ledger entries — a debit and a credit of equal amount.
        This view sums every settled entry in the system. If the difference is ever anything other than ₦0.00, it means the
        double-entry invariant has been violated somewhere — an event that should be architecturally impossible and triggers
        an immediate reconciliation alert.
      </div>
    </DashboardLayout>
  );
}
