'use client';

import { AlertCircle, Loader2, X } from 'lucide-react';
import { useEffect, useId, useRef, useState, type ComponentProps, type ReactNode } from 'react';

const control =
  'block w-full rounded-lg border border-gray-300 bg-white px-3 py-2.5 text-gray-900 focus:border-blue-600 focus:outline-none focus:ring-2 focus:ring-blue-200 disabled:bg-gray-100';

const buttonStyles = {
  primary: 'bg-blue-600 text-white hover:bg-blue-700',
  secondary: 'border border-gray-300 bg-white text-gray-800 hover:bg-gray-50',
  danger: 'bg-red-600 text-white hover:bg-red-700',
};

export function Button({ variant = 'primary', busy, className = '', children, ...p }: ComponentProps<'button'> & { variant?: keyof typeof buttonStyles; busy?: boolean }) {
  return (
    <button type="button" {...p} disabled={busy || p.disabled}
      className={`inline-flex min-h-10 items-center justify-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-600 disabled:cursor-not-allowed disabled:opacity-50 ${buttonStyles[variant]} ${className}`}>
      {busy && <Loader2 className="h-4 w-4 animate-spin" />}
      {children}
    </button>
  );
}

export function Field({ label, hint, ...p }: { label: string; hint?: string } & ComponentProps<'input'>) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id} className="mb-1 block text-sm font-medium text-gray-700">{label}</label>
      <input id={id} aria-describedby={hint ? id + 'h' : undefined} {...p} className={control} />
      {hint && <p id={id + 'h'} className="mt-1 text-xs text-gray-600">{hint}</p>}
    </div>
  );
}

export const MoneyField = (p: ComponentProps<typeof Field>) => <Field inputMode="decimal" autoComplete="off" {...p} label={`${p.label} (MZN)`} />;

export function Select({ label, children, ...p }: { label: string } & ComponentProps<'select'>) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id} className="mb-1 block text-sm font-medium text-gray-700">{label}</label>
      <select id={id} {...p} className={control}>{children}</select>
    </div>
  );
}

export function Check({ label, ...p }: { label: string } & ComponentProps<'input'>) {
  return (
    <label className="flex min-h-10 items-center gap-2 text-sm text-gray-800">
      <input type="checkbox" {...p} className="h-4 w-4 accent-blue-600" />
      {label}
    </label>
  );
}

export function ErrorBox({ children, retry }: { children?: ReactNode; retry?: () => void }) {
  if (!children) return null;
  return (
    <div role="alert" className="flex items-start gap-3 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-800">
      <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
      <div className="min-w-0 break-words">{children}</div>
      {retry && <button onClick={retry} className="ml-auto shrink-0 font-medium underline">Tentar novamente</button>}
    </div>
  );
}

export function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    d?.showModal();
    return () => d?.close();
  }, []);
  return (
    <dialog ref={ref} aria-label={title} onCancel={(e) => { e.preventDefault(); onClose(); }}
      className="m-auto max-h-[90dvh] w-[min(36rem,calc(100vw-2rem))] overflow-y-auto rounded-xl bg-white p-6 text-gray-900 shadow-xl backdrop:bg-black/50">
      <div className="mb-5 flex items-center justify-between gap-4">
        <h2 className="text-lg font-semibold">{title}</h2>
        <button type="button" onClick={onClose} aria-label="Fechar" className="rounded p-2 text-gray-500 hover:bg-gray-100"><X className="h-5 w-5" /></button>
      </div>
      {children}
    </dialog>
  );
}

