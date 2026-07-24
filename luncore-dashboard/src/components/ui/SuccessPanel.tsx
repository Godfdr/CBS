import type { ReactNode } from 'react';
import { IconCheck } from './icons';

// The "operation completed" screen shown inside wizards after a create/
// transfer/payment succeeds — was copy-pasted with the same checkmark
// markup in every wizard (Customers, Accounts, Transactions, Payments).
export default function SuccessPanel({ title, headline, subline, children }: {
  title: string;
  headline?: ReactNode;
  subline?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="text-center py-10">
      <div className="w-14 h-14 rounded-full bg-success-bg text-success flex items-center justify-center mx-auto mb-4">
        <IconCheck size={28} />
      </div>
      <h3 className="text-lg font-bold mb-1">{title}</h3>
      {headline && <div className="text-xl font-bold font-mono text-brand-600 mb-1">{headline}</div>}
      {subline && <div className="text-xs text-slate-400 mb-6">{subline}</div>}
      {children}
    </div>
  );
}
