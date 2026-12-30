'use client';

import { Button, ErrorBox } from '@/components/ui';
import { useApi } from '@/lib/api';
import { date, money, percent } from '@/lib/format';
import type { Report } from '@/lib/types';
import { ArrowLeft, Printer } from 'lucide-react';
import Link from 'next/link';
import { useParams } from 'next/navigation';
import { useEffect, useState } from 'react';

/** Documento de acerto entre a Etickets e o organizador. Só existe depois do fecho: até lá os valores mudam. */
export default function SettlementPage() {
  const { id } = useParams<{ id: string }>();
  const { data: r, error, reload } = useApi<Report>(`/events/${id}/report`);
  const [now] = useState(() => new Date().toISOString());
  const e = r?.event;
  const closed = e?.status === 'closed';
  // Em gestão própria o dinheiro está com o organizador: é ele que paga a comissão, se houver.
  const own = e?.self_managed;

  // O nome do ficheiro PDF vem do título da página.
  useEffect(() => {
    if (!closed) return;
    const before = document.title;
    document.title = `Acerto ${e.name}`;
    return () => { document.title = before; };
  }, [closed, e?.name]);

  return (
    <>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-4 print:hidden">
        <Link href="/dashboard/reports" className="inline-flex items-center gap-1 text-sm text-blue-700 hover:underline"><ArrowLeft className="h-4 w-4" />Relatórios</Link>
        {closed && <Button onClick={() => window.print()}><Printer className="h-4 w-4" />Imprimir ou guardar em PDF</Button>}
      </div>
      <ErrorBox retry={reload}>{error}</ErrorBox>
      {!r && !error && <p role="status">A carregar…</p>}
      {e && !closed && <p className="text-gray-800">O acerto final fica disponível depois do fecho do evento. Até lá, veja o valor provisório no Resumo.</p>}
      {r && e && closed && (
        <article className="mx-auto max-w-3xl rounded-xl border border-gray-200 bg-white p-8 print:max-w-none print:border-0 print:p-0">
          <header className="mb-8 border-b-2 border-gray-900 pb-4">
            <p className="text-sm font-bold tracking-widest">E-TICKETS</p>
            <h1 className="mt-1 text-2xl font-bold">Acerto de contas</h1>
          </header>
          <dl className="mb-8 grid grid-cols-[auto_1fr] gap-x-6 gap-y-1 text-sm">
            {[['Organizador', r.organizer_name], ['Evento', e.name], ['Início', date(e.starts_at)], ['Fecho', date(e.closed_at)], ...(own ? [['Plano', 'Gestão própria']] : []), ['Referência', e.id.slice(0, 8).toUpperCase()]].map(([k, v]) => (
              <div key={k} className="contents"><dt className="text-gray-600">{k}</dt><dd className="font-medium">{v}</dd></div>
            ))}
          </dl>
          <table className="mb-8 w-full text-sm">
            <thead><tr className="border-b border-gray-400 text-left"><th className="py-2">Bar</th><th className="py-2 text-right">Vendas</th><th className="py-2 text-right">Total</th></tr></thead>
            <tbody>
              {r.by_bar.map((b) => <tr key={b.id} className="break-inside-avoid border-b border-gray-200"><td className="py-2">{b.name}</td><td className="py-2 text-right tabular-nums">{b.count}</td><td className="py-2 text-right tabular-nums">{money(b.amount_cents)}</td></tr>)}
              {r.by_bar.length === 0 && <tr><td className="py-2" colSpan={3}>Sem vendas.</td></tr>}
            </tbody>
          </table>
          <section className="break-inside-avoid">
            <dl className="ml-auto max-w-md space-y-2 text-sm">
              <Line label="Total das vendas" value={money(r.summary.sales_cents)} />
              <Line label={`Comissão da Etickets (${percent(e.commission_bp)})`} value={`${own ? '' : '− '}${money(r.summary.commission_cents)}`} />
              <div className="border-t-2 border-gray-900 pt-2 text-lg font-bold">{own
                ? <Line label="A pagar à Etickets" value={money(r.summary.commission_cents)} />
                : <Line label="A pagar ao organizador" value={money(r.summary.organizer_cents)} />}</div>
            </dl>
            {own && <p className="mt-4 text-sm">As recargas e devoluções deste evento foram feitas pelo organizador, que já tem o dinheiro das vendas.{!r.summary.commission_cents && ' Não há valores a acertar com a Etickets.'}</p>}
            <p className="mt-4 text-xs text-gray-600">O total já não inclui as vendas canceladas{r.summary.reversed_sales_cents ? ` (${money(r.summary.reversed_sales_cents)})` : ''}. Documento gerado em {date(now)}.</p>
            <div className="mt-20 grid grid-cols-2 gap-12 text-sm">
              {['Pela Etickets', `Por ${r.organizer_name}`].map((x) => <div key={x} className="border-t border-gray-900 pt-2">{x}<p className="mt-4 text-gray-600">Data: ____ / ____ / ______</p></div>)}
            </div>
          </section>
        </article>
      )}
    </>
  );
}

const Line = ({ label, value }: { label: string; value: string }) => (
  <div className="flex justify-between gap-4"><dt>{label}</dt><dd className="tabular-nums">{value}</dd></div>
);
