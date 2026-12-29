'use client';

import { OrganizerSelect, useOwners } from '@/components/scope';
import { Button, ErrorBox, Field, LinkButton, PageHeader, Select, Table } from '@/components/ui';
import { useApi } from '@/lib/api';
import { downloadExcel } from '@/lib/excel';
import { date, EVENT_STATUS, money } from '@/lib/format';
import type { Group, SalesReport } from '@/lib/types';
import { FileSpreadsheet } from 'lucide-react';
import Link from 'next/link';
import { useState } from 'react';

const NONE = { bar_id: '', seller_id: '', from: '', to: '' };
const HOUR = 3600000;

export default function ReportsPage() {
  const owners = useOwners();
  const [org, setOrg] = useState('');
  const [picked, setPicked] = useState('');
  const [f, setF] = useState(NONE);
  const change = (k: keyof typeof f, v: string) => setF({ ...f, [k]: v });

  const events = owners.events.filter((e) => !org || e.organizer_id === org);
  const event = events.find((e) => e.id === picked) ?? events.find((e) => e.status === 'active') ?? events.find((e) => e.status === 'closed') ?? events[0];
  const query = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v) query.set(k, k === 'from' || k === 'to' ? new Date(v).toISOString() : v);
  const load = useApi<SalesReport>(event ? `/events/${event.id}/sales?${query}` : null);
  // As opções dos filtros mantêm-se enquanto o relatório recarrega.
  const options = useApi<SalesReport>(event ? `/events/${event.id}/sales` : null);
  const r = load.data;
  const filtered = Object.values(f).some(Boolean);

  const download = () => {
    if (!r || !event) return;
    const name = (list: { id: string; name: string }[], id: string) => list.find((x) => x.id === id)?.name ?? 'Todos';
    downloadExcel(`Vendas ${event.name}`, [
      { name: 'Resumo', head: ['Relatório de vendas', ''], rows: [
        ['Evento', event.name], ['Bar', name(r.bars, f.bar_id)], ['Vendedor', name(r.sellers, f.seller_id)],
        ['Desde', f.from ? new Date(f.from) : 'Início'], ['Até', f.to ? new Date(f.to) : 'Agora'], ['Exportado em', new Date()],
        ['Vendas (número)', r.totals.count], ['Produtos vendidos', r.totals.items], ['Total vendido (MZN)', { cents: r.totals.amount_cents }],
      ] },
      { name: 'Produtos por bar', head: ['Bar', 'Produto', 'Preço (MZN)', 'Quantidade', 'Total (MZN)'],
        rows: r.by_bar_product.map((p) => [p.bar_name, p.product_name, { cents: p.unit_price_cents }, p.quantity, { cents: p.total_cents }]) },
      { name: 'Por hora', head: ['Hora', 'Vendas', 'Total (MZN)'], rows: r.by_hour.map((h) => [new Date(h.hour), h.count, { cents: h.amount_cents }]) },
      { name: 'Por bar', head: ['Bar', 'Vendas', 'Total (MZN)'], rows: r.by_bar.map((b) => [b.name, b.count, { cents: b.amount_cents }]) },
      { name: 'Por vendedor', head: ['Vendedor', 'Vendas', 'Total (MZN)'], rows: r.by_seller.map((s) => [s.name, s.count, { cents: s.amount_cents }]) },
    ]);
  };

  return (
    <>
      <PageHeader title="Relatórios" text="Vendas de um evento, já sem as canceladas.">
        {event?.status === 'closed' && <Link href={`/dashboard/settlement/${event.id}`} className="inline-flex min-h-10 items-center rounded-lg border border-gray-300 bg-white px-4 py-2 text-sm font-medium text-gray-800 hover:bg-gray-50">Acerto final</Link>}
        <Button onClick={download} disabled={!r?.totals.count}><FileSpreadsheet className="h-4 w-4" />Exportar para Excel</Button>
      </PageHeader>
      <div className="mb-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        <OrganizerSelect owners={owners} value={org} onChange={(v) => { setOrg(v); setPicked(''); setF(NONE); }} />
        <Select label="Evento" value={event?.id ?? ''} onChange={(e) => { setPicked(e.target.value); setF(NONE); }}>
          {!event && <option value="">Sem eventos</option>}
          {events.map((e) => <option key={e.id} value={e.id}>{e.name} ({EVENT_STATUS[e.status]})</option>)}
        </Select>
        <Select label="Bar" value={f.bar_id} onChange={(e) => change('bar_id', e.target.value)}>
          <option value="">Todos</option>
          {options.data?.bars.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
        </Select>
        <Select label="Vendedor" value={f.seller_id} onChange={(e) => change('seller_id', e.target.value)}>
          <option value="">Todos</option>
          {options.data?.sellers.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </Select>
        <Field label="Desde" type="datetime-local" value={f.from} onChange={(e) => change('from', e.target.value)} />
        <Field label="Até" type="datetime-local" value={f.to} onChange={(e) => change('to', e.target.value)} />
      </div>
      {filtered && <p className="mb-4"><LinkButton onClick={() => setF(NONE)}>Limpar filtros</LinkButton></p>}
      <ErrorBox retry={load.reload}>{owners.error || load.error}</ErrorBox>
      {load.loading && !load.error && <p role="status" className="text-gray-600">A carregar…</p>}
      {r && (
        <div className="space-y-8">
          <div className="grid gap-4 sm:grid-cols-3">
            <Stat label="Total vendido" value={money(r.totals.amount_cents)} />
            <Stat label="Vendas" value={String(r.totals.count)} note={r.totals.count ? `Média de ${money(Math.round(r.totals.amount_cents / r.totals.count))} por venda` : undefined} />
            <Stat label="Produtos vendidos" value={String(r.totals.items)} />
          </div>
          {r.by_hour.length > 0 && <Hours rows={r.by_hour} />}
          <section>
            <h2 className="mb-3 text-lg font-semibold">Produtos por bar</h2>
            <Table rows={r.by_bar_product} id={(p) => p.bar_id + p.product_id + p.unit_price_cents} empty="Sem vendas com estes filtros." cols={[
              { head: 'Bar', cell: (p) => p.bar_name },
              { head: 'Produto', cell: (p) => <span className="font-medium">{p.product_name}</span> },
              { head: 'Preço', right: true, cell: (p) => money(p.unit_price_cents) },
              { head: 'Quantidade', right: true, cell: (p) => p.quantity },
              { head: 'Total', right: true, cell: (p) => <strong>{money(p.total_cents)}</strong> },
            ]} />
          </section>
          <div className="grid gap-8 xl:grid-cols-2">
            <Totals title="Por bar" head="Bar" rows={r.by_bar} />
            <Totals title="Por vendedor" head="Vendedor" rows={r.by_seller} />
          </div>
        </div>
      )}
    </>
  );
}

const Stat = ({ label, value, note }: { label: string; value: string; note?: string }) => (
  <div className="rounded-xl border border-gray-200 bg-white p-5">
    <p className="text-sm text-gray-600">{label}</p>
    <p className="mt-1 text-2xl font-bold">{value}</p>
    {note && <p className="mt-1 text-xs text-gray-600">{note}</p>}
  </div>
);

const Totals = ({ title, head, rows }: { title: string; head: string; rows: Group[] }) => (
  <section>
    <h2 className="mb-3 text-lg font-semibold">{title}</h2>
    <Table rows={rows} id={(x) => x.id} empty="Sem vendas com estes filtros." cols={[
      { head, cell: (x) => <span className="font-medium">{x.name}</span> },
      { head: 'Vendas', right: true, cell: (x) => x.count },
      { head: 'Total', right: true, cell: (x) => <strong>{money(x.amount_cents)}</strong> },
    ]} />
  </section>
);

interface Slot { at: number; count: number; amount: number }

/** Preenche as horas sem vendas, para o tempo ter a escala certa. Acima de três dias, junta por dia. */
function slots(rows: SalesReport['by_hour']) {
  const first = Date.parse(rows[0].hour);
  const hours = (Date.parse(rows[rows.length - 1].hour) - first) / HOUR + 1;
  const daily = hours > 72;
  const start = (t: number) => (daily ? new Date(t).setHours(0, 0, 0, 0) : t);
  const map = new Map<number, Slot>();
  for (let i = 0; i < hours; i++) {
    const at = start(first + i * HOUR);
    if (!map.has(at)) map.set(at, { at, count: 0, amount: 0 });
  }
  for (const r of rows) {
    const s = map.get(start(Date.parse(r.hour)))!;
    s.count += r.count;
    s.amount += r.amount_cents;
  }
  return { daily, list: [...map.values()] };
}

function Hours({ rows }: { rows: SalesReport['by_hour'] }) {
  const { daily, list } = slots(rows);
  const [hover, setHover] = useState<number>();
  const [table, setTable] = useState(false);
  const best = list.reduce((a, b) => (b.amount > a.amount ? b : a));
  const day = (t: number) => new Date(t).toLocaleDateString('pt-PT', { day: '2-digit', month: '2-digit' });
  const label = (s: Slot) => (daily ? day(s.at) : `${day(s.at)}, das ${new Date(s.at).getHours()}h às ${new Date(s.at + HOUR).getHours()}h`);
  const shown = (hover !== undefined && list[hover]) || best;
  const every = Math.ceil(list.length / 12);
  return (
    <section className="rounded-xl border border-gray-200 bg-white p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h2 className="text-lg font-semibold">Vendas por {daily ? 'dia' : 'hora'}</h2>
        <LinkButton onClick={() => setTable(!table)}>{table ? 'Ver gráfico' : 'Ver em tabela'}</LinkButton>
      </div>
      {table ? (
        <div className="mt-3"><Table rows={list.filter((s) => s.count)} id={(s) => String(s.at)} empty="" cols={[
          { head: daily ? 'Dia' : 'Hora', cell: label },
          { head: 'Vendas', right: true, cell: (s) => s.count },
          { head: 'Total', right: true, cell: (s) => <strong>{money(s.amount)}</strong> },
        ]} /></div>
      ) : (
        <>
          <p aria-live="polite" className="mt-1 text-sm text-gray-700">{shown === best && <strong>{daily ? 'Melhor dia: ' : 'Hora de ponta: '}</strong>}{label(shown)} · {money(shown.amount)} · {shown.count} {shown.count === 1 ? 'venda' : 'vendas'}</p>
          <div className="mt-4 overflow-x-auto" onMouseLeave={() => setHover(undefined)}>
            <div style={{ minWidth: list.length * 14 }}>
              <div className="flex h-48 border-b border-gray-300">
                {list.map((s, i) => (
                  <button key={s.at} type="button" aria-label={`${label(s)}: ${money(s.amount)}`} onMouseEnter={() => setHover(i)} onFocus={() => setHover(i)} onClick={() => setHover(i)}
                    className="flex h-full min-w-0 flex-1 items-end justify-center px-px hover:bg-gray-50 focus-visible:bg-gray-100 focus-visible:outline-none">
                    <span className={`w-full max-w-10 rounded-t ${s === shown ? 'bg-blue-800' : 'bg-blue-600'}`} style={{ height: s.amount ? `max(2px, ${(s.amount / best.amount) * 100}%)` : 0 }} />
                  </button>
                ))}
              </div>
              <div className="flex text-xs text-gray-600" aria-hidden>
                {list.map((s, i) => <span key={s.at} className="min-w-0 flex-1 overflow-visible whitespace-nowrap pt-1 text-center">{i % every === 0 ? (daily ? day(s.at) : `${new Date(s.at).getHours()}h`) : ''}</span>)}
              </div>
            </div>
          </div>
          {!daily && <p className="mt-2 text-xs text-gray-600">De {date(new Date(list[0].at).toISOString())} a {date(new Date(list[list.length - 1].at + HOUR).toISOString())}</p>}
        </>
      )}
    </section>
  );
}
