'use client';

import { FeeFields, MethodChecks, readFees, readMethods } from '@/components/terms';
import { ActiveBadge, Badge, Button, ErrorBox, Field, FormModal, LinkButton, PageHeader, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { fromCents, percent, toPercent } from '@/lib/format';
import type { Organizer, PaymentMethod } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

type Action = { kind: 'new' } | { kind: 'pass' | 'remove'; o: Organizer };

export default function OrganizersPage() {
  const load = useApi<{ organizers: Organizer[] }>('/organizers');
  const [action, setAction] = useState<Action>();
  const close = () => setAction(undefined);
  return (
    <>
      <PageHeader title="Organizadores" text="Cada organizador tem o seu catálogo, bares e eventos."><Button onClick={() => setAction({ kind: 'new' })}><Plus className="h-4 w-4" />Novo organizador</Button></PageHeader>
      <Table rows={load.data?.organizers} load={load} id={(o) => o.id} empty="Comece por criar um organizador." cols={[
        { head: 'Nome', cell: (o) => <span className="font-medium">{o.name}</span> },
        { head: 'Estado', cell: (o) => <ActiveBadge active={o.active} /> },
        { head: 'Eventos', cell: (o) => (o.free_pass ? <Badge tone="blue">Livre passe · {percent(o.commission_bp)}</Badge> : 'Com aprovação') },
        { head: '', cell: (o) => (
          <div className="flex flex-wrap justify-end gap-x-3">
            <LinkButton onClick={() => setAction({ kind: 'pass', o })}>{o.free_pass ? 'Mudar condições' : 'Dar livre passe'}</LinkButton>
            {o.free_pass && <LinkButton onClick={() => setAction({ kind: 'remove', o })}>Retirar passe</LinkButton>}
          </div>
        ) },
      ]} />
      {action?.kind === 'new' && (
        <FormModal title="Novo organizador" onClose={close} onSubmit={async (f) => { await api('POST', '/organizers', { name: String(f.get('name')).trim() }); load.reload(); }}>
          <Field label="Nome" name="name" required maxLength={150} />
        </FormModal>
      )}
      {action?.kind === 'pass' && <PassForm organizer={action.o} onClose={close} onSaved={load.reload} />}
      {action?.kind === 'remove' && (
        <FormModal title={`Retirar o livre passe a ${action.o.name}`} submit="Retirar" danger onClose={close}
          onSubmit={async () => { await api('PUT', `/organizers/${action.o.id}/free-pass`, { free_pass: false }); load.reload(); }}>
          <p>Os próximos eventos voltam a precisar da sua aprovação e só a Etickets muda os terminais. Os eventos já activos continuam.</p>
        </FormModal>
      )}
    </>
  );
}

function PassForm({ organizer: o, onClose, onSaved }: { organizer: Organizer; onClose: () => void; onSaved: () => void }) {
  const methods = useApi<{ payment_methods: PaymentMethod[] }>('/payment-methods');
  return (
    <FormModal title={o.free_pass ? `Condições de ${o.name}` : `Dar livre passe a ${o.name}`} submit={o.free_pass ? 'Guardar' : 'Dar livre passe'} onClose={onClose} onSubmit={async (f) => {
      if (!methods.data) throw new Error('Aguarde que a lista de pagamentos carregue.');
      await api('PUT', `/organizers/${o.id}/free-pass`, {
        free_pass: true, commission_bp: toPercent(String(f.get('commission'))), ...readFees(f), payment_methods: readMethods(f, methods.data.payment_methods),
      });
      onSaved();
    }}>
      <p className="text-sm text-gray-700">Os eventos dele ficam activos sem aprovação, com as condições abaixo. Também passa a escolher o bar dos terminais de venda que lhe entregar.</p>
      <Field label="Comissão da Etickets sobre as vendas (%)" name="commission" inputMode="decimal" defaultValue={o.commission_bp ? fromCents(o.commission_bp) : ''} required />
      <h3 className="border-t border-gray-200 pt-4 font-semibold">Devoluções</h3>
      <FeeFields value={o} />
      <h3 className="border-t border-gray-200 pt-4 font-semibold">Métodos de pagamento</h3>
      <ErrorBox>{methods.error}</ErrorBox>
      {methods.data && <MethodChecks all={methods.data.payment_methods} chosen={o.payment_methods ?? []} />}
      {o.free_pass && <p className="text-sm text-gray-700">As mudanças só valem para os próximos eventos.</p>}
    </FormModal>
  );
}
