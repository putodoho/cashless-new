'use client';

import { EventSelect, OrganizerSelect, useOwners, type Owners } from '@/components/scope';
import { ActiveBadge, Button, Check, ErrorBox, Field, FormModal, LinkButton, Modal, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { date } from '@/lib/format';
import type { Bar, Terminal } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useSearchParams } from 'next/navigation';
import { Suspense, useState } from 'react';

const TYPES = { sales: 'Vendas', recharge: 'Recargas' };

export default function TerminalsPage() {
  return <Suspense><Terminals /></Suspense>;
}

function Terminals() {
  const linked = useSearchParams().get('event') ?? '';
  const load = useApi<{ terminals: Terminal[] }>('/terminals');
  const bars = useApi<{ bars: Bar[] }>('/bars');
  const owners = useOwners();
  const [pick, setPick] = useState<{ org: string; event: string }>();
  const [form, setForm] = useState<Terminal | 'new'>();
  const [activate, setActivate] = useState<Terminal>();
  const [code, setCode] = useState<{ terminal: string; activation_code: string; expires_at: string }>();

  // Vindo da página Eventos, abre já filtrado por esse evento.
  const { org, event } = pick ?? { org: owners.event(linked)?.organizer_id ?? '', event: owners.event(linked) ? linked : '' };
  const place = (t: Terminal) => {
    const bar = bars.data?.bars.find((b) => b.id === t.bar_id);
    const ev = owners.event(bar ? bar.event_id : t.event_id);
    return { bar, ev, org: t.organizer_id };
  };
  const ready = owners.ready && bars.data;
  const rows = ready && load.data?.terminals.filter((t) => {
    const p = place(t);
    return org === 'none' ? !p.org : (!org || p.org === org) && (!event || p.ev?.id === event);
  });

  return (
    <>
      <PageHeader title="Terminais" text="Cada aparelho é activado uma vez com um código.">
        <Button onClick={() => setForm('new')} disabled={!ready}><Plus className="h-4 w-4" />Novo terminal</Button>
      </PageHeader>
      <div className="mb-4 grid max-w-2xl gap-3 sm:grid-cols-2">
        <Select label="Organizador" value={org} onChange={(e) => setPick({ org: e.target.value, event: '' })}>
          <option value="">Todos</option>
          <option value="none">Por associar</option>
          {owners.organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
        </Select>
        <EventSelect owners={owners} org={org === 'none' ? '' : org} value={event} onChange={(id) => setPick({ org, event: id })} />
      </div>
      <ErrorBox>{owners.error || bars.error}</ErrorBox>
      <Table rows={rows || undefined} load={load} id={(r) => r.id} empty="Nenhum terminal aqui." cols={[
        { head: 'Terminal', cell: (r) => <span className="font-medium">{r.code}</span> },
        { head: 'Tipo', cell: (r) => TYPES[r.type] },
        { head: 'Organizador', cell: (r) => owners.organizer(place(r).org)?.name ?? 'Por associar' },
        { head: 'Evento', cell: (r) => place(r).ev?.name ?? '—' },
        { head: 'Bar', cell: (r) => place(r).bar?.name ?? (r.type === 'sales' && r.organizer_id ? <span className="text-gray-600">Por escolher</span> : '—') },
        { head: 'Último contacto', cell: (r) => (r.last_seen_at ? date(r.last_seen_at) : 'Nunca') },
        { head: 'Estado', cell: (r) => <ActiveBadge active={r.active} /> },
        { head: '', cell: (r) => (
          <div className="flex flex-wrap justify-end gap-x-3">
            <LinkButton onClick={() => setForm(r)}>Editar</LinkButton>
            {r.active && <LinkButton onClick={() => setActivate(r)}>Gerar código</LinkButton>}
          </div>
        ) },
      ]} />
      {form && ready && (
        <TerminalForm owners={owners} bars={bars.data!.bars} terminals={load.data?.terminals ?? []} terminal={form === 'new' ? undefined : form}
          start={form === 'new' ? { org: org === 'none' ? '' : org, event } : { org: place(form).org ?? '', event: place(form).ev?.id ?? (form.bar_id ? 'none' : '') }}
          onClose={() => setForm(undefined)} onSaved={load.reload} />
      )}
      {activate && (
        <FormModal title={`Activar ${activate.code}`} submit="Gerar código" onClose={() => setActivate(undefined)} onSubmit={async () => {
          const r = await api<{ activation_code: string; expires_at: string }>('POST', `/terminals/${activate.id}/activation-code`);
          setCode({ ...r, terminal: activate.code });
        }}>
          <p>O código serve uma vez. Se este terminal já estiver activo noutro aparelho, esse aparelho deixa de funcionar quando o código for usado.</p>
        </FormModal>
      )}
      {code && (
        <Modal title={`Código para ${code.terminal}`} onClose={() => setCode(undefined)}>
          <p className="select-all rounded-lg bg-gray-100 p-6 text-center font-mono text-3xl font-bold tracking-widest">{code.activation_code}</p>
          <p className="mt-4 text-sm text-gray-700">Válido até {date(code.expires_at)}. Não volta a ser mostrado.</p>
        </Modal>
      )}
    </>
  );
}

/** Associa por passos: organizador, evento e, nas vendas, o bar. Mudar um passo limpa os seguintes. */
function TerminalForm({ owners, bars, terminals, terminal: t, start, onClose, onSaved }: {
  owners: Owners; bars: Bar[]; terminals: Terminal[]; terminal?: Terminal;
  start: { org: string; event: string }; onClose: () => void; onSaved: () => void;
}) {
  const [type, setType] = useState<Terminal['type']>(t?.type ?? 'sales');
  const [org, setOrg] = useState(start.org);
  const [event, setEvent] = useState(start.event);
  const [bar, setBar] = useState(t?.bar_id ?? '');
  const linked = !!t?.organizer_id;
  const sales = type === 'sales';
  const choices = bars.filter((b) => b.organizer_id === org && (event === 'none' ? !b.event_id : b.event_id === event) && (b.active || b.id === t?.bar_id));
  const count = (id: string) => terminals.filter((x) => x.active && x.bar_id === id).length;

  return (
    <FormModal title={t ? `Editar ${t.code}` : 'Novo terminal'} onClose={onClose} onSubmit={async (f) => {
      const target = sales ? bar : event;
      if (sales && event && !bar) throw new Error('Escolha o bar, ou deixe o evento por escolher.');
      const body = target ? { [sales ? 'bar_id' : 'event_id']: target } : org ? { organizer_id: org } : {};
      await (t ? api('PATCH', `/terminals/${t.id}`, { ...body, active: f.has('active') }) : api('POST', '/terminals', { ...body, code: f.get('code'), type }));
      onSaved();
    }}>
      {!t && (
        <>
          <Field label="Número do terminal" name="code" placeholder="T-014" required maxLength={30} />
          <Select label="Tipo" value={type} onChange={(e) => { setType(e.target.value as Terminal['type']); setBar(''); if (event === 'none') setEvent(''); }}>
            <option value="sales">Vendas</option>
            <option value="recharge">Recargas</option>
          </Select>
        </>
      )}
      <OrganizerSelect owners={owners} value={org} all={linked ? 'Escolha' : 'Associar depois'} required={linked} onChange={(id) => { setOrg(id); setEvent(''); setBar(''); }} />
      <EventSelect owners={owners} org={org} value={event} all="Escolher depois" none={sales ? 'Bares sem evento' : undefined}
        only={(e) => e.status !== 'closed' || e.id === start.event} onChange={(id) => { setEvent(id); setBar(''); }} />
      {sales && (
        <Select label="Bar" value={bar} onChange={(e) => setBar(e.target.value)} disabled={!event} required={!!event}>
          <option value="" disabled={!!event}>{event ? 'Escolha' : 'Escolha primeiro o evento'}</option>
          {choices.map((b) => <option key={b.id} value={b.id}>{b.name} · {count(b.id)} de {b.terminals_wanted} terminais</option>)}
        </Select>
      )}
      {sales && org && !event && <p className="text-sm text-gray-700">{owners.organizer(org)?.free_pass ? 'O organizador tem livre passe: ele próprio escolhe o bar.' : 'O terminal fica reservado para este organizador, ainda sem bar.'}</p>}
      {sales && event && choices.length === 0 && <p className="text-sm text-gray-700">Este evento ainda não tem bares.</p>}
      {t && <Check label="Activo (desactivar revoga o aparelho; voltar a usá-lo exige um novo código)" name="active" defaultChecked={t.active} />}
    </FormModal>
  );
}
