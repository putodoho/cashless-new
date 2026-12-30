'use client';

import { EventSelect, OrganizerSelect, useOwners } from '@/components/scope';
import { Badge, Button, ErrorBox, Field, FormModal, LinkButton, Modal, PageHeader, Pager, Select, Table } from '@/components/ui';
import { useUser } from '@/components/shell';
import { api, useApi } from '@/lib/api';
import { date, money, toCents } from '@/lib/format';
import type { CashList, CashOperator, CashSession } from '@/lib/types';
import Link from 'next/link';
import { useState } from 'react';

const SIZE = 50;

/** Falta a vermelho, sobra a amarelo; nunca se descontam uma na outra. */
function Difference({ missing, extra }: { missing: number; extra: number }) {
  if (!missing && !extra) return <Badge tone="green">Certo</Badge>;
  return (
    <span className="inline-flex flex-wrap justify-end gap-1">
      {missing > 0 && <Badge tone="red">Falta {money(missing)}</Badge>}
      {extra > 0 && <Badge tone="amber">Sobra {money(extra)}</Badge>}
    </span>
  );
}

export default function CashPage() {
  const owners = useOwners();
  const [f, setF] = useState({ organizer_id: '', event_id: '', operator_id: '', status: '' });
  const [page, setPage] = useState(1);
  const [open, setOpen] = useState<string>();
  const change = (k: keyof typeof f, v: string) => {
    setF({ ...f, ...(k === 'organizer_id' ? { event_id: '', operator_id: '' } : k === 'event_id' ? { operator_id: '' } : {}), [k]: v });
    setPage(1);
  };
  const query = new URLSearchParams({ page: String(page), limit: String(SIZE) });
  for (const [k, v] of Object.entries(f)) if (v) query.set(k, v);
  const load = useApi<CashList>(`/cash-sessions?${query}`);
  const operator = load.data?.operators.find((o) => o.id === f.operator_id);

  return (
    <>
      <PageHeader title="Caixas" text="O dinheiro que cada operador de recargas contou, comparado com o que devia ter." />
      <div className="mb-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        <OrganizerSelect owners={owners} value={f.organizer_id} onChange={(v) => change('organizer_id', v)} />
        <EventSelect owners={owners} org={f.organizer_id} value={f.event_id} onChange={(v) => change('event_id', v)} />
        <Select label="Estado" value={f.status} onChange={(e) => change('status', e.target.value)}>
          <option value="">Todas</option>
          <option value="open">Abertas</option>
          <option value="closed">Fechadas</option>
          <option value="different">Com diferenças</option>
        </Select>
      </div>

      <section className="mb-8">
        <div className="mb-3 flex flex-wrap items-center gap-3">
          <h2 className="text-lg font-semibold">Por operador</h2>
          {f.operator_id && <LinkButton onClick={() => change('operator_id', '')}>Mostrar todos</LinkButton>}
        </div>
        <Table<CashOperator> rows={load.data?.operators} load={load} id={(o) => o.id} empty="Nenhuma caixa com estes filtros." cols={[
          { head: 'Operador', cell: (o) => <span className="font-medium">{o.name}</span> },
          { head: 'Caixas', right: true, cell: (o) => o.sessions },
          { head: 'Abertas', right: true, cell: (o) => o.open },
          { head: 'Falta', right: true, cell: (o) => <span className={o.missing_cents ? 'font-medium text-red-800' : ''}>{money(o.missing_cents)}</span> },
          { head: 'Sobra', right: true, cell: (o) => money(o.extra_cents) },
          { head: '', cell: (o) => o.id !== f.operator_id && <LinkButton onClick={() => change('operator_id', o.id)}>Só este</LinkButton> },
        ]} />
      </section>

      {!!load.data?.total && (
        <section>
          <h2 className="mb-3 text-lg font-semibold">{operator ? `Caixas de ${operator.name}` : 'Todas as caixas'}</h2>
          <Table<CashSession> rows={load.data.cash_sessions} id={(s) => s.id} empty="" cols={[
            { head: 'Aberta', cell: (s) => <span className="whitespace-nowrap">{date(s.opened_at)}</span> },
            { head: 'Fechada', cell: (s) => (s.closed_at ? <span className="whitespace-nowrap">{date(s.closed_at)}</span> : <Badge tone="blue">Aberta</Badge>) },
            { head: 'Operador', cell: (s) => s.operator_name },
            { head: 'Terminal', cell: (s) => s.terminal_code },
            { head: 'Evento', cell: (s) => s.event_name },
            { head: 'Resultado', right: true, cell: (s) => (s.closed_at ? <Difference missing={s.missing_cents} extra={s.extra_cents} /> : '—') },
            { head: '', cell: (s) => <LinkButton onClick={() => setOpen(s.id)}>Ver</LinkButton> },
          ]} />
          <Pager page={page} total={load.data.total} size={SIZE} onPage={setPage} />
        </section>
      )}
      {open && <Detail id={open} onClose={() => setOpen(undefined)} onSaved={load.reload} />}
    </>
  );
}

