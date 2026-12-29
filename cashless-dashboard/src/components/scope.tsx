'use client';

import { useApi } from '@/lib/api';
import { EVENT_STATUS } from '@/lib/format';
import type { Event, Organizer } from '@/lib/types';
import { useUser } from './shell';
import { Select } from './ui';

/**
 * Organizadores e eventos, para escolher sempre por esta ordem: nomes como "Bar VIP"
 * repetem-se entre organizadores.
 */
export function useOwners() {
  const admin = useUser().role === 'admin';
  const orgs = useApi<{ organizers: Organizer[] }>(admin ? '/organizers' : null);
  const events = useApi<{ events: Event[] }>('/events');
  return {
    admin,
    ready: !!events.data && (!admin || !!orgs.data),
    error: orgs.error || events.error,
    organizers: orgs.data?.organizers ?? [],
    events: events.data?.events ?? [],
    organizer: (id?: string | null) => orgs.data?.organizers.find((o) => o.id === id),
    event: (id?: string | null) => events.data?.events.find((e) => e.id === id),
  };
}
export type Owners = ReturnType<typeof useOwners>;

export function OrganizerSelect({ owners, value, onChange, all = 'Todos', required }: {
  owners: Owners; value: string; onChange: (id: string) => void; all?: string; required?: boolean;
}) {
  if (!owners.admin) return null;
  return (
    <Select label="Organizador" value={value} onChange={(e) => onChange(e.target.value)} required={required}>
      <option value="" disabled={required}>{all}</option>
      {owners.organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
    </Select>
  );
}

/** Eventos de um organizador. A Etickets escolhe primeiro o organizador. */
export function EventSelect({ owners, org, value, onChange, all = 'Todos', none, only, required }: {
  owners: Owners; org: string; value: string; onChange: (id: string) => void;
  all?: string; none?: string; only?: (e: Event) => boolean; required?: boolean;
}) {
  const waiting = owners.admin && !org;
  return (
    <Select label="Evento" value={value} onChange={(e) => onChange(e.target.value)} disabled={waiting} required={required}>
      <option value="" disabled={required}>{waiting ? 'Escolha primeiro o organizador' : all}</option>
      {none && !waiting && <option value="none">{none}</option>}
      {owners.events.filter((e) => (!org || e.organizer_id === org) && (!only || only(e))).map((e) => (
        <option key={e.id} value={e.id}>{e.name} ({EVENT_STATUS[e.status]})</option>
      ))}
    </Select>
  );
}
