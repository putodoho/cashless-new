'use client';

import { ActiveBadge, Badge, Button, Check, Field, FormModal, LinkButton, PageHeader, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import type { PaymentMethod } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

export default function PaymentMethodsPage() {
  const load = useApi<{ payment_methods: PaymentMethod[] }>('/payment-methods');
  const [form, setForm] = useState<PaymentMethod | 'new'>();
  const m = form === 'new' ? undefined : form;
  return (
    <>
      <PageHeader title="Métodos de pagamento" text="Depois de criados, active-os em cada evento."><Button onClick={() => setForm('new')}><Plus className="h-4 w-4" />Novo método</Button></PageHeader>
      <Table rows={load.data?.payment_methods} load={load} id={(r) => r.id} empty="Ainda não há métodos. Crie, por exemplo, Dinheiro e M-Pesa." cols={[
        { head: 'Método', cell: (r) => <span className="flex flex-wrap items-center gap-2"><span className="font-medium">{r.name}</span>{r.is_cash && <Badge tone="blue">Dinheiro vivo</Badge>}</span> },
        { head: 'Referência', cell: (r) => (r.requires_reference ? 'Obrigatória' : 'Opcional') },
        { head: 'Estado', cell: (r) => <ActiveBadge active={r.active} /> },
        { head: '', cell: (r) => <LinkButton onClick={() => setForm(r)}>Editar</LinkButton> },
      ]} />
      {form && (
        <FormModal title={m ? `Editar ${m.name}` : 'Novo método'} onClose={() => setForm(undefined)} onSubmit={async (f) => {
          const body = { name: String(f.get('name')).trim(), requires_reference: f.has('ref') };
          await (m ? api('PATCH', `/payment-methods/${m.id}`, { ...body, active: f.has('active') }) : api('POST', '/payment-methods', body));
          load.reload();
        }}>
          <Field label="Nome" name="name" defaultValue={m?.name} required maxLength={50} />
          <Check label="Exigir referência (ex.: código do M-Pesa)" name="ref" defaultChecked={m?.requires_reference} />
          {m && <Check label="Activo" name="active" defaultChecked={m.active} />}
        </FormModal>
      )}
    </>
  );
}
