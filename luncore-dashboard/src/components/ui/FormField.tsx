import type { ReactNode } from 'react';

interface FormFieldProps {
  label: string;
  required?: boolean;
  error?: string;
  hint?: string;
  children: ReactNode;
}

// Shared form field wrapper: label + required-asterisk + input slot + inline
// error slot. Every wizard used to redefine its own "Field" component by
// hand, which is how the required-asterisk ended up inconsistent (some
// labels had "*", most didn't, none actually validated anything).
export default function FormField({ label, required, error, hint, children }: FormFieldProps) {
  return (
    <div>
      <label className="block text-[12.5px] font-semibold mb-1.5">
        {label}
        {required && <span className="text-danger ml-0.5" aria-hidden="true">*</span>}
      </label>
      {children}
      {error ? (
        <div className="text-[11.5px] text-danger mt-1.5 flex items-center gap-1">{error}</div>
      ) : hint ? (
        <div className="text-[11px] text-slate-400 mt-1.5">{hint}</div>
      ) : null}
    </div>
  );
}

export const inputClass = (hasError?: boolean) =>
  `w-full border rounded-lg px-3 py-2.5 text-[13.5px] bg-white focus:outline-none focus:ring-2 transition-colors ${
    hasError
      ? 'border-danger focus:ring-red-500/20 focus:border-danger'
      : 'border-border focus:ring-brand-500/30 focus:border-brand-500'
  }`;
