'use client';

import { ActiveBadge, Button, Field, FormModal, PageHeader, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import type { Organizer } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

export default function OrganizersPage() {
  const load = useApi<{ organizers: Organizer[] }>('/organizers');
  const [open, setOpen] = useState(false);
  return (
    <>
      <PageHeader title="Organizadores" text="Cada organizador tem o seu catálogo, bares e eventos."><Button onClick={() => setOpen(true)}><Plus className="h-4 w-4" />Novo organizador</Button></PageHeader>
      <Table rows={load.data?.organizers} load={load} id={(o) => o.id} empty="Comece por criar um organizador." cols={[
        { head: 'Nome', cell: (o) => <span className="font-medium">{o.name}</span> },
        { head: 'Estado', cell: (o) => <ActiveBadge active={o.active} /> },
      ]} />
      {open && (
        <FormModal title="Novo organizador" onClose={() => setOpen(false)} onSubmit={async (f) => { await api('POST', '/organizers', { name: String(f.get('name')).trim() }); load.reload(); }}>
          <Field label="Nome" name="name" required maxLength={150} />
        </FormModal>
      )}
    </>
  );
}
