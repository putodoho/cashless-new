const number = new Intl.NumberFormat('pt-PT', { minimumFractionDigits: 2, maximumFractionDigits: 2, useGrouping: 'always' } as Intl.NumberFormatOptions);
/** Pontos base → "3,5%". */
export const percent = (bp: number) => `${String(bp / 100).replace('.', ',')}%`;
const dateTime = new Intl.DateTimeFormat('pt-PT', { dateStyle: 'short', timeStyle: 'short' });
const dayOnly = new Intl.DateTimeFormat('pt-PT', { dateStyle: 'short' });

export const money = (cents: number) => `${number.format(cents / 100)} MZN`;
export const day = (iso: string) => dayOnly.format(new Date(iso));
export const date = (iso: string | null | undefined) => (iso ? dateTime.format(new Date(iso)) : '—');

/** "150" ou "150,50" → 15050. Trabalha sobre texto para não arredondar. */
export function toCents(text: string): number {
  const m = /^(\d{1,9})(?:[.,](\d{1,2}))?$/.exec(text.replace(/\s/g, ''));
  if (!m) throw new Error(`Valor inválido: "${text}". Use, por exemplo, 150 ou 150,50.`);
  return Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
}

/** "3,5" → 350 pontos base. */
export function toPercent(text: string) {
  const bp = toCents(text);
  if (bp > 10000) throw new Error('A percentagem não pode passar de 100%.');
  return bp;
}

/** 15050 → "150,50", para preencher campos. */
export const fromCents = (cents: number) => `${Math.floor(cents / 100)},${String(cents % 100).padStart(2, '0')}`;

/** Estado da anuidade: avisa 30 dias antes do fim. */
export function planState(until: string, now: number) {
  const left = Date.parse(until) - now;
  return left < 0 ? 'expired' : left < 30 * 86400000 ? 'ending' : 'ok';
}

/** Data ISO → valor de um campo datetime-local, na hora desta máquina. */
export function toLocalInput(iso: string) {
  const d = new Date(iso);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

export const ROLES = {
  admin: 'Administrador',
  supervisor: 'Supervisor',
  recharge_operator: 'Operador de recarga',
  seller: 'Vendedor',
  organizer: 'Organizador',
  organizer_viewer: 'Consulta do organizador',
} as const;
export const EVENT_STATUS = { draft: 'Rascunho', submitted: 'Por aprovar', active: 'Activo', closed: 'Fechado' } as const;
export const TX_TYPES = { recharge: 'Recarga', purchase: 'Compra', refund: 'Devolução', reversal: 'Cancelamento' } as const;
