'use client';

import { ActiveBadge, Button, Check, Field, FormModal, LinkButton, Modal, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { date } from '@/lib/format';
import type { Bar, Event, Terminal } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

const TYPES = { sales: 'Vendas', recharge: 'Recargas' };

export default function TerminalsPage() {
  const load = useApi<{ terminals: Terminal[] }>('/terminals');
  const bars = useApi<{ bars: Bar[] }>('/bars');
  const events = useApi<{ events: Event[] }>('/events');
  const [form, setForm] = useState<Terminal | 'new'>();
  const [type, setType] = useState<Terminal['type']>('sales');
  const [activate, setActivate] = useState<Terminal>();
  const [code, setCode] = useState<{ terminal: string; activation_code: string; expires_at: string }>();
  const t = form === 'new' ? undefined : form;
  const kind = t?.type ?? type;
  const place = (r: Terminal) => r.type === 'sales' ? bars.data?.bars.find((b) => b.id === r.bar_id)?.name : events.data?.events.find((e) => e.id === r.event_id)?.name;

  return (
    <>
      <PageHeader title="Terminais" text="Cada aparelho é activado uma vez com um código."><Button onClick={() => { setType('sales'); setForm('new'); }}><Plus className="h-4 w-4" />Novo terminal</Button></PageHeader>
      <Table rows={load.data?.terminals} load={load} id={(r) => r.id} empty="Ainda não há terminais." cols={[
        { head: 'Terminal', cell: (r) => <span className="font-medium">{r.code}</span> },
        { head: 'Tipo', cell: (r) => TYPES[r.type] },
        { head: 'Bar ou evento', cell: (r) => place(r) ?? 'Por associar' },
        { head: 'Último contacto', cell: (r) => (r.last_seen_at ? date(r.last_seen_at) : 'Nunca') },
        { head: 'Estado', cell: (r) => <ActiveBadge active={r.active} /> },
        { head: '', cell: (r) => (
          <div className="flex justify-end gap-3">
            <LinkButton onClick={() => setForm(r)}>Editar</LinkButton>
            {r.active && <LinkButton onClick={() => setActivate(r)}>Gerar código</LinkButton>}
          </div>
        ) },
      ]} />
      {form && (
        <FormModal title={t ? `Editar ${t.code}` : 'Novo terminal'} onClose={() => setForm(undefined)} onSubmit={async (f) => {
          const target = String(f.get('target'));
          const body = target ? { [kind === 'sales' ? 'bar_id' : 'event_id']: target } : {};
          await (t ? api('PATCH', `/terminals/${t.id}`, { ...body, active: f.has('active') }) : api('POST', '/terminals', { ...body, code: f.get('code'), type }));
          load.reload();
        }}>
          {!t && (
            <>
              <Field label="Número do terminal" name="code" placeholder="T-014" required maxLength={30} />
              <Select label="Tipo" value={type} onChange={(e) => setType(e.target.value as Terminal['type'])}>
                <option value="sales">Vendas</option>
                <option value="recharge">Recargas</option>
              </Select>
            </>
          )}
          <Select key={kind} label={kind === 'sales' ? 'Bar' : 'Evento'} name="target" defaultValue={(kind === 'sales' ? t?.bar_id : t?.event_id) ?? ''} required={!!(t?.bar_id || t?.event_id)}>
            <option value="" disabled={!!(t?.bar_id || t?.event_id)}>Associar depois</option>
            {(kind === 'sales' ? bars.data?.bars : events.data?.events.filter((e) => e.status !== 'closed' || e.id === t?.event_id))?.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
          </Select>
          {t && <Check label="Activo (desactivar revoga o aparelho; voltar a usá-lo exige um novo código)" name="active" defaultChecked={t.active} />}
        </FormModal>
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
