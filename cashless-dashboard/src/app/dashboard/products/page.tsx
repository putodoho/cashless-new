'use client';

import { canManage, useUser } from '@/components/shell';
import { ActiveBadge, Button, Check, Field, FormModal, LinkButton, MoneyField, PageHeader, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import { fromCents, money, toCents } from '@/lib/format';
import type { Organizer, Product } from '@/lib/types';
import { Plus } from 'lucide-react';
import { useState } from 'react';

export default function ProductsPage() {
  const me = useUser();
  const admin = me.role === 'admin';
  const manage = canManage(me);
  const load = useApi<{ products: Product[] }>('/products');
  const orgs = useApi<{ organizers: Organizer[] }>(admin ? '/organizers' : null);
  const [org, setOrg] = useState('');
  const [search, setSearch] = useState('');
  const [form, setForm] = useState<Product | 'new'>();
  const q = search.trim().toLowerCase();
  const rows = load.data?.products.filter((p) => (!org || p.organizer_id === org) && (!q || `${p.name} ${p.category}`.toLowerCase().includes(q)));
  const categories = [...new Set(load.data?.products.map((p) => p.category).filter(Boolean))];
  const p = form === 'new' ? undefined : form;

  return (
    <>
      <PageHeader title="Produtos" text="Catálogo base. O preço pode ser diferente em cada bar.">
        {manage && <Button onClick={() => setForm('new')}><Plus className="h-4 w-4" />Novo produto</Button>}
      </PageHeader>
      <div className="mb-4 grid max-w-2xl gap-3 sm:grid-cols-2">
        <Field label="Procurar" type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Nome ou categoria" />
        {admin && <Select label="Organizador" value={org} onChange={(e) => setOrg(e.target.value)}>
          <option value="">Todos</option>
          {orgs.data?.organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
        </Select>}
      </div>
      <Table rows={rows} load={load} id={(r) => r.id} empty="Nenhum produto encontrado." cols={[
        { head: 'Produto', cell: (r) => <span className="font-medium">{r.name}</span> },
        { head: 'Categoria', cell: (r) => r.category || '—' },
        ...(admin ? [{ head: 'Organizador', cell: (r: Product) => orgs.data?.organizers.find((o) => o.id === r.organizer_id)?.name ?? '—' }] : []),
        { head: 'Preço base', right: true, cell: (r) => money(r.price_cents) },
        { head: 'Estado', cell: (r) => <ActiveBadge active={r.active} /> },
        ...(manage ? [{ head: '', cell: (r: Product) => <LinkButton onClick={() => setForm(r)}>Editar</LinkButton> }] : []),
      ]} />
      {form && (
        <FormModal title={p ? `Editar ${p.name}` : 'Novo produto'} onClose={() => setForm(undefined)} onSubmit={async (f) => {
          const body = { name: String(f.get('name')).trim(), category: String(f.get('category')).trim(), description: String(f.get('description')), price_cents: toCents(String(f.get('price'))) };
          await (p ? api('PATCH', `/products/${p.id}`, { ...body, active: f.has('active') }) : api('POST', '/products', { ...body, ...(admin ? { organizer_id: f.get('organizer_id') } : {}) }));
          load.reload();
        }}>
          {!p && admin && (
            <Select label="Organizador" name="organizer_id" required defaultValue={org}>
              <option value="" disabled>Escolha</option>
              {orgs.data?.organizers.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
            </Select>
          )}
          <Field label="Nome" name="name" defaultValue={p?.name} required maxLength={150} />
          <Field label="Categoria" name="category" list="categories" defaultValue={p?.category} placeholder="Ex.: Cervejas" />
          <datalist id="categories">{categories.map((c) => <option key={c} value={c} />)}</datalist>
          <Field label="Descrição (opcional)" name="description" defaultValue={p?.description} />
          <MoneyField label="Preço base" name="price" defaultValue={p && fromCents(p.price_cents)} required />
          {p && <Check label="Activo (desactivar retira-o de todos os bares)" name="active" defaultChecked={p.active} />}
        </FormModal>
      )}
    </>
  );
}
