'use client';

import { Button, ErrorBox, PageHeader, Select, Table } from '@/components/ui';
import { OrganizerSelect, useOwners } from '@/components/scope';
import { useUser } from '@/components/shell';
import { useApi } from '@/lib/api';
import { date, EVENT_STATUS, money, percent } from '@/lib/format';
import type { Event, Group, MoneySummary, Report } from '@/lib/types';
import { CheckCircle2, RefreshCw } from 'lucide-react';
import Link from 'next/link';
import { useEffect, useState } from 'react';

export default function SummaryPage() {
  const mine = !!useUser().organizer_id;
  const events = useApi<{ events: Event[] }>('/events');
  const owners = useOwners();
  const [org, setOrg] = useState('');
  const [picked, setPicked] = useState('');
  const [now] = useState(() => Date.now());
  const list = events.data?.events.filter((e) => !org || e.organizer_id === org);
  const id = picked || (list?.find((e) => e.status === 'active' && Date.parse(e.starts_at) <= now) ?? list?.find((e) => e.status === 'active') ?? list?.[0])?.id;
  const report = useApi<Report>(id ? `/events/${id}/report` : null);
  const { reload } = report;
  const live = report.data?.event.status === 'active';

  useEffect(() => {
    if (!live) return;
    const t = setInterval(() => !document.hidden && reload(), 30000);
    return () => clearInterval(t);
  }, [live, reload]);

  const s = report.data?.summary;
  // Em gestão própria o dinheiro está com o organizador, que paga a comissão se houver.
  const own = !!report.data?.event.self_managed;
  const cancelled = s?.reversed_sales_cents ? `Já sem ${money(s.reversed_sales_cents)} cancelados` : undefined;
  return (
    <>
      <PageHeader title="Resumo" text={live ? 'Evento a decorrer: actualiza a cada 30 segundos.' : undefined}>
        <div className="w-56 empty:hidden"><OrganizerSelect owners={owners} value={org} onChange={(v) => { setOrg(v); setPicked(''); }} /></div>
        {!!list?.length && (
          <div className="w-64"><Select label="Evento" value={id} onChange={(e) => setPicked(e.target.value)}>
            {list.map((e) => <option key={e.id} value={e.id}>{e.name} ({EVENT_STATUS[e.status]})</option>)}
          </Select></div>
        )}
        <Button variant="secondary" className="self-end" onClick={reload} disabled={!id}><RefreshCw className="h-4 w-4" />Actualizar</Button>
      </PageHeader>
      <ErrorBox retry={events.reload}>{events.error}</ErrorBox>
      <ErrorBox retry={reload}>{report.error}</ErrorBox>
      {list?.length === 0 && <p className="text-gray-600">Ainda não há eventos.</p>}
      {report.loading && <p role="status" className="text-gray-600">A carregar…</p>}
      {report.data && s && (
        <div className="space-y-8">
          {mine && !own ? (
            <div className="grid gap-4 sm:grid-cols-3">
              <Stat label="Vendas" value={s.sales_cents} note={cancelled} />
              <Stat label="Comissão da Etickets" value={s.commission_cents} />
              <Stat label="A receber" value={s.organizer_cents} />
            </div>
          ) : <Money s={s as Report['summary'] & MoneySummary} own={own} mine={mine} cancelled={cancelled} />}
          {!own && <section className="rounded-xl border border-gray-200 bg-white p-5">
            <h2 className="mb-3 text-lg font-semibold">Acerto com {mine ? 'a Etickets' : 'o organizador'}</h2>
            <dl className="max-w-md space-y-2 text-sm">
              <Line label="Vendas, sem cancelamentos" value={money(s.sales_cents)} />
              <Line label={`Comissão da Etickets (${percent(report.data.event.commission_bp)})`} value={`− ${money(s.commission_cents)}`} />
              <div className="border-t border-gray-200 pt-2 text-base font-bold"><Line label={mine ? 'A receber' : 'A pagar ao organizador'} value={money(s.organizer_cents)} /></div>
            </dl>
            {report.data.event.status === 'closed'
              ? <Link href={`/dashboard/settlement/${report.data.event.id}`} className="mt-3 inline-block text-sm font-medium text-blue-700 hover:underline">Abrir acerto final para assinar</Link>
              : <p className="mt-3 text-xs text-gray-600">Valor provisório: só é definitivo depois do fecho do evento.</p>}
          </section>}
          <div className="grid gap-8 xl:grid-cols-2">
            <Ranking title="Vendas por bar" unit={['venda', 'vendas']} rows={report.data.by_bar} />
            <Ranking title="Produtos mais vendidos" unit={['unidade', 'unidades']} rows={report.data.by_product} />
            <Ranking title="Vendas por vendedor" unit={['venda', 'vendas']} rows={report.data.by_seller} />
            <Ranking title="Vendas por terminal" unit={['venda', 'vendas']} rows={report.data.by_terminal} />
          </div>
          {report.data.by_payment_method && <section>
            <h2 className="mb-3 text-lg font-semibold">Dinheiro por método de pagamento</h2>
            <Table rows={report.data.by_payment_method} id={(m) => m.id} empty="Sem recargas neste evento." cols={[
              { head: 'Método', cell: (m) => m.name },
              { head: 'Recebido', right: true, cell: (m) => money(m.recharged_cents) },
              { head: 'Devolvido', right: true, cell: (m) => money(m.paid_out_cents) },
              { head: 'Deve existir', right: true, cell: (m) => <strong>{money(m.net_cents)}</strong> },
            ]} />
          </section>}
        </div>
      )}
    </>
  );
}

