import { IconChevronDown } from './icons';

export type SortDir = 'asc' | 'desc';

export default function SortableHeader<K extends string>({ label, sortKey, activeKey, dir, onSort, align }: {
  label: string;
  sortKey: K;
  activeKey: K | null;
  dir: SortDir;
  onSort: (key: K) => void;
  align?: 'right';
}) {
  const active = activeKey === sortKey;
  return (
    <th className={`px-5 py-3 ${align === 'right' ? 'text-right' : 'text-left'}`}>
      <button
        onClick={() => onSort(sortKey)}
        className={`inline-flex items-center gap-1 hover:text-navy-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/40 rounded ${active ? 'text-navy-950' : ''}`}
      >
        {label}
        <IconChevronDown size={11} className={`transition-transform ${active && dir === 'asc' ? 'rotate-180' : ''} ${active ? 'opacity-100' : 'opacity-30'}`} />
      </button>
    </th>
  );
}
