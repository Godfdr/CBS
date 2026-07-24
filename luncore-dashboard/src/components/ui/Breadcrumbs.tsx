import { Link } from 'react-router-dom';
import { IconChevronRight } from './icons';

export interface Crumb {
  label: string;
  to?: string;
  mono?: boolean;
}

// Always starts from "Home" (the role's dashboard) so a user can always
// tell where the current page sits in the nav tree, even mid-flow (e.g.
// inside a detail page reached from a list page).
export default function Breadcrumbs({ items }: { items: Crumb[] }) {
  const all: Crumb[] = [{ label: 'Home', to: '/dashboard' }, ...items];
  return (
    <nav className="flex items-center gap-1.5 text-xs text-slate-400 mb-2.5" aria-label="Breadcrumb">
      {all.map((item, i) => {
        const isLast = i === all.length - 1;
        return (
          <span key={`${item.label}-${i}`} className="flex items-center gap-1.5">
            {i > 0 && <IconChevronRight size={11} className="text-slate-300" />}
            {item.to && !isLast ? (
              <Link to={item.to} className="hover:text-brand-600 hover:underline">
                {item.label}
              </Link>
            ) : (
              <span className={`${isLast ? 'font-bold text-brand-600' : ''} ${item.mono ? 'font-mono' : ''}`}>
                {item.label}
              </span>
            )}
          </span>
        );
      })}
    </nav>
  );
}