/** Formulário em janela: trata envio, erro e fecho. onSubmit lança um erro para o mostrar. */
export function FormModal({ title, submit = 'Guardar', danger, onClose, onSubmit, children }: {
  title: string; submit?: string; danger?: boolean; onClose: () => void; onSubmit: (f: FormData) => Promise<unknown>; children: ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  return (
    <Modal title={title} onClose={() => !busy && onClose()}>
      <form className="space-y-4" onSubmit={async (e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        setBusy(true);
        setError('');
        try {
          await onSubmit(data);
          onClose();
        } catch (err) {
          setError((err as Error).message);
          setBusy(false);
        }
      }}>
        {children}
        <ErrorBox>{error}</ErrorBox>
        <div className="flex justify-end gap-3 pt-2">
          <Button variant="secondary" onClick={onClose} disabled={busy}>Voltar</Button>
          <Button type="submit" variant={danger ? 'danger' : 'primary'} busy={busy}>{submit}</Button>
        </div>
      </form>
    </Modal>
  );
}

export function PageHeader({ title, text, children }: { title: string; text?: ReactNode; children?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-2xl font-bold text-gray-900">{title}</h1>
        {text && <p className="mt-1 text-gray-600">{text}</p>}
      </div>
      <div className="flex flex-wrap gap-3">{children}</div>
    </div>
  );
}

const tones = { green: 'bg-green-100 text-green-800', gray: 'bg-gray-100 text-gray-700', red: 'bg-red-100 text-red-800', amber: 'bg-amber-100 text-amber-900', blue: 'bg-blue-100 text-blue-800' };
export const Badge = ({ tone, children }: { tone: keyof typeof tones; children: ReactNode }) => (
  <span className={`inline-block whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs font-medium ${tones[tone]}`}>{children}</span>
);
export const ActiveBadge = ({ active }: { active: boolean }) => <Badge tone={active ? 'green' : 'gray'}>{active ? 'Activo' : 'Inactivo'}</Badge>;

/** Tabela com estados de carregamento, erro e vazio. Colunas com "right" alinham números. */
export function Table<T>({ rows, cols, id, empty, load }: {
  rows: T[] | undefined; id: (r: T) => string; empty: string;
  cols: { head: string; right?: boolean; cell: (r: T) => ReactNode }[];
  load?: { error?: string; reload: () => void };
}) {
  if (!rows) {
    return load?.error ? <ErrorBox retry={load.reload}>{load.error}</ErrorBox>
      : <div role="status" className="flex justify-center p-12 text-gray-500"><Loader2 className="h-6 w-6 animate-spin" /><span className="sr-only">A carregar</span></div>;
  }
  return (
    <div className="space-y-3">
      <ErrorBox retry={load?.reload}>{load?.error}</ErrorBox>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-gray-300 bg-white p-10 text-center text-gray-600">{empty}</p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-gray-200 bg-white">
          <table className="w-full text-sm">
            <thead className="border-b border-gray-200 bg-gray-50 text-gray-600">
              <tr>{cols.map((c, i) => <th key={i} scope="col" className={`px-4 py-3 font-medium ${c.right ? 'text-right' : 'text-left'}`}>{c.head}</th>)}</tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {rows.map((r) => (
                <tr key={id(r)} className="hover:bg-gray-50">
                  {cols.map((c, i) => <td key={i} className={`px-4 py-3 align-middle ${c.right ? 'whitespace-nowrap text-right tabular-nums' : ''}`}>{c.cell(r)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

export const LinkButton = (p: ComponentProps<'button'>) => (
  <button type="button" {...p} className={`min-h-8 whitespace-nowrap rounded px-1 font-medium text-blue-700 hover:underline ${p.className ?? ''}`} />
);

export function Pager({ page, total, size, onPage }: { page: number; total: number; size: number; onPage: (p: number) => void }) {
  const last = Math.max(1, Math.ceil(total / size));
  return (
    <div className="mt-4 flex items-center justify-between gap-4 text-sm text-gray-600">
      <span>{total} registos · página {page} de {last}</span>
      <div className="flex gap-2">
        <Button variant="secondary" disabled={page <= 1} onClick={() => onPage(page - 1)}>Anterior</Button>
        <Button variant="secondary" disabled={page >= last} onClick={() => onPage(page + 1)}>Seguinte</Button>
      </div>
    </div>
  );
}
