'use client';

import { canManage, useUser } from '@/components/shell';
import { EventSelect, OrganizerSelect, useOwners } from '@/components/scope';
import { ActiveBadge, Button, Check, Field, FormModal, LinkButton, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import type { Bar } from '@/lib/types';
import { Plus } from 'lucide-react';
import Link from 'next/link';
import { useState } from 'react';

export default function BarsPage() {
  const me = useUser();
  const admin = me.role === 'admin';
  const manage = canManage(me);
  const load = useApi<{ bars: Bar[] }>('/bars');
  const owners = useOwners();
  const [filter, setFilter] = useState({ org: '', event: '' });
  const rows = load.data?.bars.filter((r) => (!filter.org || r.organizer_id === filter.org) && (!filter.event || r.event_id === filter.event));
  const [form, setForm] = useState<Bar | 'new'>();
  const [org, setOrg] = useState('');
  const b = form === 'new' ? undefined : form;
  const owner = b?.organizer_id ?? me.organizer_id ?? org;
  // Um bar só pode trabalhar em eventos do mesmo organizador que ainda não fecharam.
  const choices = owners.events.filter((e) => e.organizer_id === owner && (e.status !== 'closed' || e.id === b?.event_id));

  return (
    <>
      <PageHeader title="Bares" text="Abra um bar para gerir produtos, preços e vendedores.">
        {manage && <Button onClick={() => { setOrg(filter.org); setForm('new'); }}><Plus className="h-4 w-4" />Novo bar</Button>}
      </PageHeader>
      <div className="mb-4 grid max-w-2xl gap-3 sm:grid-cols-2">
        <OrganizerSelect owners={owners} value={filter.org} onChange={(id) => setFilter({ org: id, event: '' })} />
        <EventSelect owners={owners} org={filter.org} value={filter.event} onChange={(id) => setFilter({ ...filter, event: id })} />
      </div>
      <Table rows={rows} load={load} id={(r) => r.id} empty="Nenhum bar aqui." cols={[
        { head: 'Bar', cell: (r) => <Link href={`/dashboard/bars/${r.id}`} className="font-medium text-blue-700 hover:underline">{r.name}</Link> },
        ...(admin ? [{ head: 'Organizador', cell: (r: Bar) => owners.organizer(r.organizer_id)?.name ?? '—' }] : []),
        { head: 'Evento', cell: (r) => owners.event(r.event_id)?.name ?? 'Sem evento' },
        { head: 'Estado', cell: (r) => <ActiveBadge active={r.active} /> },
        ...(manage ? [{ head: '', cell: (r: Bar) => <LinkButton onClick={() => setForm(r)}>Editar</LinkButton> }] : []),
      ]} />
      {form && (
        <FormModal title={b ? `Editar ${b.name}` : 'Novo bar'} onClose={() => setForm(undefined)} onSubmit={async (f) => {
          const name = String(f.get('name')).trim();
          const event_id = String(f.get('event_id')) || null;
          const terminals_wanted = Number(f.get('terminals_wanted'));
          await (b ? api('PATCH', `/bars/${b.id}`, { name, terminals_wanted, active: f.has('active'), ...(event_id ? { event_id } : { remove_event: true }) })
            : api('POST', '/bars', { name, event_id, terminals_wanted, ...(admin ? { organizer_id: org } : {}) }));
          load.reload();
        }}>
          {!b && admin && (
            <Select label="Organizador" value={org} onChange={(e) => setOrg(e.target.value)} required>
              <option value="" disabled>Escolha</option>
              {owners.organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
            </Select>
          )}
          <Field label="Nome" name="name" defaultValue={b?.name} required maxLength={100} />
          <Select key={owner} label="Evento" name="event_id" defaultValue={b?.event_id ?? filter.event}>
            <option value="">Sem evento</option>
            {choices.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}
          </Select>
          <Field label="Terminais necessários" name="terminals_wanted" type="number" min={0} max={100} defaultValue={b?.terminals_wanted ?? 1} required hint={me.free_pass ? 'Para a Etickets saber quantos lhe entregar.' : 'Os terminais são preparados pela Etickets.'} />
          {b && <Check label="Activo" name="active" defaultChecked={b.active} />}
        </FormModal>
      )}
    </>
  );
}
