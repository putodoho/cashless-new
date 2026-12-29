'use client';

import { Button, PageHeader, Table } from '@/components/ui';
import { useApi } from '@/lib/api';
import { date } from '@/lib/format';
import type { User } from '@/lib/types';
import { useState } from 'react';

interface Entry { id: number; user_id: string; action: string; entity_id: string; details: string; created_at: string }
const SIZE = 50;

export default function AuditPage() {
  const [page, setPage] = useState(1);
  const load = useApi<{ audit: Entry[] }>(`/audit?page=${page}&limit=${SIZE}`);
  const users = useApi<{ users: User[] }>('/users');
  return (
    <>
      <PageHeader title="Auditoria" text="Alterações administrativas. Estes registos não podem ser apagados." />
      <Table rows={load.data?.audit} load={load} id={(e) => String(e.id)} empty="Sem registos." cols={[
        { head: 'Data', cell: (e) => <span className="whitespace-nowrap">{date(e.created_at)}</span> },
        { head: 'Utilizador', cell: (e) => users.data?.users.find((u) => u.id === e.user_id)?.username ?? '—' },
        { head: 'Acção', cell: (e) => <code>{e.action}</code> },
        { head: 'Detalhes', cell: (e) => <code className="block max-w-xl whitespace-pre-wrap break-all text-xs">{e.details}</code> },
      ]} />
      <div className="mt-4 flex justify-end gap-2">
        <Button variant="secondary" disabled={page === 1} onClick={() => setPage(page - 1)}>Mais recentes</Button>
        <Button variant="secondary" disabled={(load.data?.audit.length ?? 0) < SIZE} onClick={() => setPage(page + 1)}>Mais antigos</Button>
      </div>
    </>
  );
}