/** Todo o dinheiro do evento, para quem faz as recargas. */
function Money({ s, own, mine, cancelled }: { s: Report['summary'] & MoneySummary; own: boolean; mine: boolean; cancelled?: string }) {
  return (
    <>
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Stat label="Vendas" value={s.sales_cents} note={cancelled} />
        <Stat label="Recargas" value={s.recharges_cents} note={s.reversed_recharges_cents ? `Já sem ${money(s.reversed_recharges_cents)} cancelados` : undefined} />
        <Stat label="Devolvido a clientes" value={s.refund_paid_cents} note={`Taxas cobradas: ${money(s.refund_fees_cents)}`} />
        <Stat label={s.expired_cents ? 'Saldo expirado' : 'Saldo por gastar'} value={s.wallets_cents}
          note={s.refund_deadline ? `Prazo de devolução: ${date(s.refund_deadline)}` : undefined} />
      </div>
      {s.difference_cents === 0 && s.wallets_with_difference === 0 ? (
        <p className="flex items-start gap-2 text-sm text-gray-700"><CheckCircle2 className="h-5 w-5 shrink-0 text-green-700" />As contas batem certo: recargas = vendas + devoluções + taxas + saldo.</p>
      ) : (
        <ErrorBox>As contas não batem certo: diferença de {money(s.difference_cents)}, {s.wallets_with_difference} carteiras afectadas. Investigue antes de fechar o evento.</ErrorBox>
      )}
      <section className="rounded-xl border border-gray-200 bg-white p-5">
        <h2 className="mb-3 text-lg font-semibold">{!own ? 'Fica para a Etickets' : mine ? 'Fica para si' : 'Fica para o organizador (gestão própria)'}</h2>
        <dl className="max-w-md space-y-2 text-sm">
          {own ? <Line label="Vendas, sem cancelamentos" value={money(s.sales_cents)} /> : <Line label="Comissão" value={money(s.commission_cents)} />}
          <Line label="Taxas de devolução" value={money(s.refund_fees_cents)} />
          <Line label="Saldo não levantado" value={money(s.expired_cents)} />
          {own && s.commission_cents > 0 && <Line label="Comissão a pagar à Etickets" value={`− ${money(s.commission_cents)}`} />}
          <div className="border-t border-gray-200 pt-2 text-base font-bold"><Line label="Total" value={money(own ? s.organizer_cents : s.etickets_cents)} /></div>
        </dl>
        {!s.expired_cents && s.wallets_cents > 0 && <p className="mt-3 text-xs text-gray-600">O saldo ainda nos cartões só entra aqui depois do prazo de devolução.</p>}
      </section>
    </>
  );
}

const Line = ({ label, value }: { label: string; value: string }) => (
  <div className="flex justify-between gap-4"><dt>{label}</dt><dd className="tabular-nums">{value}</dd></div>
);

const Stat = ({ label, value, note }: { label: string; value: number; note?: string }) => (
  <div className="rounded-xl border border-gray-200 bg-white p-5">
    <p className="text-sm text-gray-600">{label}</p>
    <p className="mt-1 text-2xl font-bold">{money(value)}</p>
    {note && <p className="mt-1 text-xs text-gray-600">{note}</p>}
  </div>
);

function Ranking({ title, unit, rows }: { title: string; unit: [string, string]; rows: Group[] }) {
  const [all, setAll] = useState(false);
  const count = (n: number) => `${n} ${unit[n === 1 ? 0 : 1]}`;
  const max = Math.max(...rows.map((r) => r.amount_cents), 1);
  return (
    <section className="rounded-xl border border-gray-200 bg-white p-5">
      <h2 className="mb-4 text-lg font-semibold">{title}</h2>
      {rows.length === 0 && <p className="text-sm text-gray-600">Sem vendas neste evento.</p>}
      <ul className="space-y-3">
        {rows.slice(0, all ? undefined : 8).map((r) => (
          <li key={r.id} title={`${r.name}: ${count(r.count)}, ${money(r.amount_cents)}`}>
            <div className="flex justify-between gap-4 text-sm">
              <span className="min-w-0 truncate">{r.name} <span className="text-gray-600">· {count(r.count)}</span></span>
              <span className="shrink-0 font-medium tabular-nums">{money(r.amount_cents)}</span>
            </div>
            <div className="mt-1 h-2 rounded-r bg-blue-600" style={{ width: `${Math.max((r.amount_cents / max) * 100, 0.5)}%` }} />
          </li>
        ))}
      </ul>
      {rows.length > 8 && <button onClick={() => setAll(!all)} className="mt-4 text-sm font-medium text-blue-700 hover:underline">{all ? 'Mostrar menos' : `Mostrar os ${rows.length}`}</button>}
    </section>
  );
}
