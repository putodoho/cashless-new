'use client';

import { canManage, useUser } from '@/components/shell';
import { Badge, Button, ErrorBox, Field, FormModal, LinkButton, MoneyField, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { date, EVENT_STATUS, fromCents, money, percent, toCents, toLocalInput, toPercent } from '@/lib/format';
import { FeeFields, MethodChecks, readFees, readMethods } from '@/components/terms';
import type { Bar, CashList, Event, EventMethod, FeeType, Organizer, PaymentMethod, Terminal } from '@/lib/types';
import { Plus } from 'lucide-react';
import Link from 'next/link';
import { useState } from 'react';

type Action = { kind: 'new' } | { kind: 'edit' | 'submit' | 'open' | 'return' | 'activate' | 'close' | 'methods'; event: Event };

const pending = (e: Event) => e.status === 'draft' || e.status === 'submitted';
const feeText = (type: FeeType, value: number) => (type === 'percent' ? percent(value) : money(value));

export default function EventsPage() {
  const me = useUser();
  const admin = me.role === 'admin';
  const manage = canManage(me);
  const pass = me.free_pass;
  // Em gestão própria, o organizador trata do dinheiro dos eventos que abriu com esse plano.
  const runs = (e: Event) => admin || (me.role === 'organizer' && me.self_managed && e.self_managed);
  const load = useApi<{ events: Event[] }>('/events');
  const orgs = useApi<{ organizers: Organizer[] }>(admin ? '/organizers' : null);
  const [action, setAction] = useState<Action>();
  const close = () => setAction(undefined);
  const orgName = (id: string) => orgs.data?.organizers.find((o) => o.id === id)?.name ?? '—';

  return (
    <>
      <PageHeader title="Eventos" text={me.self_managed && pass ? 'Os eventos que criar ficam logo activos. As recargas, devoluções e o fecho são feitos por si.' : pass ? 'Os eventos que criar ficam logo activos. Associe-lhes bares, produtos, vendedores e terminais.' : manage && !admin ? 'Crie o evento, associe-lhe bares, produtos e vendedores, e envie-o para aprovação.' : undefined}>{manage && <Button onClick={() => setAction({ kind: 'new' })}><Plus className="h-4 w-4" />Novo evento</Button>}</PageHeader>
      <Table rows={load.data?.events} load={load} id={(e) => e.id} empty="Ainda não há eventos." cols={[
        { head: 'Evento', cell: (e) => (
          <>
            <span className="font-medium">{e.name}</span>{admin && e.self_managed && <> <Badge tone="green">Gestão própria</Badge></>}
            {e.status === 'draft' && e.review_note && <p className="mt-1 max-w-xs text-sm text-red-800">Devolvido pela Etickets: {e.review_note}</p>}
          </>
        ) },
        ...(admin ? [{ head: 'Organizador', cell: (e: Event) => orgName(e.organizer_id) }] : []),
        { head: 'Início e fim', cell: (e) => <span className="whitespace-nowrap">{date(e.starts_at)}<br />{date(e.closed_at ?? e.ends_at)}</span> },
        { head: 'Taxa de devolução', cell: (e) => !admin && pending(e) ? 'Por definir' : <>{feeText(e.fee_during_type, e.fee_during_value)} durante<br />{feeText(e.fee_after_type, e.fee_after_value)} depois</> },
        { head: 'Comissão', right: true, cell: (e) => pending(e) && !e.commission_bp ? 'Por definir' : percent(e.commission_bp) },
        { head: 'Estado', cell: (e) => <Badge tone={e.status === 'active' ? 'green' : e.status === 'submitted' ? 'amber' : e.status === 'draft' ? 'blue' : 'gray'}>{EVENT_STATUS[e.status]}</Badge> },
        ...(manage ? [{ head: '', cell: (e: Event) => (
          <div className="flex flex-wrap justify-end gap-x-3">
            {(admin || e.status === 'draft' || (pass && e.status !== 'closed')) && <LinkButton onClick={() => setAction({ kind: 'edit', event: e })}>Editar</LinkButton>}
            {!admin && !pass && e.status === 'draft' && <LinkButton onClick={() => setAction({ kind: 'submit', event: e })}>Enviar para aprovação</LinkButton>}
            {runs(e) && (admin || e.status !== 'closed') && <LinkButton onClick={() => setAction({ kind: 'methods', event: e })}>Pagamentos</LinkButton>}
            {runs(e) && e.status !== 'closed' && <Link href={`/dashboard/terminals?event=${e.id}`} className="flex min-h-8 items-center px-1 font-medium text-blue-700 hover:underline">Terminais</Link>}
            {admin && e.status === 'submitted' && <LinkButton onClick={() => setAction({ kind: 'return', event: e })}>Devolver</LinkButton>}
            {admin && pending(e) && <LinkButton onClick={() => setAction({ kind: 'activate', event: e })}>{e.status === 'submitted' ? 'Rever e aprovar' : 'Activar'}</LinkButton>}
            {pass && pending(e) && <LinkButton onClick={() => setAction({ kind: 'open', event: e })}>Activar</LinkButton>}
            {runs(e) && e.status === 'active' && <LinkButton onClick={() => setAction({ kind: 'close', event: e })}>Fechar evento</LinkButton>}
          </div>
        ) }] : []),
      ]} />
      {action?.kind === 'new' && <EventForm admin={admin} pass={pass} own={me.self_managed} organizers={orgs.data?.organizers ?? []} onClose={close} onSaved={load.reload} />}
      {action?.kind === 'edit' && <EventForm admin={admin} pass={pass} own={false} event={action.event} organizers={[]} onClose={close} onSaved={load.reload} />}
      {action?.kind === 'methods' && <Methods event={action.event} onClose={close} />}
      {action?.kind === 'activate' && (
        <Approve event={action.event} onClose={close} onSaved={load.reload} />
      )}
      {action?.kind === 'submit' && (
        <FormModal title={`Enviar ${action.event.name}`} submit="Enviar" onClose={close}
          onSubmit={async () => { await api('POST', `/events/${action.event.id}/submit`); load.reload(); }}>
          <p>A Etickets vai rever o evento, definir taxas e comissão e preparar os terminais.</p>
          <p>Depois de enviar, já não pode mudar o nome nem as datas. Bares, produtos, preços e vendedores continuam nas suas mãos.</p>
        </FormModal>
      )}
      {action?.kind === 'open' && (
        <FormModal title={`Activar ${action.event.name}`} submit="Activar" onClose={close}
          onSubmit={async () => { await api('POST', `/events/${action.event.id}/activate`); load.reload(); }}>
          <p>O evento passa logo a aceitar recargas e vendas, com a comissão e as taxas que acordou com a Etickets.</p>
        </FormModal>
      )}
      {action?.kind === 'return' && (
        <FormModal title={`Devolver ${action.event.name}`} submit="Devolver" onClose={close}
          onSubmit={async (f) => { await api('POST', `/events/${action.event.id}/return`, { note: String(f.get('note')).trim() }); load.reload(); }}>
          <Field label="O que falta corrigir?" name="note" required maxLength={500} hint="O organizador vê esta mensagem." />
        </FormModal>
      )}
      {action?.kind === 'close' && (
        <FormModal title={`Fechar ${action.event.name}`} submit="Fechar definitivamente" danger onClose={close}
          onSubmit={async (f) => {
            if (String(f.get('name')).trim() !== action.event.name.trim()) throw new Error('O nome não coincide.');
            await api('POST', `/events/${action.event.id}/close`);
            load.reload();
          }}>
          <p>As vendas e recargas param de imediato e começa o prazo de {action.event.refund_window_hours} horas para devoluções. <strong>Não é possível reabrir.</strong></p>
          <OpenCash event={action.event} />
          <Field label={`Escreva "${action.event.name}" para confirmar`} name="name" required autoComplete="off" />
        </FormModal>
      )}
    </>
  );
}

/** Avisa que há operadores com dinheiro por contar. Não impede o fecho: as devoluções continuam. */
function OpenCash({ event }: { event: Event }) {
  const { data } = useApi<CashList>(`/cash-sessions?status=open&event_id=${event.id}`);
  if (!data?.total) return null;
  return (
    <p className="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
      {data.total === 1 ? 'Há 1 caixa aberta' : `Há ${data.total} caixas abertas`}: {data.operators.map((o) => o.name).join(', ')}. Podem continuar a devolver saldo, mas não se esqueça de as mandar fechar.
    </p>
  );
}

/** Mostra à Etickets o que o organizador preparou e o que ainda falta antes de abrir. */
function Approve({ event: e, onClose, onSaved }: { event: Event; onClose: () => void; onSaved: () => void }) {
  const bars = useApi<{ bars: Bar[] }>(`/bars?event_id=${e.id}`);
  const terminals = useApi<{ terminals: Terminal[] }>('/terminals');
  const methods = useApi<{ payment_methods: EventMethod[] }>(`/events/${e.id}/payment-methods`);
  const active = terminals.data?.terminals.filter((t) => t.active) ?? [];
  const assigned = (id: string) => active.filter((t) => t.bar_id === id).length;
  const missing = [
    ...(bars.data?.bars.length === 0 ? ['Não há bares neste evento.'] : []),
    ...(bars.data && terminals.data ? bars.data.bars.filter((b) => b.active && assigned(b.id) < Math.max(b.terminals_wanted, 1)).map((b) => `${b.name}: faltam terminais.`) : []),
    ...(terminals.data && !active.some((t) => t.event_id === e.id) ? ['Não há terminais de recarga.'] : []),
    ...(methods.data && !methods.data.payment_methods.some((m) => m.for_recharge) ? ['Não há métodos de pagamento para recargas.'] : []),
    ...(methods.data && !methods.data.payment_methods.some((m) => m.for_refund) ? ['Não há métodos de pagamento para devoluções.'] : []),
  ];
  return (
    <FormModal title={`Aprovar ${e.name}`} submit="Aprovar e abrir" onClose={onClose}
      onSubmit={async (f) => { await api('POST', `/events/${e.id}/activate`, { commission_bp: toPercent(String(f.get('commission'))) }); onSaved(); }}>
      <p className="text-sm text-gray-700">{date(e.starts_at)} até {date(e.ends_at)}</p>
      <ErrorBox>{bars.error || terminals.error || methods.error}</ErrorBox>
      {!!bars.data?.bars.length && (
        <ul className="divide-y divide-gray-100 rounded-lg border border-gray-200 text-sm">
          {bars.data.bars.map((b) => (
            <li key={b.id} className="flex justify-between gap-4 px-3 py-2"><span>{b.name}{!b.active && ' (inactivo)'}</span><span>{assigned(b.id)} de {b.terminals_wanted} terminais</span></li>
          ))}
        </ul>
      )}
      {missing.length > 0 && (
        <div className="rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900">
          <p className="font-medium">Ainda falta:</p>
          <ul className="list-disc pl-5">{missing.map((m) => <li key={m}>{m}</li>)}</ul>
          <p className="mt-1">Pode aprovar já e completar depois. <Link href={`/dashboard/terminals?event=${e.id}`} className="font-medium underline">Tratar dos terminais</Link></p>
        </div>
      )}
      <Field label="Comissão da Etickets sobre as vendas (%)" name="commission" inputMode="decimal" defaultValue={e.commission_bp ? fromCents(e.commission_bp) : ''} required hint="O organizador vê esta percentagem no resumo." />
      <p className="text-sm">Ao aprovar, os terminais deste evento passam logo a aceitar recargas e vendas.</p>
    </FormModal>
  );
}

function EventForm({ admin, pass, own, event: e, organizers, onClose, onSaved }: { admin: boolean; pass: boolean; own: boolean; event?: Event; organizers: Organizer[]; onClose: () => void; onSaved: () => void }) {
  // A comissão é sempre da Etickets; taxas e limites são de quem faz as recargas.
  const terms = admin || !!e?.self_managed;
  return (
    <FormModal title={e ? `Editar ${e.name}` : 'Novo evento'} onClose={onClose} onSubmit={async (f) => {
      const text = (k: string) => String(f.get(k));
      const basic = {
        name: text('name').trim(),
        starts_at: new Date(text('starts_at')).toISOString(),
        ends_at: new Date(text('ends_at')).toISOString(),
      };
      if (basic.ends_at <= basic.starts_at) throw new Error('O fim deve ser depois do início.');
      if (!terms) {
        await (e ? api('PATCH', `/events/${e.id}`, basic) : api('POST', '/events', basic));
        return onSaved();
      }
      const body = {
        ...basic,
        ...(f.has('commission') ? { commission_bp: toPercent(text('commission')) } : {}),
        max_recharge_cents: toCents(text('max_recharge')),
        ...readFees(f),
        pin_threshold_cents: toCents(text('pin_threshold')),
        no_pin_daily_limit_cents: toCents(text('no_pin_daily')),
        cancel_approval_cents: toCents(text('cancel_approval')),
        cancel_approval_minutes: Number(text('cancel_minutes')),
      };
      await (e ? api('PATCH', `/events/${e.id}`, body) : api('POST', '/events', { ...body, organizer_id: text('organizer_id') }));
      onSaved();
    }}>
      {!e && admin && (
        <Select label="Organizador" name="organizer_id" required defaultValue="">
          <option value="" disabled>Escolha</option>
          {organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
        </Select>
      )}
      <Field label="Nome" name="name" defaultValue={e?.name} required maxLength={150} />
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="Início" name="starts_at" type="datetime-local" defaultValue={e && toLocalInput(e.starts_at)} required />
        <Field label="Fim previsto" name="ends_at" type="datetime-local" defaultValue={e && toLocalInput(e.ends_at)} required />
      </div>
      {!terms && <p className="text-sm text-gray-700">{own ? 'O evento fica activo assim que guardar, com as suas taxas e métodos de pagamento habituais. Depois pode mudá-los em Editar e Pagamentos.' : pass ? (e ? 'As taxas e a comissão são as acordadas com a Etickets.' : 'O evento fica activo assim que guardar, com as taxas e a comissão acordadas com a Etickets.') : 'As taxas, os limites e a comissão são definidos pela Etickets na aprovação.'}</p>}
      {terms && (
        <>
          {admin && <Field label="Comissão da Etickets sobre as vendas (%)" name="commission" inputMode="decimal" defaultValue={fromCents(e?.commission_bp ?? 0)} disabled={e?.status === 'closed'} required />}
          <h3 className="border-t border-gray-200 pt-4 font-semibold">Devoluções</h3>
          <FeeFields value={e} />
          <h3 className="border-t border-gray-200 pt-4 font-semibold">Limites de segurança</h3>
          <MoneyField label="Recarga máxima" name="max_recharge" defaultValue={fromCents(e?.max_recharge_cents ?? 1000000)} required />
          <div className="grid gap-3 sm:grid-cols-2">
            <MoneyField label="Pedir PIN acima de" name="pin_threshold" defaultValue={fromCents(e?.pin_threshold_cents ?? 50000)} hint="Só em compras por QR ou número" required />
            <MoneyField label="Limite sem PIN em 24h" name="no_pin_daily" defaultValue={fromCents(e?.no_pin_daily_limit_cents ?? 100000)} hint="Por cartão, por QR ou número" required />
            <MoneyField label="Supervisor para cancelar acima de" name="cancel_approval" defaultValue={fromCents(e?.cancel_approval_cents ?? 100000)} required />
            <Field label="Supervisor para cancelar após (minutos)" name="cancel_minutes" type="number" min={0} defaultValue={e?.cancel_approval_minutes ?? 15} required />
          </div>
        </>
      )}
    </FormModal>
  );
}

function Methods({ event, onClose }: { event: Event; onClose: () => void }) {
  const all = useApi<{ payment_methods: PaymentMethod[] }>('/payment-methods');
  const current = useApi<{ payment_methods: EventMethod[] }>(`/events/${event.id}/payment-methods`);
  const ready = all.data && current.data;
  return (
    <FormModal title={`Pagamentos em ${event.name}`} onClose={onClose} onSubmit={async (f) => {
      if (!all.data || !current.data) throw new Error('Aguarde que a lista carregue.');
      const payment_methods = readMethods(f, all.data.payment_methods);
      await api('PUT', `/events/${event.id}/payment-methods`, { payment_methods });
    }}>
      <ErrorBox>{all.error || current.error}</ErrorBox>
      {!ready && !all.error && !current.error && <p role="status">A carregar…</p>}
      {ready && <MethodChecks all={all.data!.payment_methods} chosen={current.data!.payment_methods} />}
    </FormModal>
  );
}
