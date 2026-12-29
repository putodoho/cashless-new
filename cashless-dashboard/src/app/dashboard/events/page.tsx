'use client';

import { useUser } from '@/components/shell';
import { Badge, Button, Check, ErrorBox, Field, FormModal, LinkButton, MoneyField, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { date, EVENT_STATUS, fromCents, money, toCents, toLocalInput } from '@/lib/format';
import type { Event, EventMethod, FeeType, Organizer, PaymentMethod } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

type Action = { kind: 'new' } | { kind: 'edit' | 'activate' | 'close' | 'methods'; event: Event };

const feeText = (type: FeeType, value: number) => (type === 'percent' ? `${String(value / 100).replace('.', ',')}%` : money(value));

export default function EventsPage() {
  const admin = useUser().role === 'admin';
  const load = useApi<{ events: Event[] }>('/events');
  const orgs = useApi<{ organizers: Organizer[] }>(admin ? '/organizers' : null);
  const [action, setAction] = useState<Action>();
  const close = () => setAction(undefined);
  const orgName = (id: string) => orgs.data?.organizers.find((o) => o.id === id)?.name ?? '—';

  return (
    <>
      <PageHeader title="Eventos">{admin && <Button onClick={() => setAction({ kind: 'new' })}><Plus className="h-4 w-4" />Novo evento</Button>}</PageHeader>
      <Table rows={load.data?.events} load={load} id={(e) => e.id} empty="Ainda não há eventos." cols={[
        { head: 'Evento', cell: (e) => <span className="font-medium">{e.name}</span> },
        ...(admin ? [{ head: 'Organizador', cell: (e: Event) => orgName(e.organizer_id) }] : []),
        { head: 'Início', cell: (e) => date(e.starts_at) },
        { head: 'Fim', cell: (e) => date(e.closed_at ?? e.ends_at) },
        { head: 'Taxa de devolução', cell: (e) => `${feeText(e.fee_during_type, e.fee_during_value)} durante, ${feeText(e.fee_after_type, e.fee_after_value)} depois` },
        { head: 'Estado', cell: (e) => <Badge tone={e.status === 'active' ? 'green' : e.status === 'draft' ? 'blue' : 'gray'}>{EVENT_STATUS[e.status]}</Badge> },
        ...(admin ? [{ head: '', cell: (e: Event) => (
          <div className="flex justify-end gap-3">
            <LinkButton onClick={() => setAction({ kind: 'edit', event: e })}>Editar</LinkButton>
            <LinkButton onClick={() => setAction({ kind: 'methods', event: e })}>Pagamentos</LinkButton>
            {e.status === 'draft' && <LinkButton onClick={() => setAction({ kind: 'activate', event: e })}>Activar</LinkButton>}
            {e.status === 'active' && <LinkButton onClick={() => setAction({ kind: 'close', event: e })}>Fechar evento</LinkButton>}
          </div>
        ) }] : []),
      ]} />
      {action?.kind === 'new' && <EventForm organizers={orgs.data?.organizers ?? []} onClose={close} onSaved={load.reload} />}
      {action?.kind === 'edit' && <EventForm event={action.event} organizers={[]} onClose={close} onSaved={load.reload} />}
      {action?.kind === 'methods' && <Methods event={action.event} onClose={close} />}
      {action?.kind === 'activate' && (
        <FormModal title={`Activar ${action.event.name}`} submit="Activar" onClose={close}
          onSubmit={async () => { await api('POST', `/events/${action.event.id}/activate`); load.reload(); }}>
          <p>Os terminais deste evento passam a aceitar recargas e vendas.</p>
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
          <Field label={`Escreva "${action.event.name}" para confirmar`} name="name" required autoComplete="off" />
        </FormModal>
      )}
    </>
  );
}

function EventForm({ event: e, organizers, onClose, onSaved }: { event?: Event; organizers: Organizer[]; onClose: () => void; onSaved: () => void }) {
  const [during, setDuring] = useState<FeeType>(e?.fee_during_type ?? 'percent');
  const [after, setAfter] = useState<FeeType>(e?.fee_after_type ?? 'percent');
  const fee = (label: string, name: string, type: FeeType, setType: (t: FeeType) => void, value: number) => (
    <div className="grid grid-cols-2 gap-3">
      <Select label={label} value={type} onChange={(x) => setType(x.target.value as FeeType)}>
        <option value="percent">Percentagem</option>
        <option value="fixed">Valor fixo</option>
      </Select>
      {/* Percentagem e centavos usam a mesma escala: 10,00% = 1000 e 10,00 MZN = 1000. */}
      <Field label={type === 'percent' ? 'Taxa (%)' : 'Taxa (MZN)'} name={name} inputMode="decimal" defaultValue={fromCents(value)} required />
    </div>
  );
  return (
    <FormModal title={e ? `Editar ${e.name}` : 'Novo evento'} onClose={onClose} onSubmit={async (f) => {
      const text = (k: string) => String(f.get(k));
      const body = {
        name: text('name').trim(),
        starts_at: new Date(text('starts_at')).toISOString(),
        ends_at: new Date(text('ends_at')).toISOString(),
        max_recharge_cents: toCents(text('max_recharge')),
        refund_window_hours: Number(text('refund_window_hours')),
        fee_during_type: during, fee_during_value: toCents(text('fee_during')),
        fee_after_type: after, fee_after_value: toCents(text('fee_after')),
        pin_threshold_cents: toCents(text('pin_threshold')),
        no_pin_daily_limit_cents: toCents(text('no_pin_daily')),
        cancel_approval_cents: toCents(text('cancel_approval')),
        cancel_approval_minutes: Number(text('cancel_minutes')),
      };
      if (body.ends_at <= body.starts_at) throw new Error('O fim deve ser depois do início.');
      if ((during === 'percent' && body.fee_during_value > 10000) || (after === 'percent' && body.fee_after_value > 10000)) throw new Error('A taxa não pode passar de 100%.');
      await (e ? api('PATCH', `/events/${e.id}`, body) : api('POST', '/events', { ...body, organizer_id: text('organizer_id') }));
      onSaved();
    }}>
      {!e && (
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
      <h3 className="border-t border-gray-200 pt-4 font-semibold">Devoluções</h3>
      {fee('Taxa durante o evento', 'fee_during', during, setDuring, e?.fee_during_value ?? 0)}
      {fee('Taxa depois do evento', 'fee_after', after, setAfter, e?.fee_after_value ?? 0)}
      <Field label="Prazo depois do fecho (horas)" name="refund_window_hours" type="number" min={0} max={8760} defaultValue={e?.refund_window_hours ?? 12} required />
      <h3 className="border-t border-gray-200 pt-4 font-semibold">Limites de segurança</h3>
      <MoneyField label="Recarga máxima" name="max_recharge" defaultValue={fromCents(e?.max_recharge_cents ?? 1000000)} required />
      <div className="grid gap-3 sm:grid-cols-2">
        <MoneyField label="Pedir PIN acima de" name="pin_threshold" defaultValue={fromCents(e?.pin_threshold_cents ?? 50000)} hint="Só em compras por QR ou número" required />
        <MoneyField label="Limite sem PIN em 24h" name="no_pin_daily" defaultValue={fromCents(e?.no_pin_daily_limit_cents ?? 100000)} hint="Por cartão, por QR ou número" required />
        <MoneyField label="Supervisor para cancelar acima de" name="cancel_approval" defaultValue={fromCents(e?.cancel_approval_cents ?? 100000)} required />
        <Field label="Supervisor para cancelar após (minutos)" name="cancel_minutes" type="number" min={0} defaultValue={e?.cancel_approval_minutes ?? 15} required />
      </div>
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
      const payment_methods = all.data.payment_methods
        .map((m) => ({ payment_method_id: m.id, for_recharge: f.has(m.id + ':in'), for_refund: f.has(m.id + ':out') }))
        .filter((m) => m.for_recharge || m.for_refund);
      await api('PUT', `/events/${event.id}/payment-methods`, { payment_methods });
    }}>
      <ErrorBox>{all.error || current.error}</ErrorBox>
      {!ready && !all.error && !current.error && <p role="status">A carregar…</p>}
      {ready && all.data!.payment_methods.length === 0 && <p>Crie primeiro os métodos na página Pagamentos.</p>}
      {ready && all.data!.payment_methods.map((m) => {
        const c = current.data!.payment_methods.find((x) => x.payment_method_id === m.id);
        return (
          <fieldset key={m.id} className="flex flex-wrap items-center gap-x-6 border-b border-gray-100 pb-2">
            <legend className="float-left mr-auto font-medium">{m.name}{!m.active && ' (inactivo)'}</legend>
            <Check label="Recargas" name={m.id + ':in'} defaultChecked={c?.for_recharge} />
            <Check label="Devoluções" name={m.id + ':out'} defaultChecked={c?.for_refund} />
          </fieldset>
        );
      })}
    </FormModal>
  );
}
