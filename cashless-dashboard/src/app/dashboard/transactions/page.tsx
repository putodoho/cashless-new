'use client';

import { Badge, Field, LinkButton, Modal, PageHeader, Pager, Select, Table } from '@/components/ui';
import { useApi } from '@/lib/api';
import { date, money, TX_TYPES } from '@/lib/format';
import type { Bar, Event, Transaction } from '@/lib/types';
import { useState } from 'react';

const SIZE = 50;
const BY: Record<string, string> = { nfc: 'NFC', qr: 'QR', number: 'Número', transaction: 'Transacção' };

export default function TransactionsPage() {
  const events = useApi<{ events: Event[] }>('/events');
  const bars = useApi<{ bars: Bar[] }>('/bars');
  const [f, setF] = useState({ event_id: '', bar_id: '', type: '', from: '', to: '' });
  const [page, setPage] = useState(1);
  const [open, setOpen] = useState<Transaction>();
  const change = (k: keyof typeof f, v: string) => { setF({ ...f, [k]: v }); setPage(1); };

  const query = new URLSearchParams({ page: String(page), limit: String(SIZE) });
  for (const [k, v] of Object.entries(f)) if (v) query.set(k, k === 'from' || k === 'to' ? new Date(v).toISOString() : v);
  const load = useApi<{ transactions: Transaction[]; total: number }>(`/transactions?${query}`);

  return (
    <>
      <PageHeader title="Transacções" text="Só consulta. Os cancelamentos são feitos na aplicação de recargas." />
      <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
        <Select label="Evento" value={f.event_id} onChange={(e) => change('event_id', e.target.value)}>
          <option value="">Todos</option>
          {events.data?.events.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}
        </Select>
        <Select label="Bar" value={f.bar_id} onChange={(e) => change('bar_id', e.target.value)}>
          <option value="">Todos</option>
          {bars.data?.bars.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
        </Select>
        <Select label="Tipo" value={f.type} onChange={(e) => change('type', e.target.value)}>
          <option value="">Todos</option>
          {Object.entries(TX_TYPES).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </Select>
        <Field label="Desde" type="datetime-local" value={f.from} onChange={(e) => change('from', e.target.value)} />
        <Field label="Até" type="datetime-local" value={f.to} onChange={(e) => change('to', e.target.value)} />
      </div>
      <Table rows={load.data?.transactions} load={load} id={(t) => t.id} empty="Nenhuma transacção com estes filtros." cols={[
        { head: 'Data', cell: (t) => <span className="whitespace-nowrap">{date(t.created_at)}</span> },
        { head: 'Tipo', cell: (t) => <span className="flex flex-wrap gap-1">{TX_TYPES[t.type]}{t.reversed_by_id && <Badge tone="red">Cancelada</Badge>}</span> },
        { head: 'Cartão', cell: (t) => `•••• ${t.card_last4 ?? ''}` },
        { head: 'Bar', cell: (t) => t.bar_name || '—' },
        { head: 'Operador', cell: (t) => t.operator_name },
        { head: 'Terminal', cell: (t) => t.terminal_code },
        { head: 'Valor', right: true, cell: (t) => (t.delta_cents > 0 ? '+' : '−') + money(t.amount_cents) },
        { head: '', cell: (t) => <LinkButton onClick={() => setOpen(t)}>Ver</LinkButton> },
      ]} />
      {load.data && <Pager page={page} total={load.data.total} size={SIZE} onPage={setPage} />}
      {open && (
        <Modal title={TX_TYPES[open.type]} onClose={() => setOpen(undefined)}>
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
            {([
              ['Data', date(open.created_at)],
              ['Valor', money(open.amount_cents)],
              ['Taxa', open.fee_cents ? money(open.fee_cents) : ''],
              ['Entregue ao cliente', open.type === 'refund' ? money(open.amount_cents - open.fee_cents) : ''],
              ['Saldo depois', money(open.balance_after_cents)],
              ['Identificação', BY[open.identified_by]],
              ['Pagamento', open.method_name],
              ['Referência', open.reference],
              ['Motivo', open.reason],
              ['Cancela', open.reverses_id],
              ['Cancelada por', open.reversed_by_id],
              ['ID', open.id],
            ] as [string, string | null | undefined][]).filter(([, v]) => v).map(([k, v]) => (
              <div key={k} className="contents"><dt className="text-gray-600">{k}</dt><dd className="break-all">{v}</dd></div>
            ))}
          </dl>
          {!!open.items?.length && (
            <ul className="mt-5 divide-y divide-gray-100 border-t border-gray-200 text-sm">
              {open.items.map((i) => (
                <li key={i.product_id} className="flex justify-between gap-4 py-2"><span>{i.quantity} × {i.product_name}</span><span className="tabular-nums">{money(i.total_cents)}</span></li>
              ))}
            </ul>
          )}
        </Modal>
      )}
    </>
  );
}
