'use client';

import { canManage, useUser } from '@/components/shell';
import { useOwners } from '@/components/scope';
import { ActiveBadge, Button, Check, ErrorBox, Field, FormModal, LinkButton, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { date, fromCents, money, toCents } from '@/lib/format';
import type { Bar, BarProduct, Product, Terminal, User } from '@/lib/types';
import { ArrowLeft, Plus } from 'lucide-react';
import Link from 'next/link';
import { useParams } from 'next/navigation';
import { useState } from 'react';

type Action = { kind: 'add' } | { kind: 'edit' | 'remove'; p: BarProduct } | { kind: 'addUser' } | { kind: 'removeUser'; u: User } | { kind: 'addTerminal' } | { kind: 'removeTerminal'; t: Terminal };

export default function BarPage() {
  const { id } = useParams<{ id: string }>();
  const me = useUser();
  const manage = canManage(me);
  const pass = !!me.free_pass;
  const owners = useOwners();
  const bars = useApi<{ bars: Bar[] }>('/bars');
  const bar = bars.data?.bars.find((b) => b.id === id);
  const items = useApi<{ products: BarProduct[] }>(`/bars/${id}/products`);
  const catalog = useApi<{ products: Product[] }>(manage && bar ? `/products?organizer_id=${bar.organizer_id}` : null);
  const staff = useApi<{ users: User[] }>(manage ? `/bars/${id}/users` : null);
  const sellers = useApi<{ users: User[] }>(manage ? '/users?role=seller' : null);
  const terminals = useApi<{ terminals: Terminal[] }>(manage ? '/terminals' : null);
  const mine = terminals.data?.terminals.filter((t) => t.bar_id === id);
  // Os livres aparecem primeiro; os que estão noutro bar dizem de onde saem.
  const others = (terminals.data?.terminals ?? []).filter((t) => t.active && t.type === 'sales' && t.bar_id !== id).sort((a, b) => Number(!!a.bar_id) - Number(!!b.bar_id));
  const barName = (x: string) => {
    const b = bars.data?.bars.find((y) => y.id === x);
    return [b?.name, owners.event(b?.event_id)?.name].filter(Boolean).join(', ');
  };
  const [action, setAction] = useState<Action>();
  const close = () => setAction(undefined);

  const available = catalog.data?.products.filter((p) => p.active && !items.data?.products.some((i) => i.product_id === p.id)) ?? [];
  const free = sellers.data?.users.filter((u) => u.active && (!u.organizer_id || u.organizer_id === bar?.organizer_id) && !staff.data?.users.some((s) => s.id === u.id)) ?? [];
  const setProduct = (pid: string, f: FormData, active: boolean) => {
    const price = String(f.get('price')).trim();
    return api('PUT', `/bars/${id}/products/${pid}`, { price_cents: price ? toCents(price) : null, active });
  };

  return (
    <>
      <Link href="/dashboard/bars" className="mb-3 inline-flex items-center gap-1 text-sm text-blue-700 hover:underline"><ArrowLeft className="h-4 w-4" />Bares</Link>
      <ErrorBox retry={bars.reload}>{bars.error || (bars.data && !bar && 'Bar não encontrado.')}</ErrorBox>
      <PageHeader title={bar?.name ?? 'Bar'} text={bar && [owners.organizer(bar.organizer_id)?.name, owners.event(bar.event_id)?.name ?? 'Sem evento'].filter(Boolean).join(' · ')}>{manage && <Button onClick={() => setAction({ kind: 'add' })}><Plus className="h-4 w-4" />Adicionar produto</Button>}</PageHeader>
      <Table rows={items.data?.products} load={items} id={(p) => p.product_id} empty="Este bar ainda não tem produtos." cols={[
        { head: 'Produto', cell: (p) => <span className="font-medium">{p.name}</span> },
        { head: 'Categoria', cell: (p) => p.category || '—' },
        { head: 'Preço base', right: true, cell: (p) => money(p.catalog_price_cents) },
        { head: 'Preço neste bar', right: true, cell: (p) => <strong>{money(p.price_cents)}</strong> },
        { head: 'Venda', cell: (p) => <ActiveBadge active={p.active} /> },
        ...(manage ? [{ head: '', cell: (p: BarProduct) => (
          <div className="flex justify-end gap-3">
            <LinkButton onClick={() => setAction({ kind: 'edit', p })}>Editar</LinkButton>
            <LinkButton onClick={() => setAction({ kind: 'remove', p })}>Remover</LinkButton>
          </div>
        ) }] : []),
      ]} />
      {manage && (
        <section className="mt-10">
          <div className="mb-3 flex items-center justify-between gap-4">
            <h2 className="text-lg font-semibold">Vendedores</h2>
            <Button variant="secondary" onClick={() => setAction({ kind: 'addUser' })}><Plus className="h-4 w-4" />Associar vendedor</Button>
          </div>
          <Table rows={staff.data?.users} load={staff} id={(u) => u.id} empty="Sem vendedores: ninguém consegue vender neste bar." cols={[
            { head: 'Utilizador', cell: (u) => u.username },
            { head: 'Nome', cell: (u) => u.name || '—' },
            { head: 'Estado', cell: (u) => <ActiveBadge active={u.active} /> },
            { head: '', cell: (u) => <LinkButton onClick={() => setAction({ kind: 'removeUser', u })}>Remover</LinkButton> },
          ]} />
        </section>
      )}
      {manage && (
        <section className="mt-10">
          <div className="mb-3 flex items-center justify-between gap-4">
            <div>
              <h2 className="text-lg font-semibold">Terminais</h2>
              <p className="text-sm text-gray-600">{pass ? 'Escolha entre os terminais que a Etickets lhe entregou.' : `Pedidos: ${bar?.terminals_wanted ?? '—'}. Os terminais são criados e activados pela Etickets.`}</p>
            </div>
            {pass && <Button variant="secondary" onClick={() => setAction({ kind: 'addTerminal' })}><Plus className="h-4 w-4" />Associar terminal</Button>}
          </div>
          <Table rows={mine} load={terminals} id={(t) => t.id} empty="Ainda não há terminais atribuídos a este bar." cols={[
            { head: 'Terminal', cell: (t) => t.code },
            { head: 'Último contacto', cell: (t) => (t.last_seen_at ? date(t.last_seen_at) : 'Nunca') },
            { head: 'Estado', cell: (t) => <ActiveBadge active={t.active} /> },
            ...(pass ? [{ head: '', cell: (t: Terminal) => <LinkButton onClick={() => setAction({ kind: 'removeTerminal', t })}>Remover</LinkButton> }] : []),
          ]} />
        </section>
      )}

      {action?.kind === 'add' && (
        <FormModal title="Adicionar produto" submit="Adicionar" onClose={close} onSubmit={async (f) => { await setProduct(String(f.get('product')), f, true); items.reload(); }}>
          {!!catalog.data?.products.length && available.length === 0 && <p className="text-sm text-gray-700">Todos os produtos activos deste organizador já estão no bar.</p>}
          {catalog.data?.products.length === 0 && <p className="text-sm text-gray-700">Crie primeiro os produtos na página Produtos.</p>}
          <Select label="Produto" name="product" required defaultValue="">
            <option value="" disabled>Escolha</option>
            {available.map((p) => <option key={p.id} value={p.id}>{p.name} ({money(p.price_cents)})</option>)}
          </Select>
          <Field label="Preço neste bar (MZN)" name="price" inputMode="decimal" hint="Deixe vazio para usar o preço base." />
        </FormModal>
      )}
      {action?.kind === 'edit' && (
        <FormModal title={`${action.p.name} em ${bar?.name ?? 'bar'}`} onClose={close} onSubmit={async (f) => { await setProduct(action.p.product_id, f, f.has('active')); items.reload(); }}>
          <Field label="Preço neste bar (MZN)" name="price" inputMode="decimal" defaultValue={action.p.bar_price_cents === null ? '' : fromCents(action.p.bar_price_cents)}
            hint={`Deixe vazio para usar o preço base (${money(action.p.catalog_price_cents)}).`} />
          <Check label="À venda neste bar" name="active" defaultChecked={action.p.active} />
        </FormModal>
      )}
      {action?.kind === 'remove' && (
        <FormModal title={`Remover ${action.p.name}`} submit="Remover" danger onClose={close} onSubmit={async () => { await api('DELETE', `/bars/${id}/products/${action.p.product_id}`); items.reload(); }}>
          <p>O produto deixa de estar à venda neste bar. As vendas já feitas mantêm-se.</p>
        </FormModal>
      )}
      {action?.kind === 'addUser' && (
        <FormModal title="Associar vendedor" submit="Associar" onClose={close} onSubmit={async (f) => { await api('PUT', `/bars/${id}/users/${f.get('user')}`); staff.reload(); }}>
          {sellers.data && free.length === 0 && <p className="text-sm text-gray-700">Não há vendedores livres. Crie-os na página Utilizadores.</p>}
          <Select label="Vendedor" name="user" required defaultValue="">
            <option value="" disabled>Escolha</option>
            {free.map((u) => <option key={u.id} value={u.id}>{u.username}{u.name && ` (${u.name})`}</option>)}
          </Select>
        </FormModal>
      )}
      {action?.kind === 'addTerminal' && (
        <FormModal title="Associar terminal" submit="Associar" onClose={close} onSubmit={async (f) => { await api('PATCH', `/terminals/${f.get('terminal')}`, { bar_id: id }); terminals.reload(); }}>
          {terminals.data && others.length === 0 && <p className="text-sm text-gray-700">Não tem mais terminais. Peça-os à Etickets.</p>}
          <Select label="Terminal" name="terminal" required defaultValue="">
            <option value="" disabled>Escolha</option>
            {others.map((t) => <option key={t.id} value={t.id}>{t.code} ({t.bar_id ? `sai de ${barName(t.bar_id)}` : 'livre'})</option>)}
          </Select>
          <p className="text-sm text-gray-700">Se o terminal já estiver ligado, saia da app e volte a entrar para aparecer este bar.</p>
        </FormModal>
      )}
      {action?.kind === 'removeTerminal' && (
        <FormModal title={`Remover ${action.t.code}`} submit="Remover" danger onClose={close} onSubmit={async () => { await api('PATCH', `/terminals/${action.t.id}`, { remove_bar: true }); terminals.reload(); }}>
          <p>O terminal deixa de vender neste bar e fica livre para outro.</p>
        </FormModal>
      )}
      {action?.kind === 'removeUser' && (
        <FormModal title={`Remover ${action.u.username}`} submit="Remover" danger onClose={close} onSubmit={async () => { await api('DELETE', `/bars/${id}/users/${action.u.id}`); staff.reload(); }}>
          <p>Este vendedor deixa de poder vender neste bar.</p>
        </FormModal>
      )}
    </>
  );
}
