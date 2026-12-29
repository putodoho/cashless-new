'use client';

import { Button, ErrorBox, Field, PageHeader } from '@/components/ui';
import { api, session } from '@/lib/api';
import { useState } from 'react';

export default function AccountPage() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  return (
    <>
      <PageHeader title="A minha conta" text="Ao mudar a password, todas as suas sessões terminam." />
      <form className="max-w-sm space-y-4" onSubmit={async (e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        if (f.get('new') !== f.get('repeat')) return setError('As passwords novas não coincidem.');
        setBusy(true);
        setError('');
        try {
          await api('POST', '/auth/password', { current_password: f.get('current'), new_password: f.get('new') });
          session.end();
        } catch (err) {
          setError((err as Error).message);
          setBusy(false);
        }
      }}>
        <Field label="Password actual" name="current" type="password" autoComplete="current-password" required />
        <Field label="Password nova" name="new" type="password" autoComplete="new-password" minLength={8} required />
        <Field label="Repita a password nova" name="repeat" type="password" autoComplete="new-password" minLength={8} required />
        <ErrorBox>{error}</ErrorBox>
        <Button type="submit" busy={busy}>Mudar password</Button>
      </form>
    </>
  );
}
