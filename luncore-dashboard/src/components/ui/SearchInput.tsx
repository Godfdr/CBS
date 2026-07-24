import { IconSearch } from './icons';

export default function SearchInput({ value, onChange, placeholder }: { value: string; onChange: (v: string) => void; placeholder: string }) {
  return (
    <div className="flex items-center gap-2 bg-white border border-border rounded-lg px-3 py-2.5 text-slate-400 text-[13px] flex-1 max-w-xs focus-within:ring-2 focus-within:ring-brand-500/30 focus-within:border-brand-500">
      <IconSearch size={14} />
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="flex-1 outline-none text-navy-950 placeholder:text-slate-400"
      />
    </div>
  );
}
