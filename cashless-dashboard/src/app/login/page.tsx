'use client';

import { Button, ErrorBox, Field } from '@/components/ui';
import { login, session } from '@/lib/api';
import { Wallet } from 'lucide-react';
import { useRouter } from 'next/navigation';
import { useState } from 'react';

export default function LoginPage() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  return (
    <main className="flex min-h-screen bg-white text-gray-900">
      <div className="flex flex-1 items-center justify-center p-6">
        <form method="post" className="w-full max-w-sm space-y-5" onSubmit={async (e) => {
          e.preventDefault();
          const f = new FormData(e.currentTarget);
          setBusy(true);
          setError('');
          try {
            session.start((await login(String(f.get('username')), String(f.get('password')))).token);
            router.replace('/dashboard');
          } catch (err) {
            setError((err as Error).message);
            setBusy(false);
          }
        }}>
          <span className="flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-blue-500 to-purple-600"><Wallet className="h-7 w-7 text-white" /></span>
          <div>
            <h1 className="text-3xl font-bold">Cashless</h1>
            <p className="mt-1 text-gray-600">Entre para gerir os seus eventos.</p>
          </div>
          <Field label="Utilizador" name="username" autoComplete="username" required autoFocus />
          <Field label="Password" name="password" type="password" autoComplete="current-password" required />
          <ErrorBox>{error}</ErrorBox>
          <Button type="submit" busy={busy} className="w-full">Entrar</Button>
          <p className="text-sm text-gray-600">Esqueceu a password? Peça uma nova ao administrador da Etickets.</p>
        </form>
      </div>
      <div className="hidden flex-1 bg-gradient-to-br from-blue-500 via-purple-600 to-pink-500 lg:block" />
    </main>
  );
}
