'use client';

import { Badge, Button, Check, ErrorBox, Field, FormModal, LinkButton, Modal, PageHeader, Pager, Select, Table } from '@/components/ui';
import { api, useApi } from '@/lib/api';
import type { Card } from '@/lib/types';
import { Plus, Upload } from 'lucide-react';
import { useState } from 'react';

const SIZE = 50;
const BATCH = 500;

export default function CardsPage() {
  const [page, setPage] = useState(1);
  const [number, setNumber] = useState('');
  const [status, setStatus] = useState('');
  const query = new URLSearchParams({ page: String(page), limit: String(SIZE) });
  if (number) query.set('card_number', number);
  if (status) query.set('status', status);
  const load = useApi<{ cards: Card[]; total: number }>(`/cards?${query}`);
  const [form, setForm] = useState<Card | 'new'>();
  const [importing, setImporting] = useState(false);
  const c = form === 'new' ? undefined : form;

  return (
    <>
      <PageHeader title="Cartões" text="Um cartão serve em qualquer evento; o saldo é separado por evento.">
        <Button variant="secondary" onClick={() => setImporting(true)}><Upload className="h-4 w-4" />Importar CSV</Button>
        <Button onClick={() => setForm('new')}><Plus className="h-4 w-4" />Novo cartão</Button>
      </PageHeader>
      <form className="mb-4 grid max-w-2xl items-end gap-3 sm:grid-cols-[1fr_1fr_auto]" onSubmit={(e) => {
        e.preventDefault();
        setNumber(String(new FormData(e.currentTarget).get('number')).replace(/\s/g, ''));
        setPage(1);
      }}>
        <Field label="Número completo" name="number" type="search" inputMode="numeric" />
        <Select label="Estado" value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }}>
          <option value="">Todos</option>
          <option value="active">Activos</option>
          <option value="blocked">Bloqueados</option>
        </Select>
        <Button type="submit" variant="secondary">Procurar</Button>
      </form>
      <Table rows={load.data?.cards} load={load} id={(r) => r.id} empty="Nenhum cartão encontrado." cols={[
        { head: 'Número', cell: (r) => <span className="font-medium tabular-nums">{r.card_number}</span> },
        { head: 'UID NFC', cell: (r) => (r.nfc_uid ? <span className="font-mono">{r.nfc_uid}</span> : 'Por associar') },
        { head: 'PIN', cell: (r) => (r.has_pin ? 'Definido' : 'Sem PIN') },
        { head: 'Estado', cell: (r) => <Badge tone={r.status === 'active' ? 'green' : 'red'}>{r.status === 'active' ? 'Activo' : 'Bloqueado'}</Badge> },
        { head: '', cell: (r) => <LinkButton onClick={() => setForm(r)}>Editar</LinkButton> },
      ]} />
      {load.data && <Pager page={page} total={load.data.total} size={SIZE} onPage={setPage} />}
      {form && (
        <FormModal title={c ? `Cartão ${c.card_number}` : 'Novo cartão'} onClose={() => setForm(undefined)} onSubmit={async (f) => {
          const uid = String(f.get('nfc_uid')).trim();
          const nfc = uid && uid !== c?.nfc_uid ? { nfc_uid: uid } : {};
          await (c ? api('PATCH', `/cards/${c.id}`, { status: f.has('blocked') ? 'blocked' : 'active', ...nfc })
            : api('POST', '/cards', { card_number: f.get('card_number'), qr_code: f.get('qr_code'), ...nfc }));
          load.reload();
        }}>
          {!c && (
            <>
              <Field label="Número impresso" name="card_number" inputMode="numeric" hint="6 a 20 dígitos. Vazio gera um número novo." />
              <Field label="Conteúdo do QR" name="qr_code" maxLength={200} hint="O texto que o QR contém. Vazio gera um novo." />
            </>
          )}
          <Field label="UID NFC" name="nfc_uid" defaultValue={c?.nfc_uid ?? ''} placeholder="Ex.: 1A2B3C4D" hint="Hexadecimal, tal como aparece no teste NFC da app." />
          {c && <Check label="Bloqueado em todos os eventos" name="blocked" defaultChecked={c.status === 'blocked'} />}
        </FormModal>
      )}
      {importing && <ImportCards onClose={() => setImporting(false)} onDone={load.reload} />}
    </>
  );
}

interface Row { card_number: string; qr_code: string; nfc_uid?: string }

function parse(text: string): Row[] {
  const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/).filter((l) => l.trim());
  const sep = lines[0]?.includes(';') ? ';' : ',';
  const split = (l: string) => l.split(sep).map((v) => v.trim().replace(/^"(.*)"$/, '$1'));
  const head = split(lines.shift() ?? '').map((h) => h.toLowerCase());
  const at = { n: head.indexOf('card_number'), q: head.indexOf('qr_code'), u: head.indexOf('nfc_uid') };
  if (at.n < 0) throw new Error('A primeira linha deve ter os nomes das colunas, incluindo card_number.');
  if (!lines.length) throw new Error('O ficheiro não tem cartões.');
  return lines.map((l, i) => {
    const v = split(l);
    // O Excel converte números longos para 1,23E+11 e estraga-os sem avisar.
    if (!/^\d{6,20}$/.test(v[at.n] ?? '')) throw new Error(`Linha ${i + 2}: número inválido "${v[at.n] ?? ''}". Guarde a coluna como texto.`);
    return { card_number: v[at.n], qr_code: at.q < 0 ? '' : (v[at.q] ?? ''), ...(at.u >= 0 && v[at.u] ? { nfc_uid: v[at.u] } : {}) };
  });
}

function ImportCards({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [rows, setRows] = useState<Row[]>();
  const [done, setDone] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const finished = !!rows && done === rows.length;

  async function run() {
    if (!rows) return;
    setBusy(true);
    setError('');
    let at = done; // depois de um erro, continua a partir do lote que falhou
    try {
      while (at < rows.length) {
        const batch = rows.slice(at, at + BATCH);
        await api('POST', '/cards/import', { cards: batch });
        at += batch.length;
        setDone(at);
      }
    } catch (e) {
      setError(`Lote a partir da linha ${at + 2} do ficheiro, não gravado: ${(e as Error).message}`);
    }
    setBusy(false);
    onDone();
  }

  return (
    <Modal title="Importar cartões" onClose={() => !busy && onClose()}>
      <div className="space-y-4">
        <p className="text-sm text-gray-700">CSV com as colunas <code>card_number</code>, <code>qr_code</code> e <code>nfc_uid</code>. As duas últimas são opcionais: sem QR é gerado um novo, por isso preencha-o se já estiver impresso.</p>
        <Field label="Ficheiro CSV" type="file" accept=".csv,text/csv" disabled={busy} onChange={async (e) => {
          const file = e.target.files?.[0];
          setRows(undefined); setDone(0); setError('');
          if (!file) return;
          try { setRows(parse(await file.text())); } catch (err) { setError((err as Error).message); }
        }} />
        {rows && (
          <div role="status">
            <p className="mb-1 text-sm">{done} de {rows.length} cartões importados</p>
            <progress value={done} max={rows.length} className="w-full accent-blue-600" />
          </div>
        )}
        <ErrorBox>{error}</ErrorBox>
        <div className="flex justify-end gap-3">
          <Button variant="secondary" onClick={onClose} disabled={busy}>Fechar</Button>
          <Button onClick={run} busy={busy} disabled={!rows || finished}>{done && !finished ? 'Tentar de novo' : 'Importar'}</Button>
        </div>
      </div>
    </Modal>
  );
}
