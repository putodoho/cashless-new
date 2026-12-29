'use client';

import { useUser } from '@/components/shell';
import { ActiveBadge, Button, Check, Field, FormModal, LinkButton, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { ROLES } from '@/lib/format';
import type { Organizer, Role, User } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

export default function UsersPage() {
  const me = useUser();
  const admin = me.role === 'admin';
  // O organizador só gere a sua equipa; os operadores e supervisores são da Etickets.
  const roles = Object.entries(ROLES).filter(([k]) => admin || k === 'seller' || k === 'organizer_viewer');
  const canEdit = (r: User) => admin || r.role === 'seller' || r.role === 'organizer_viewer';
  const [filter, setFilter] = useState('');
  const load = useApi<{ users: User[] }>(`/users${filter && `?role=${filter}`}`);
  const orgs = useApi<{ organizers: Organizer[] }>(admin ? '/organizers' : null);
  const [form, setForm] = useState<User | 'new'>();
  const [role, setRole] = useState<Role>('seller');
  const u = form === 'new' ? undefined : form;
  const pin = (u?.role ?? role) === 'supervisor';

  return (
    <>
      <PageHeader title="Utilizadores" text={admin ? undefined : 'A sua equipa. Depois de criar um vendedor, associe-o a um bar.'}><Button onClick={() => { setRole('seller'); setForm('new'); }}><Plus className="h-4 w-4" />Novo utilizador</Button></PageHeader>
      <div className="mb-4 max-w-xs"><Select label="Perfil" value={filter} onChange={(e) => setFilter(e.target.value)}>
        <option value="">Todos</option>
        {roles.map(([k, v]) => <option key={k} value={k}>{v}</option>)}
      </Select></div>
      <Table rows={load.data?.users} load={load} id={(r) => r.id} empty="Nenhum utilizador com este perfil." cols={[
        { head: 'Utilizador', cell: (r) => <span className="font-medium">{r.username}</span> },
        { head: 'Nome', cell: (r) => r.name || '—' },
        { head: 'Perfil', cell: (r) => ROLES[r.role] + (admin && r.organizer_id ? ` · ${orgs.data?.organizers.find((o) => o.id === r.organizer_id)?.name ?? ''}` : '') },
        { head: 'Estado', cell: (r) => <ActiveBadge active={r.active} /> },
        { head: '', cell: (r) => canEdit(r) && <LinkButton onClick={() => setForm(r)}>Editar</LinkButton> },
      ]} />
      {form && (
        <FormModal title={u ? `Editar ${u.username}` : 'Novo utilizador'} onClose={() => setForm(undefined)} onSubmit={async (f) => {
          const v = (k: string) => String(f.get(k) ?? '').trim();
          const secrets = { ...(f.get('password') ? { password: f.get('password') } : {}), ...(v('pin') ? { pin: v('pin') } : {}) };
          await (u ? api('PATCH', `/users/${u.id}`, { name: v('name'), ...(u.id === me.id ? {} : { active: f.has('active') }), ...secrets })
            : api('POST', '/users', { username: v('username'), name: v('name'), role, ...(admin && v('organizer_id') ? { organizer_id: v('organizer_id') } : {}), ...secrets }));
          load.reload();
        }}>
          {!u && (
            <>
              <Select label="Perfil" value={role} onChange={(e) => setRole(e.target.value as Role)}>
                {roles.map(([k, v]) => <option key={k} value={k}>{v}</option>)}
              </Select>
              {admin && (role === 'seller' || role === 'organizer' || role === 'organizer_viewer') && (
                <Select key={role} label="Organizador" name="organizer_id" required={role !== 'seller'} defaultValue="">
                  <option value="" disabled={role !== 'seller'}>{role === 'seller' ? 'Nenhum: vendedor da Etickets' : 'Escolha'}</option>
                  {orgs.data?.organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
                </Select>
              )}
              <Field label="Utilizador" name="username" required minLength={3} maxLength={50} autoComplete="off" />
            </>
          )}
          <Field label="Nome" name="name" defaultValue={u?.name} maxLength={100} />
          <Field label={u ? 'Nova password (opcional)' : 'Password'} name="password" type="password" required={!u} minLength={8} autoComplete="new-password"
            hint={u ? 'Se a mudar, o utilizador tem de entrar novamente.' : 'Mínimo 8 caracteres.'} />
          {pin && <Field label={u ? 'Novo PIN (opcional)' : 'PIN de aprovação'} name="pin" type="password" inputMode="numeric" pattern="[0-9]{4,6}" autoComplete="off" hint="4 a 6 dígitos, para aprovar cancelamentos." />}
          {u && u.id !== me.id && <Check label="Activo" name="active" defaultChecked={u.active} />}
        </FormModal>
      )}
    </>
  );
}
