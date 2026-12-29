'use client';

import { useUser } from '@/components/shell';
import { ActiveBadge, Button, Check, Field, FormModal, LinkButton, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import type { Bar, Event, Organizer } from '@/lib/types';
import { Plus } from 'lucide-react';
import Link from 'next/link';
import { useState } from 'react';

export default function BarsPage() {
  const admin = useUser().role === 'admin';
  const load = useApi<{ bars: Bar[] }>('/bars');
  const events = useApi<{ events: Event[] }>('/events');
  const orgs = useApi<{ organizers: Organizer[] }>(admin ? '/organizers' : null);
  const [form, setForm] = useState<Bar | 'new'>();
  const [org, setOrg] = useState('');
  const b = form === 'new' ? undefined : form;
  const owner = b?.organizer_id ?? org;
  // Um bar só pode trabalhar em eventos do mesmo organizador que ainda não fecharam.
  const choices = events.data?.events.filter((e) => e.organizer_id === owner && (e.status !== 'closed' || e.id === b?.event_id)) ?? [];

  return (
    <>
      <PageHeader title="Bares" text="Abra um bar para gerir produtos, preços e vendedores.">
        {admin && <Button onClick={() => { setOrg(''); setForm('new'); }}><Plus className="h-4 w-4" />Novo bar</Button>}
      </PageHeader>
      <Table rows={load.data?.bars} load={load} id={(r) => r.id} empty="Ainda não há bares." cols={[
        { head: 'Bar', cell: (r) => <Link href={`/dashboard/bars/${r.id}`} className="font-medium text-blue-700 hover:underline">{r.name}</Link> },
        ...(admin ? [{ head: 'Organizador', cell: (r: Bar) => orgs.data?.organizers.find((o) => o.id === r.organizer_id)?.name ?? '—' }] : []),
        { head: 'Evento', cell: (r) => events.data?.events.find((e) => e.id === r.event_id)?.name ?? 'Sem evento' },
        { head: 'Estado', cell: (r) => <ActiveBadge active={r.active} /> },
        ...(admin ? [{ head: '', cell: (r: Bar) => <LinkButton onClick={() => setForm(r)}>Editar</LinkButton> }] : []),
      ]} />
      {form && (
        <FormModal title={b ? `Editar ${b.name}` : 'Novo bar'} onClose={() => setForm(undefined)} onSubmit={async (f) => {
          const name = String(f.get('name')).trim();
          const event_id = String(f.get('event_id')) || null;
          await (b ? api('PATCH', `/bars/${b.id}`, { name, active: f.has('active'), ...(event_id ? { event_id } : { remove_event: true }) })
            : api('POST', '/bars', { name, event_id, organizer_id: org }));
          load.reload();
        }}>
          {!b && (
            <Select label="Organizador" value={org} onChange={(e) => setOrg(e.target.value)} required>
              <option value="" disabled>Escolha</option>
              {orgs.data?.organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
            </Select>
          )}
          <Field label="Nome" name="name" defaultValue={b?.name} required maxLength={100} />
          <Select key={owner} label="Evento" name="event_id" defaultValue={b?.event_id ?? ''}>
            <option value="">Sem evento</option>
            {choices.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}
          </Select>
          {b && <Check label="Activo" name="active" defaultChecked={b.active} />}
        </FormModal>
      )}
    </>
  );
}
