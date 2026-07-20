import { useEffect, useState } from 'react';
import DashboardLayout from '../components/layout/DashboardLayout';
import * as api from '../lib/api';
import { formatNaira, formatDateTime } from '../lib/format';

const RUN_TYPE_LABELS: Record<string, string> = {
  TRIAL_BALANCE: 'Trial Balance',
  ENTRY_SETTLEMENT: 'Stale Entry Check',
  PROJECTION_DRIFT: 'Projection Drift',
};

export default function Reconciliation() {
  const [summary, setSummary] = useState<Record<string, api.ReconciliationRun>>({});
  const [runs, setRuns] = useState<api.ReconciliationRun[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let mounted = true;
    async function load() {
      try {
        const [summaryRes, runsRes] = await Promise.all([
          api.getReconciliationSummary(),
          api.listReconciliationRuns(),
        ]);
        if (!mounted) return;
        setSummary(summaryRes);
        setRuns(runsRes.data ?? []);
      } finally {
        if (mounted) setLoading(false);
      }
    }
    load();
    const interval = setInterval(load, 10000);
    return () => { mounted = false; clearInterval(interval); };
  }, []);

  const trialBalanceRun = summary['TRIAL_BALANCE'];
  const staleEntryRun = summary['ENTRY_SETTLEMENT'];

  return (
    <DashboardLayout>
      <div className="mb-6">
        <h1 className="text-[22px] font-bold tracking-tight mb-1">Reconciliation</h1>
        <p className="text-sm text-slate-500">Automated ledger health checks — runs every 5 minutes.</p>
      </div>

      <div className="grid grid-cols-2 gap-5 mb-6">
        <SummaryCard
          title="Trial Balance Check"
          run={trialBalanceRun}
          loading={loading}
          render={(run) => (
            <>
              <div className={`text-[28px] font-extrabold font-mono ${run.status === 'PASSED' ? 'text-success' : 'text-danger'}`}>
                {run.difference_kobo !== undefined ? formatNaira(run.difference_kobo) : '—'}
              </div>
              <div className="text-[11.5px] text-slate-400 mt-1">difference between total debits and credits</div>
            </>
          )}
        />
        <SummaryCard
          title="Stale Entry Check"
          run={staleEntryRun}
          loading={loading}
          render={(run) => (
            <>
              <div className={`text-[28px] font-extrabold ${run.status === 'PASSED' ? 'text-success' : 'text-warning'}`}>
                {run.status === 'PASSED' ? 'Clean' : 'Attention'}
              </div>
              <div className="text-[11.5px] text-slate-400 mt-1">entries stuck PENDING beyond 5 minutes</div>
            </>
          )}
        />
      </div>

      <div className="bg-white border border-border rounded-2xl overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-50">
          <div className="text-[15px] font-bold">Run History</div>
        </div>
        <table className="w-full">
          <thead>
            <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
              <th className="px-5 py-3">Check</th>
              <th className="px-5 py-3">Status</th>
              <th className="px-5 py-3 text-right">Difference</th>
              <th className="px-5 py-3">Started</th>
              <th className="px-5 py-3 text-right">Duration</th>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr><td colSpan={5} className="text-center py-10 text-slate-400 text-sm">Loading run history…</td></tr>
            ) : runs.length === 0 ? (
              <tr><td colSpan={5} className="text-center py-10 text-slate-400 text-sm">No reconciliation runs recorded yet — the job runs every 5 minutes once the API is live.</td></tr>
            ) : (
              runs.map((r) => (
                <tr key={r.id} className="border-t border-slate-50">
                  <td className="px-5 py-3.5 text-[13px] font-medium">{RUN_TYPE_LABELS[r.run_type] ?? r.run_type}</td>
                  <td className="px-5 py-3.5">
                    <span className={`inline-flex items-center gap-1.5 text-[11px] font-bold px-2.5 py-1 rounded-full uppercase ${
                      r.status === 'PASSED' ? 'bg-success-bg text-success' : r.status === 'RUNNING' ? 'bg-info-bg text-info' : 'bg-danger-bg text-danger'
                    }`}>
                      <span className="w-1.5 h-1.5 rounded-full bg-current" />
                      {r.status}
                    </span>
                  </td>
                  <td className="px-5 py-3.5 text-right font-mono text-[13px]">
                    {r.difference_kobo !== undefined ? formatNaira(r.difference_kobo) : '—'}
                  </td>
                  <td className="px-5 py-3.5 text-[12px] text-slate-400">{formatDateTime(r.started_at)}</td>
                  <td className="px-5 py-3.5 text-right text-[12px] text-slate-400 font-mono">{r.duration_ms ? `${r.duration_ms}ms` : '—'}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <div className="bg-info-bg border border-blue-100 rounded-2xl p-5 mt-6 text-[13px] text-navy-950 leading-relaxed">
        <b>Why this matters:</b> The reconciliation job is LunCore's self-check — it independently verifies the trial balance
        and looks for entries stuck mid-flight. If a check ever fails, it's flagged here immediately rather than surfacing
        as a customer-facing discrepancy days later.
      </div>
    </DashboardLayout>
  );
}

function SummaryCard({ title, run, loading, render }: {
  title: string;
  run?: api.ReconciliationRun;
  loading: boolean;
  render: (run: api.ReconciliationRun) => React.ReactNode;
}) {
  return (
    <div className="bg-white border border-border rounded-2xl p-6 text-center">
      <div className="text-[12.5px] text-slate-500 font-medium mb-3">{title}</div>
      {loading ? (
        <div className="text-slate-300 text-sm py-2">Loading…</div>
      ) : !run ? (
        <div className="text-slate-300 text-sm py-2">No runs yet</div>
      ) : (
        <>
          {render(run)}
          <div className="text-[11px] text-slate-300 mt-2 font-mono">{formatDateTime(run.started_at)}</div>
        </>
      )}
    </div>
  );
}
