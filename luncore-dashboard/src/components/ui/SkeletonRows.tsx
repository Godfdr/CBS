// Standardized loading placeholder — replaces plain "Loading…" text so the
// screen visibly signals "fetching" rather than looking frozen.
export default function SkeletonRows({ rows = 3, compact }: { rows?: number; compact?: boolean }) {
  return (
    <div className="space-y-3" role="status" aria-label="Loading">
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className={`bg-slate-100 rounded animate-pulse ${compact ? 'h-8' : 'h-10'}`} />
      ))}
    </div>
  );
}

export function SkeletonTableRows({ colCount, rows = 4 }: { colCount: number; rows?: number }) {
  return (
    <>
      {Array.from({ length: rows }).map((_, r) => (
        <tr key={r} role="status" aria-label={r === 0 ? 'Loading' : undefined}>
          {Array.from({ length: colCount }).map((_, c) => (
            <td key={c} className="px-5 py-3.5">
              <div className="h-3.5 bg-slate-100 rounded animate-pulse" style={{ width: `${55 + ((r * 13 + c * 7) % 35)}%` }} />
            </td>
          ))}
        </tr>
      ))}
    </>
  );
}
