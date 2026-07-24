import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from 'react';
import { IconCheck, IconX, IconAlertTriangle } from './icons';

type ToastKind = 'success' | 'error' | 'info';

interface ToastItem {
  id: number;
  kind: ToastKind;
  message: string;
}

interface ToastContextValue {
  notify: (kind: ToastKind, message: string) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

const KIND_STYLES: Record<ToastKind, string> = {
  success: 'bg-navy-950 text-white',
  error: 'bg-danger text-white',
  info: 'bg-navy-950 text-white',
};

const KIND_ICONS: Record<ToastKind, ReactNode> = {
  success: <IconCheck size={15} />,
  error: <IconAlertTriangle size={15} />,
  info: <IconCheck size={15} />,
};

// App-wide confirmation feedback for actions that don't have their own
// modal success screen (approve/reject, freeze, quick actions) — without
// this, a click just... does something, with no visible confirmation.
export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const nextId = useRef(0);

  const notify = useCallback((kind: ToastKind, message: string) => {
    const id = nextId.current++;
    setToasts((prev) => [...prev, { id, kind, message }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 4000);
  }, []);

  return (
    <ToastContext.Provider value={{ notify }}>
      {children}
      <div className="fixed bottom-5 right-5 z-[100] flex flex-col gap-2 items-end" aria-live="polite">
        {toasts.map((t) => (
          <div
            key={t.id}
            role="status"
            className={`flex items-center gap-2.5 pl-3.5 pr-4 py-3 rounded-xl shadow-lg text-[13px] font-semibold ${KIND_STYLES[t.kind]}`}
          >
            <span className="flex-shrink-0">{KIND_ICONS[t.kind]}</span>
            {t.message}
            <button
              onClick={() => setToasts((prev) => prev.filter((x) => x.id !== t.id))}
              className="ml-1 opacity-60 hover:opacity-100"
              aria-label="Dismiss"
            >
              <IconX size={13} />
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast(): ToastContextValue {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error('useToast must be used within ToastProvider');
  return ctx;
}