function Detail({ id, onClose, onSaved }: { id: string; onClose: () => void; onSaved: () => void }) {
  const { data: s, error, reload } = useApi<CashSession>(`/cash-sessions/${id}`);
  const readOnly = useUser().role === 'organizer_viewer';
  const [action, setAction] = useState<'close' | 'review'>();
  const saved = () => { reload(); onSaved(); };

  if (s && action === 'close') return <CloseCash session={s} onClose={() => setAction(undefined)} onSaved={saved} />;
  if (s && action === 'review') {
    return (
      <FormModal title={`Observação à caixa de ${s.operator_name}`} onClose={() => setAction(undefined)}
        onSubmit={async (f) => { await api('POST', `/cash-sessions/${id}/review`, { note: String(f.get('note')).trim() }); saved(); }}>
        <p className="text-sm text-gray-600">Explique a diferença. Os valores contados não mudam.</p>
        <Field label="Observação" name="note" defaultValue={s.review_note} required maxLength={300} />
      </FormModal>
    );
  }
  return (
    <Modal title={s ? `Caixa de ${s.operator_name}` : 'Caixa'} onClose={onClose}>
      <ErrorBox retry={reload}>{error}</ErrorBox>
      {!s ? !error && <p role="status">A carregar…</p> : (
        <div className="space-y-5 text-sm">
          <p className="text-gray-600">{s.terminal_code} · {s.event_name}<br />{date(s.opened_at)} – {s.closed_at ? date(s.closed_at) : 'ainda aberta'}</p>
          {s.lines?.map((l) => {
            const rows: [string, number][] = [
              ...(l.is_cash ? [['Troco inicial', l.opening_cents] as [string, number]] : []),
              ['Recargas', l.recharged_cents], ['Devoluções pagas', -l.refunded_cents], ['Recargas canceladas', -l.reversed_cents],
            ];
            return (
              <div key={l.payment_method_id} className="rounded-lg border border-gray-200 p-4">
                <div className="mb-2 flex items-center justify-between gap-3">
                  <h3 className="font-semibold">{l.name}</h3>
                  {l.counted_cents !== null && <Difference missing={Math.max(0, l.expected_cents - l.counted_cents)} extra={Math.max(0, l.counted_cents - l.expected_cents)} />}
                </div>
                <dl className="space-y-1">
                  {rows.map(([k, v]) => <div key={k} className="flex justify-between gap-4 text-gray-600"><dt>{k}</dt><dd className="tabular-nums">{money(v || 0)}</dd></div>)}
                  <div className="flex justify-between gap-4 border-t border-gray-200 pt-1 font-medium"><dt>Devia ter</dt><dd className="tabular-nums">{money(l.expected_cents)}</dd></div>
                  {l.counted_cents !== null && <div className="flex justify-between gap-4 font-medium"><dt>Contou</dt><dd className="tabular-nums">{money(l.counted_cents)}</dd></div>}
                </dl>
              </div>
            );
          })}
          {s.closed_by && s.closed_by !== s.operator_id && <p><strong>Fechada no painel por {s.closed_by_name}:</strong> {s.close_note}</p>}
          {s.review_note && <p><strong>Observação de {s.reviewed_by_name}:</strong> {s.review_note}</p>}
          <div className="flex flex-wrap items-center justify-end gap-3">
            <Link href={`/dashboard/transactions?cash=${id}`} className="mr-auto font-medium text-blue-700 hover:underline">Ver movimentos</Link>
            {readOnly ? null : s.closed_at
              ? <Button variant="secondary" onClick={() => setAction('review')}>{s.review_note ? 'Mudar observação' : 'Escrever observação'}</Button>
              : <Button variant="danger" onClick={() => setAction('close')}>Fechar esta caixa</Button>}
          </div>
        </div>
      )}
    </Modal>
  );
}

/** Para quando o operador saiu sem fechar ou o terminal avariou. */
function CloseCash({ session: s, onClose, onSaved }: { session: CashSession; onClose: () => void; onSaved: () => void }) {
  return (
    <FormModal title={`Fechar a caixa de ${s.operator_name}`} submit="Fechar caixa" danger onClose={onClose} onSubmit={async (f) => {
      const counts = (s.lines ?? []).map((l) => {
        // Num método electrónico pode ter saído mais do que entrou.
        const text = String(f.get(l.payment_method_id)).trim().replace('−', '-');
        const minus = !l.is_cash && text.startsWith('-');
        return { payment_method_id: l.payment_method_id, counted_cents: toCents(minus ? text.slice(1) : text) * (minus ? -1 : 1) };
      });
      await api('POST', `/cash-sessions/${s.id}/close`, { counts, note: String(f.get('note')).trim() });
      onSaved();
    }}>
      <p>O normal é o operador fechar no terminal. Use isto só se ele saiu sem fechar ou se o terminal avariou. <strong>Não é possível corrigir depois.</strong></p>
      {s.lines?.map((l) => (
        <Field key={l.payment_method_id} label={`${l.name} contado (MZN)`} name={l.payment_method_id} inputMode="decimal" autoComplete="off" required
          hint={l.is_cash ? 'Todo o dinheiro da gaveta, incluindo o troco inicial.' : 'O que entrou menos o que saiu. Se saiu mais do que entrou, comece com −.'} />
      ))}
      <Field label="Motivo" name="note" required minLength={3} maxLength={300} />
    </FormModal>
  );
}
