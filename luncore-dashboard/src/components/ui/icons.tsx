// Shared icon set — every icon in the app should come from here so stroke
// width, sizing, and style stay identical across pages instead of drifting
// each time a page hand-rolls its own <svg>.

type IconProps = { size?: number; className?: string };

function base(size = 16) {
  return { width: size, height: size, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2 } as const;
}

export function IconGrid({ size, className }: IconProps) { return <svg {...base(size)} className={className}><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></svg>; }
export function IconUsers({ size, className }: IconProps) { return <svg {...base(size)} className={className}><rect x="2" y="6" width="20" height="14" rx="2"/><path d="M2 10h20"/></svg>; }
export function IconAccounts({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M3 21h18M5 21V7l7-4 7 4v14M9 9h1M9 13h1M14 9h1M14 13h1"/></svg>; }
export function IconTransactions({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M20 7h-9M14 17H5M17 21l3-4-3-4M7 3L4 7l3 4"/></svg>; }
export function IconPayments({ size, className }: IconProps) { return <svg {...base(size)} className={className}><rect x="1" y="4" width="22" height="16" rx="2"/><path d="M1 10h22"/></svg>; }
export function IconProducts({ size, className }: IconProps) { return <svg {...base(size)} className={className}><rect x="3" y="7" width="18" height="13" rx="2"/><path d="M16 3v4M8 3v4M3 11h18"/></svg>; }
export function IconLedger({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M12 20V10M18 20V4M6 20v-4"/></svg>; }
export function IconRecon({ size, className }: IconProps) { return <svg {...base(size)} className={className}><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/></svg>; }
export function IconApprovals({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M9 11l3 3L22 4"/><path d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11"/></svg>; }
export function IconSearch({ size, className }: IconProps) { return <svg {...base(size)} className={className}><circle cx="11" cy="11" r="8"/><path d="M21 21l-4.35-4.35"/></svg>; }
export function IconPlus({ size, className }: IconProps) { return <svg {...base(size)} className={className} strokeWidth={2.5}><path d="M12 5v14M5 12h14"/></svg>; }
export function IconTransfer({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M17 1l4 4-4 4M3 11V9a4 4 0 014-4h14M7 23l-4-4 4-4M21 13v2a4 4 0 01-4 4H3"/></svg>; }
export function IconSend({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M22 2L11 13M22 2l-7 20-4-9-9-4 20-7z"/></svg>; }
export function IconPerson({ size, className }: IconProps) { return <svg {...base(size)} className={className}><circle cx="12" cy="8" r="4"/><path d="M4 21v-1a6 6 0 0112 0v1"/></svg>; }
export function IconBuilding({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M3 21h18M5 21V7l7-4 7 4v14M9 9h1M9 13h1M14 9h1M14 13h1"/></svg>; }
export function IconCheck({ size, className }: IconProps) { return <svg {...base(size)} className={className} strokeWidth={3}><path d="M20 6L9 17l-5-5"/></svg>; }
export function IconClock({ size, className }: IconProps) { return <svg {...base(size)} className={className}><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/></svg>; }
export function IconX({ size, className }: IconProps) { return <svg {...base(size)} className={className} strokeWidth={2.5}><path d="M18 6L6 18M6 6l12 12"/></svg>; }
export function IconFlag({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M4 22V4a1 1 0 011-1h13.5a.5.5 0 01.4.8L15 9l3.9 5.2a.5.5 0 01-.4.8H5"/></svg>; }
export function IconChevronRight({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M9 18l6-6-6-6"/></svg>; }
export function IconChevronDown({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M6 9l6 6 6-6"/></svg>; }
export function IconAlertTriangle({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"/><path d="M12 9v4M12 17h.01"/></svg>; }
export function IconInbox({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.45 5.11L2 12v6a2 2 0 002 2h16a2 2 0 002-2v-6l-3.45-6.89A2 2 0 0016.76 4H7.24a2 2 0 00-1.79 1.11z"/></svg>; }
export function IconMenu({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M3 12h18M3 6h18M3 18h18"/></svg>; }
export function IconArrow({ size, className }: IconProps) { return <svg {...base(size)} className={className} strokeWidth={2.5}><path d="M5 12h14M13 6l6 6-6 6"/></svg>; }
export function IconShield({ size, className }: IconProps) { return <svg {...base(size)} className={className}><path d="M12 2l8 4v6c0 5-3.5 8-8 10-4.5-2-8-5-8-10V6l8-4z"/><path d="M9 12l2 2 4-4"/></svg>; }
