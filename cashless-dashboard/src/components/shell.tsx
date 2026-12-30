'use client';

import { useApi, session } from '@/lib/api';
import { day, planState, ROLES } from '@/lib/format';
import type { Me, Role, User } from '@/lib/types';
import {
  ArrowLeftRight, Banknote, BarChart3, Building2, Calendar, CreditCard, KeyRound, LayoutDashboard,
  LogOut, Menu, Package, ScrollText, Smartphone, Store, Users, Wallet, X,
} from 'lucide-react';
import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { Button, ErrorBox } from './ui';

const UserContext = createContext<Me | null>(null);
export function useUser() {
  const user = useContext(UserContext);
  if (!user) throw new Error('useUser fora do painel');
  return user;
}

/** Quem pode criar e alterar eventos, bares, produtos e vendedores. O servidor volta a verificar. */
export const canManage = (u: User) => u.role === 'admin' || u.role === 'organizer';

const viewers: Role[] = ['admin', 'supervisor', 'organizer', 'organizer_viewer'];
const managers: Role[] = ['admin', 'organizer'];
const admin: Role[] = ['admin'];
const menu: { href: string; title: string; icon: typeof Menu; roles: Role[]; only?: (u: Me) => boolean }[] = [
  { href: '/dashboard', title: 'Resumo', icon: LayoutDashboard, roles: viewers },
  { href: '/dashboard/events', title: 'Eventos', icon: Calendar, roles: viewers },
  { href: '/dashboard/reports', title: 'Relatórios', icon: BarChart3, roles: viewers },
  { href: '/dashboard/transactions', title: 'Transacções', icon: ArrowLeftRight, roles: viewers },
  { href: '/dashboard/cash', title: 'Caixas', icon: Wallet, roles: viewers, only: (u) => u.sees_money },
  { href: '/dashboard/bars', title: 'Bares', icon: Store, roles: viewers },
  { href: '/dashboard/products', title: 'Produtos', icon: Package, roles: viewers },
  { href: '/dashboard/cards', title: 'Cartões', icon: CreditCard, roles: admin },
  { href: '/dashboard/terminals', title: 'Terminais', icon: Smartphone, roles: managers, only: (u) => u.role === 'admin' || u.self_managed },
  { href: '/dashboard/users', title: 'Utilizadores', icon: Users, roles: managers },
  { href: '/dashboard/organizers', title: 'Organizadores', icon: Building2, roles: admin },
  { href: '/dashboard/payment-methods', title: 'Pagamentos', icon: Banknote, roles: admin },
  { href: '/dashboard/audit', title: 'Auditoria', icon: ScrollText, roles: admin },
  { href: '/dashboard/account', title: 'A minha conta', icon: KeyRound, roles: viewers },
];

const allowed = (m: (typeof menu)[number], u: Me) => m.roles.includes(u.role) && (!m.only || m.only(u));

/** Lembra o organizador de renovar a anuidade antes de precisar de um evento novo. */
function PlanNotice({ user: u }: { user: Me }) {
  const [now] = useState(() => Date.now());
  if (u.role !== 'organizer' || !u.self_managed || !u.plan_until) return null;
  const state = planState(u.plan_until, now);
  if (state === 'ok') return null;
  return (
    <p role="status" className={`mb-6 rounded-lg border p-4 text-sm print:hidden ${state === 'expired' ? 'border-red-200 bg-red-50 text-red-800' : 'border-amber-200 bg-amber-50 text-amber-900'}`}>
      {state === 'expired'
        ? <><strong>A sua anuidade terminou em {day(u.plan_until)}.</strong> Os eventos abertos continuam até ao fim, incluindo as devoluções, mas não pode criar novos. Fale com a Etickets para renovar.</>
        : <><strong>A sua anuidade termina em {day(u.plan_until)}.</strong> Depois dessa data não poderá criar eventos novos. Fale com a Etickets para renovar.</>}
    </p>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  const router = useRouter();
  const path = usePathname();
  const [open, setOpen] = useState(false);
  // O perfil vem sempre do servidor, nunca de dados guardados no browser.
  const { data: user, error, reload } = useApi<Me>('/auth/me');

  useEffect(() => {
    if (!session.token()) router.replace('/login');
  }, [router]);

  if (!user) {
    return <div className="mx-auto max-w-md p-10">{error ? <ErrorBox retry={reload}>{error}</ErrorBox> : <p role="status" className="text-center text-gray-600">A carregar…</p>}</div>;
  }
  if (!viewers.includes(user.role)) {
    return (
      <div className="mx-auto max-w-md space-y-4 p-10 text-center">
        <p className="text-gray-800">O perfil {ROLES[user.role]} trabalha na aplicação do terminal e não tem acesso ao painel.</p>
        <Button onClick={session.end}>Sair</Button>
      </div>
    );
  }
  const isHere = (href: string) => path === href || (href !== '/dashboard' && path.startsWith(href + '/'));
  const current = menu.find((m) => isHere(m.href));

  return (
    <UserContext.Provider value={user}>
      <div className="min-h-screen bg-gray-50 text-gray-900 print:bg-white">
        <header className="flex h-14 items-center gap-3 border-b border-gray-200 bg-white px-4 lg:hidden print:hidden">
          <button onClick={() => setOpen(true)} aria-label="Abrir menu" className="p-2"><Menu className="h-6 w-6" /></button>
          <span className="font-bold">Cashless</span>
        </header>
        {open && <div className="fixed inset-0 z-40 bg-black/50 lg:hidden" onClick={() => setOpen(false)} />}
        <aside className={`fixed inset-y-0 left-0 z-50 flex w-64 flex-col border-r border-gray-200 bg-white print:hidden lg:visible lg:translate-x-0 ${open ? '' : 'invisible -translate-x-full'}`}>
          <div className="flex h-16 shrink-0 items-center justify-between border-b border-gray-200 px-6">
            <span className="flex items-center gap-2 text-lg font-bold">
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-blue-500 to-purple-600"><CreditCard className="h-5 w-5 text-white" /></span>
              Cashless
            </span>
            <button onClick={() => setOpen(false)} aria-label="Fechar menu" className="p-2 lg:hidden"><X className="h-5 w-5" /></button>
          </div>
          <nav className="flex-1 space-y-0.5 overflow-y-auto p-3">
            {menu.filter((m) => allowed(m, user)).map(({ href, title, icon: Icon }) => (
              <Link key={href} href={href} onClick={() => setOpen(false)} aria-current={isHere(href) ? 'page' : undefined}
                className={`flex items-center gap-3 rounded-lg px-4 py-2.5 text-sm ${isHere(href) ? 'bg-blue-50 font-medium text-blue-700' : 'text-gray-700 hover:bg-gray-50'}`}>
                <Icon className="h-5 w-5" />{title}
              </Link>
            ))}
          </nav>
          <div className="flex shrink-0 items-center gap-3 border-t border-gray-200 p-4">
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{user.name || user.username}</p>
              <p className="text-xs text-gray-600">{ROLES[user.role]}</p>
            </div>
            <button onClick={session.end} aria-label="Sair" title="Sair" className="p-2 text-gray-500 hover:text-red-600"><LogOut className="h-5 w-5" /></button>
          </div>
        </aside>
        <main className="p-4 lg:ml-64 lg:p-8 print:m-0 print:p-0">
          <PlanNotice user={user} />
          {current && !allowed(current, user) ? <ErrorBox>Não tem acesso a esta página.</ErrorBox> : children}
        </main>
      </div>
    </UserContext.Provider>
  );
}
