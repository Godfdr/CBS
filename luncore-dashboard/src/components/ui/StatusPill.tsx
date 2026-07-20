const STYLES: Record<string, string> = {
  SETTLED: 'bg-success-bg text-success',
  ACTIVE: 'bg-success-bg text-success',
  VERIFIED: 'bg-success-bg text-success',
  PASSED: 'bg-success-bg text-success',
  PENDING: 'bg-warning-bg text-warning',
  PROCESSING: 'bg-info-bg text-info',
  INSTRUCTED: 'bg-info-bg text-info',
  FROZEN: 'bg-warning-bg text-warning',
  FAILED: 'bg-danger-bg text-danger',
  REJECTED: 'bg-danger-bg text-danger',
  CLOSED: 'bg-slate-100 text-slate-500',
  REVERSED: 'bg-slate-100 text-slate-500',
};

export default function StatusPill({ status }: { status: string }) {
  const style = STYLES[status.toUpperCase()] ?? 'bg-slate-100 text-slate-500';
  return (
    <span className={`inline-flex items-center gap-1.5 text-[11px] font-bold px-2.5 py-1 rounded-full uppercase tracking-wide ${style}`}>
      <span className="w-1.5 h-1.5 rounded-full bg-current" />
      {status}
    </span>
  );
}
