export default function Pagination({ offset, limit, total, onPrev, onNext }: {
  offset: number;
  limit: number;
  total: number;
  onPrev: () => void;
  onNext: () => void;
}) {
  if (total === 0) return null;
  const start = offset + 1;
  const end = Math.min(offset + limit, total);
  return (
    <div className="flex items-center justify-between px-5 py-3.5 border-t border-slate-50 text-[12px] text-slate-400">
      <span>Showing {start}–{end} of {total}</span>
      <div className="flex gap-2">
        <button
          onClick={onPrev}
          disabled={offset === 0}
          className="px-3 py-1.5 rounded-lg border border-border font-semibold text-slate-600 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-surface focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/40"
        >
          Previous
        </button>
        <button
          onClick={onNext}
          disabled={end >= total}
          className="px-3 py-1.5 rounded-lg border border-border font-semibold text-slate-600 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-surface focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/40"
        >
          Next
        </button>
      </div>
    </div>
  );
}
