import { useCallback, useEffect, useState } from 'react';
import type { User } from './types';

const BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8089/api/v2';
const TOKEN = 'cashless_token';

export class ApiError extends Error {
  constructor(message: string, public status: number, public code = '') {
    super(message);
  }
}

export const session = {
  token: () => localStorage.getItem(TOKEN),
  start: (token: string) => localStorage.setItem(TOKEN, token),
  end: () => {
    localStorage.removeItem(TOKEN);
    window.location.href = '/login';
  },
};

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  const token = session.token();
  let res: Response;
  try {
    res = await fetch(BASE + path, {
      method,
      cache: 'no-store',
      headers: {
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError('Sem ligação ao servidor.', 0);
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    if (res.status === 401 && token) session.end();
    throw new ApiError(data.error || `Erro ${res.status}`, res.status, data.code);
  }
  return data as T;
}

export const login = (username: string, password: string) =>
  api<{ token: string; user: User }>('POST', '/auth/login', { username, password });

/** Carrega um recurso; com path null não faz nada. Ignora respostas de pedidos antigos. */
export function useApi<T>(path: string | null) {
  const [state, setState] = useState<{ path: string | null; data?: T; error?: string }>({ path: null });
  const [tick, setTick] = useState(0);

  useEffect(() => {
    if (!path) return;
    let current = true;
    api<T>('GET', path).then(
      (data) => current && setState({ path, data }),
      (e: Error) => current && setState((s) => ({ path, data: s.path === path ? s.data : undefined, error: e.message })),
    );
    return () => {
      current = false;
    };
  }, [path, tick]);

  const reload = useCallback(() => setTick((t) => t + 1), []);
  const fresh = state.path === path;
  return {
    data: fresh ? state.data : undefined,
    error: fresh ? state.error : undefined,
    loading: !!path && !fresh,
    reload,
  };
}
