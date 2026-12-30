'use client';

import { FeeFields, MethodChecks, readFees, readMethods } from '@/components/terms';
import { ActiveBadge, Badge, Button, ErrorBox, Field, FormModal, LinkButton, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { day, fromCents, percent, planState, toLocalInput, toPercent } from '@/lib/format';
import type { Organizer, PaymentMethod } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

type Action = { kind: 'new' } | { kind: 'pass' | 'remove'; o: Organizer };

function Plan({ o, now }: { o: Organizer; now: number }) {
  if (!o.free_pass) return 'Normal, com aprovação';
  const fee = o.commission_bp ? ` · ${percent(o.commission_bp)}` : '';
  if (!o.self_managed || !o.plan_until) return <Badge tone="blue">Livre passe{fee}</Badge>;
  const state = planState(o.plan_until, now);
  return (
    <Badge tone={state === 'ok' ? 'green' : state === 'ending' ? 'amber' : 'red'}>
      Gestão própria{fee} · {state === 'expired' ? 'terminou em' : 'até'} {day(o.plan_until)}
    </Badge>
  );
}

export default function OrganizersPage() {
  const load = useApi<{ organizers: Organizer[] }>('/organizers');
  const [action, setAction] = useState<Action>();
  const [now] = useState(() => Date.now());
  const close = () => setAction(undefined);
  return (
    <>
      <PageHeader title="Organizadores" text="Cada organizador tem o seu catálogo, bares e eventos."><Button onClick={() => setAction({ kind: 'new' })}><Plus className="h-4 w-4" />Novo organizador</Button></PageHeader>
      <Table rows={load.data?.organizers} load={load} id={(o) => o.id} empty="Comece por criar um organizador." cols={[
        { head: 'Nome', cell: (o) => <span className="font-medium">{o.name}</span> },
        { head: 'Estado', cell: (o) => <ActiveBadge active={o.active} /> },
        { head: 'Plano', cell: (o) => <Plan o={o} now={now} /> },
        { head: '', cell: (o) => (
          <div className="flex flex-wrap justify-end gap-x-3">
            <LinkButton onClick={() => setAction({ kind: 'pass', o })}>Mudar plano</LinkButton>
            {o.free_pass && <LinkButton onClick={() => setAction({ kind: 'remove', o })}>Voltar ao normal</LinkButton>}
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
        <FormModal title={`Voltar ao plano normal: ${action.o.name}`} submit="Voltar ao normal" danger onClose={close}
          onSubmit={async () => { await api('PUT', `/organizers/${action.o.id}/free-pass`, { free_pass: false }); load.reload(); }}>
          <p>Os próximos eventos voltam a precisar da sua aprovação, e os terminais e as recargas passam a ser só da Etickets. Os eventos já activos continuam.</p>
        </FormModal>
      )}
    </>
  );
}

function PassForm({ organizer: o, onClose, onSaved }: { organizer: Organizer; onClose: () => void; onSaved: () => void }) {
  const methods = useApi<{ payment_methods: PaymentMethod[] }>('/payment-methods');
  const [own, setOwn] = useState(o.self_managed);
  // Quem paga anuidade normalmente não paga comissão, mas o acordo pode ter as duas.
  const commission = own === o.self_managed && o.free_pass ? fromCents(o.commission_bp) : own ? '0' : '';
  return (
    <FormModal title={`Plano de ${o.name}`} onClose={onClose} onSubmit={async (f) => {
      if (!methods.data) throw new Error('Aguarde que a lista de pagamentos carregue.');
      await api('PUT', `/organizers/${o.id}/free-pass`, {
        free_pass: true, self_managed: own,
        // A anuidade vale até ao fim do dia escolhido.
        plan_until: own ? new Date(`${f.get('plan_until')}T23:59:59`).toISOString() : null,
        commission_bp: toPercent(String(f.get('commission'))), ...readFees(f), payment_methods: readMethods(f, methods.data.payment_methods),
      });
      onSaved();
    }}>
      <Select label="Plano" value={own ? 'own' : 'pass'} onChange={(e) => setOwn(e.target.value === 'own')}>
        <option value="pass">Livre passe (a Etickets faz as recargas)</option>
        <option value="own">Gestão própria (o organizador faz as recargas)</option>
      </Select>
      <p className="text-sm text-gray-700">{own
        ? 'Os eventos ficam activos sem aprovação. As recargas, devoluções e caixas são feitas pela equipa do organizador, que fica com o dinheiro, as taxas e o saldo não levantado. Entregue-lhe os terminais de venda e de recarga na página Terminais.'
        : 'Os eventos ficam activos sem aprovação, com as condições abaixo. O organizador também escolhe o bar dos terminais de venda que lhe entregar.'}</p>
      {own && <Field label="Anuidade paga até" name="plan_until" type="date" defaultValue={o.plan_until ? toLocalInput(o.plan_until).slice(0, 10) : ''} required hint="Depois desta data não pode criar eventos novos; os que estiverem abertos acabam normalmente." />}
      <Field key={String(own)} label="Comissão da Etickets sobre as vendas (%)" name="commission" inputMode="decimal" defaultValue={commission} required hint={own ? 'Deixe 0 se só paga a anuidade.' : undefined} />
      <h3 className="border-t border-gray-200 pt-4 font-semibold">Devoluções</h3>
      {own && <p className="text-sm text-gray-700">Valores com que cada evento começa. O organizador pode mudá-los.</p>}
      <FeeFields value={o} />
      <h3 className="border-t border-gray-200 pt-4 font-semibold">Métodos de pagamento</h3>
      <ErrorBox>{methods.error}</ErrorBox>
      {methods.data && <MethodChecks all={methods.data.payment_methods} chosen={o.payment_methods ?? []} />}
      {o.free_pass && <p className="text-sm text-gray-700">As mudanças só valem para os próximos eventos.</p>}
    </FormModal>
  );
}
