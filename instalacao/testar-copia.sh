#!/usr/bin/env bash
# Prova que a última cópia se consegue recuperar: repõe-na numa base de dados à parte e confere as contas.
# Não toca na base de dados em uso.
set -euo pipefail
cd "$(dirname "$0")"
PASTA=${PASTA:-/var/backups/cashless}
copia=${1:-$(ls -t "$PASTA"/cashless_*.dump | head -1)}
sql() { docker compose exec -T db psql -U cashless -v ON_ERROR_STOP=1 -At "$@"; }
limpar() { sql -d postgres -qc 'DROP DATABASE IF EXISTS cashless_teste' 2>/dev/null; }
trap limpar EXIT

echo "A recuperar $copia"
limpar
sql -d postgres -qc 'CREATE DATABASE cashless_teste'
docker compose exec -T db pg_restore -U cashless -d cashless_teste --exit-on-error < "$copia"
sql -d cashless_teste -F ': ' -c "
  SELECT 'utilizadores', count(*) FROM users UNION ALL
  SELECT 'eventos', count(*) FROM events UNION ALL
  SELECT 'cartões', count(*) FROM cards UNION ALL
  SELECT 'transacções', count(*) FROM transactions"
erradas=$(sql -d cashless_teste -c "SELECT count(*) FROM wallets w WHERE balance_cents <>
  (SELECT COALESCE(sum(delta_cents), 0) FROM transactions t WHERE t.wallet_id = w.id)")
if [ "$erradas" != 0 ]; then
  echo "ERRO: $erradas carteiras não batem certo na cópia." >&2
  exit 1
fi
echo "Cópia recuperada com sucesso; todos os saldos batem certo."
