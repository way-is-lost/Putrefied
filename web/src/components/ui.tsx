import React, { useEffect } from 'react';
import { X } from 'lucide-react';

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: 'primary' | 'secondary' | 'ghost' | 'danger';
  size?: 'sm' | 'xs';
}

export function Button({
  variant = 'secondary',
  size = 'sm',
  className = '',
  children,
  ...rest
}: ButtonProps) {
  const sizing =
    size === 'xs'
      ? 'h-[26px] px-2 text-[12px] gap-1'
      : 'h-[30px] px-2.5 text-[12px] gap-1.5';

  const variantStyles: Record<NonNullable<ButtonProps['variant']>, string> = {
    primary:
      'bg-[var(--accent)] text-[var(--accent-fg)] border border-transparent hover:bg-[var(--accent-hover)] font-medium',
    secondary:
      'bg-[var(--bg-surface)] text-[var(--fg)] border border-[var(--border)] hover:bg-[var(--bg-hover)] font-medium',
    ghost:
      'bg-transparent text-[var(--fg-secondary)] border border-transparent hover:bg-[var(--bg-hover)] hover:text-[var(--fg)]',
    danger:
      'bg-[var(--err-tint)] text-[var(--err)] border border-[var(--err)]/30 hover:bg-[var(--err)]/20 font-medium',
  };

  return (
    <button
      {...rest}
      className={`inline-flex items-center justify-center rounded whitespace-nowrap transition-colors disabled:opacity-45 ${sizing} ${variantStyles[variant]} ${className}`}
    >
      {children}
    </button>
  );
}

export function Input({
  className = '',
  ...rest
}: React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      {...rest}
      className={`h-[30px] w-full rounded border border-[var(--border)] bg-[var(--bg-canvas)] px-2.5 text-[13px] text-[var(--fg)] placeholder:text-[var(--fg-muted)] focus:border-[var(--accent)] focus:outline-none ${className}`}
    />
  );
}

export function Select({
  className = '',
  children,
  ...rest
}: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      {...rest}
      className={`h-[30px] rounded border border-[var(--border)] bg-[var(--bg-canvas)] px-2 text-[13px] text-[var(--fg)] focus:border-[var(--accent)] focus:outline-none ${className}`}
    >
      {children}
    </select>
  );
}

export function Textarea({
  className = '',
  ...rest
}: React.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      {...rest}
      className={`w-full rounded border border-[var(--border)] bg-[var(--bg-canvas)] p-2.5 text-[12px] text-[var(--fg)] placeholder:text-[var(--fg-muted)] focus:border-[var(--accent)] focus:outline-none ${className}`}
    />
  );
}

export function PageHeader({
  title,
  meta,
  actions,
}: {
  title: React.ReactNode;
  meta?: React.ReactNode;
  actions?: React.ReactNode;
}) {
  return (
    <header className="sticky top-0 z-10 flex h-12 shrink-0 items-center justify-between gap-4 border-b border-[var(--border)] bg-[var(--bg-canvas)]/95 px-5 backdrop-blur-sm">
      <div className="flex min-w-0 items-center gap-3">
        <h1 className="truncate text-[14px] font-semibold tracking-[-0.01em] text-[var(--fg)]">
          {title}
        </h1>
        {meta && (
          <div className="hidden items-center gap-2 text-[12px] text-[var(--fg-muted)] sm:flex">
            {meta}
          </div>
        )}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
    </header>
  );
}

export interface MetricItem {
  label: string;
  value: string | number;
  sub?: string;
  tone?: 'default' | 'ok' | 'warn' | 'err';
}

export function MetricStrip({ items }: { items: MetricItem[] }) {
  const toneColor: Record<NonNullable<MetricItem['tone']>, string> = {
    default: 'var(--fg)',
    ok: 'var(--ok)',
    warn: 'var(--warn)',
    err: 'var(--err)',
  };

  return (
    <div
      className="grid border-b border-[var(--border)] bg-[var(--bg-rail)] divide-x divide-[var(--border-subtle)]"
      style={{ gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }}
    >
      {items.map((item) => (
        <div key={item.label} className="px-4 py-2.5 min-w-0">
          <div className="truncate text-[11px] font-medium uppercase tracking-[0.04em] text-[var(--fg-muted)]">
            {item.label}
          </div>
          <div className="mt-0.5 flex items-baseline gap-2">
            <span
              className="text-[18px] font-semibold leading-tight tabular-nums"
              style={{ color: toneColor[item.tone ?? 'default'] }}
            >
              {item.value}
            </span>
            {item.sub && (
              <span className="truncate text-[11px] text-[var(--fg-muted)] tabular-nums">
                {item.sub}
              </span>
            )}
          </div>
        </div>
      ))}
    </div>
  );
}

export function Tabs<T extends string>({
  value,
  onChange,
  items,
}: {
  value: T;
  onChange: (next: T) => void;
  items: { id: T; label: string; count?: number }[];
}) {
  return (
    <div className="flex items-center gap-5 border-b border-[var(--border)] px-5">
      {items.map((item) => {
        const active = item.id === value;
        return (
          <button
            key={item.id}
            type="button"
            onClick={() => onChange(item.id)}
            className={`relative py-2.5 text-[13px] transition-colors ${
              active
                ? 'font-medium text-[var(--fg)]'
                : 'text-[var(--fg-secondary)] hover:text-[var(--fg)]'
            }`}
          >
            <span>{item.label}</span>
            {item.count !== undefined && (
              <span className="ml-1.5 rounded bg-[var(--bg-inset)] px-1.5 py-0.5 text-[11px] text-[var(--fg-muted)] tabular-nums">
                {item.count}
              </span>
            )}
            {active && (
              <span
                className="absolute inset-x-0 bottom-0 h-[2px]"
                style={{ backgroundColor: 'var(--accent)' }}
              />
            )}
          </button>
        );
      })}
    </div>
  );
}

export function Modal({
  title,
  onClose,
  children,
  maxWidth = 'max-w-lg',
}: {
  title: string;
  onClose: () => void;
  children: React.ReactNode;
  maxWidth?: string;
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className={`w-full ${maxWidth} max-h-[90vh] flex flex-col rounded-md border border-[var(--border)] bg-[var(--bg-surface)] text-[var(--fg)] shadow-xl`}
      >
        <div className="flex h-11 shrink-0 items-center justify-between border-b border-[var(--border)] px-4">
          <h2 className="text-[13px] font-semibold">{title}</h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close modal"
            className="rounded p-1 text-[var(--fg-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--fg)]"
          >
            <X size={15} strokeWidth={1.6} />
          </button>
        </div>
        <div className="overflow-y-auto p-4">{children}</div>
      </div>
    </div>
  );
}

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="block space-y-1">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[12px] font-medium text-[var(--fg-secondary)]">{label}</span>
        {hint && <span className="text-[11px] text-[var(--fg-muted)]">{hint}</span>}
      </div>
      {children}
    </label>
  );
}

export function ErrorBanner({ message }: { message: string }) {
  return (
    <div
      className="rounded border px-3 py-2 text-[12px]"
      style={{
        backgroundColor: 'var(--err-tint)',
        borderColor: 'color-mix(in srgb, var(--err) 35%, transparent)',
        color: 'var(--err)',
      }}
    >
      {message}
    </div>
  );
}

export function EmptyState({
  message,
  action,
}: {
  message: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col items-center justify-center gap-2 py-10 text-center text-[13px] text-[var(--fg-muted)]">
      <span>{message}</span>
      {action}
    </div>
  );
}
