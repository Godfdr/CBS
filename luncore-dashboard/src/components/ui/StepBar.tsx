export type StepState = 'done' | 'active' | 'pending';

export interface StepBarStep {
  label: string;
  state: StepState;
}

// Shared step indicator — covers both use cases that used to be
// hand-rolled per page: a wizard's "which step am I on" (Customers,
// Accounts, Transactions modals) and a record's status timeline
// ("Initiated -> Entries Posted -> Settled" on Transaction/Payment detail).
export default function StepBar({ steps }: { steps: StepBarStep[] }) {
  return (
    <div className="flex items-center">
      {steps.map((step, i) => (
        <div key={step.label} className="flex items-center flex-1 last:flex-none">
          <div className="flex items-center gap-2">
            <div
              className={`w-6.5 h-6.5 rounded-full flex items-center justify-center text-[11px] font-bold flex-shrink-0 ${
                step.state === 'done'
                  ? 'bg-success text-white'
                  : step.state === 'active'
                    ? 'bg-brand-600 text-white'
                    : 'bg-slate-200 text-slate-400'
              }`}
            >
              {step.state === 'done' ? '✓' : i + 1}
            </div>
            <span
              className={`text-[12px] font-semibold whitespace-nowrap ${
                step.state === 'pending' ? 'text-slate-400' : 'text-navy-950'
              }`}
            >
              {step.label}
            </span>
          </div>
          {i < steps.length - 1 && (
            <div className={`flex-1 h-[1.5px] mx-3 ${step.state === 'done' ? 'bg-success' : 'bg-slate-200'}`} />
          )}
        </div>
      ))}
    </div>
  );
}

// Builds steps for a linear wizard from a fixed label list + the current index.
export function wizardSteps(labels: string[], currentIndex: number): StepBarStep[] {
  return labels.map((label, i) => ({
    label,
    state: i < currentIndex ? 'done' : i === currentIndex ? 'active' : 'pending',
  }));
}

// Builds steps for a status timeline from a fixed label list + a "done up to" boolean array.
export function timelineSteps(entries: { label: string; done: boolean }[]): StepBarStep[] {
  return entries.map((e) => ({ label: e.label, state: e.done ? 'done' : 'pending' }));
}
