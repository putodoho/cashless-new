'use client';

import { fromCents, toCents } from '@/lib/format';
import type { EventMethod, FeeType, PaymentMethod } from '@/lib/types';
import { useState } from 'react';
import { Check, Field, Select } from './ui';

/** Condições de devolução e métodos de pagamento: iguais num evento e no livre passe de um organizador. */
interface Fees { fee_during_type: FeeType; fee_during_value: number; fee_after_type: FeeType; fee_after_value: number; refund_window_hours: number }

function Fee({ label, name, type, value }: { label: string; name: string; type: FeeType; value: number }) {
  const [kind, setKind] = useState(type);
  return (
    <div className="grid grid-cols-2 gap-3">
      <Select label={label} name={name + '_type'} value={kind} onChange={(e) => setKind(e.target.value as FeeType)}>
        <option value="percent">Percentagem</option>
        <option value="fixed">Valor fixo</option>
      </Select>
      {/* Percentagem e centavos usam a mesma escala: 10,00% = 1000 e 10,00 MZN = 1000. */}
      <Field label={kind === 'percent' ? 'Taxa (%)' : 'Taxa (MZN)'} name={name} inputMode="decimal" defaultValue={fromCents(value)} required />
    </div>
  );
}

export const FeeFields = ({ value: v }: { value?: Fees }) => (
  <>
    <Fee label="Taxa durante o evento" name="fee_during" type={v?.fee_during_type ?? 'percent'} value={v?.fee_during_value ?? 0} />
    <Fee label="Taxa depois do evento" name="fee_after" type={v?.fee_after_type ?? 'percent'} value={v?.fee_after_value ?? 0} />
    <Field label="Prazo depois do fecho (horas)" name="refund_window_hours" type="number" min={0} max={8760} defaultValue={v?.refund_window_hours ?? 12} required />
  </>
);

export function readFees(f: FormData): Fees {
  const fee = (name: string) => {
    const type = String(f.get(name + '_type')) as FeeType;
    const value = toCents(String(f.get(name)));
    if (type === 'percent' && value > 10000) throw new Error('A taxa não pode passar de 100%.');
    return { type, value };
  };
  const during = fee('fee_during');
  const after = fee('fee_after');
  return { fee_during_type: during.type, fee_during_value: during.value, fee_after_type: after.type, fee_after_value: after.value, refund_window_hours: Number(f.get('refund_window_hours')) };
}

export function MethodChecks({ all, chosen }: { all: PaymentMethod[]; chosen: EventMethod[] }) {
  if (all.length === 0) return <p>Crie primeiro os métodos na página Pagamentos.</p>;
  return all.map((m) => {
    const c = chosen.find((x) => x.payment_method_id === m.id);
    return (
      <fieldset key={m.id} className="flex flex-wrap items-center gap-x-6 border-b border-gray-100 pb-2">
        <legend className="float-left mr-auto font-medium">{m.name}{!m.active && ' (inactivo)'}</legend>
        <Check label="Recargas" name={m.id + ':in'} defaultChecked={c?.for_recharge} />
        <Check label="Devoluções" name={m.id + ':out'} defaultChecked={c?.for_refund} />
      </fieldset>
    );
  });
}

export const readMethods = (f: FormData, all: PaymentMethod[]): EventMethod[] => all
  .map((m) => ({ payment_method_id: m.id, for_recharge: f.has(m.id + ':in'), for_refund: f.has(m.id + ':out') }))
  .filter((m) => m.for_recharge || m.for_refund);
