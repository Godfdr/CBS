import { type ButtonHTMLAttributes, forwardRef } from 'react';

type Variant = 'primary' | 'secondary' | 'danger' | 'ghost';
type Size = 'sm' | 'md';

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
}

const VARIANT_CLASSES: Record<Variant, string> = {
  primary: 'bg-brand-600 hover:bg-brand-500 text-white disabled:opacity-60',
  secondary: 'border border-border text-navy-950 hover:bg-surface disabled:opacity-60',
  danger: 'bg-danger hover:bg-red-700 text-white disabled:opacity-60',
  ghost: 'text-slate-500 hover:bg-surface hover:text-navy-950 disabled:opacity-50',
};

const SIZE_CLASSES: Record<Size, string> = {
  sm: 'text-xs px-3 py-2 rounded-lg',
  md: 'text-sm px-4 py-2.5 rounded-lg',
};

// Primary/secondary/danger/ghost button — the single source of button
// styling so "which action is primary on this page" reads consistently
// everywhere instead of every page reimplementing bg-brand-600 by hand.
const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = 'secondary', size = 'md', className = '', children, ...rest },
  ref
) {
  return (
    <button
      ref={ref}
      className={`inline-flex items-center justify-center gap-2 font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/40 focus-visible:ring-offset-1 ${VARIANT_CLASSES[variant]} ${SIZE_CLASSES[size]} ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
});

export default Button;
