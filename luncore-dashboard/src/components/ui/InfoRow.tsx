import type { ReactNode } from 'react';

export default function InfoRow({ label, value, mono }: { label: string; value: ReactNode; mono?: boolean }) {
  return (
    <div className="flex justify-between py-2.5 border-b border-slate-50 last:border-0 text-[12.5px] gap-3">
      <span className="text-slate-500 flex-shrink-0">{label}</span>
      <span className={`font-semibold text-right truncate ${mono ? 'font-mono text-[11px]' : ''}`}>{value}</span>
    </div>
  );
}
