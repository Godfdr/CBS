import type { ReactNode } from 'react';
import { IconInbox } from './icons';

interface EmptyStateProps {
  icon?: ReactNode;
  title: string;
  description?: ReactNode;
  action?: ReactNode;
  compact?: boolean;
}

// A designed "nothing here" state — icon + message (+ optional CTA) — used
// instead of a blank table body or a single line of gray text, so an empty
// list reads as "confirmed empty" rather than "still loading / broken".
export default function EmptyState({ icon, title, description, action, compact }: EmptyStateProps) {
  return (
    <div className={`text-center ${compact ? 'py-8' : 'py-14'}`}>
      <div className="w-11 h-11 rounded-full bg-surface text-slate-300 flex items-center justify-center mx-auto mb-3">
        {icon ?? <IconInbox size={20} />}
      </div>
      <div className="text-[13.5px] font-semibold text-slate-500">{title}</div>
      {description && <div className="text-[12px] text-slate-400 mt-1 max-w-xs mx-auto">{description}</div>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  );
}
