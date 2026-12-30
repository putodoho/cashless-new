#!/usr/bin/env bash
# Põe uma cópia em uso: bash recuperar.sh /var/backups/cashless/cashless_....dump
# A API pára durante a troca. A base de dados actual não é apagada: fica guardada com outro nome.
set -euo pipefail
cd "$(dirname "$0")"
copia=${1:?indique o ficheiro da cópia}
[ -s "$copia" ] || { echo "Não encontro $copia" >&2; exit 1; }
sql() { docker compose exec -T db psql -U cashless -d postgres -v ON_ERROR_STOP=1 -At "$@"; }

echo "Tudo o que foi registado depois desta cópia deixa de aparecer no sistema:"
echo "  $copia"
read -r -p "Escreva RECUPERAR para continuar: " resposta
[ "$resposta" = RECUPERAR ] || { echo "Cancelado. Não mudei nada."; exit 1; }

# Primeiro repõe à parte; se a cópia estiver estragada, o sistema em uso continua intacto.
sql -qc 'DROP DATABASE IF EXISTS cashless_nova' 2>/dev/null
sql -qc 'CREATE DATABASE cashless_nova'
docker compose exec -T db pg_restore -U cashless -d cashless_nova --exit-on-error < "$copia"

antiga="cashless_antes_$(date +%Y%m%d_%H%M%S)"
docker compose stop api
trap 'docker compose start api' EXIT
# As duas mudanças de nome acontecem juntas ou não acontecem.
sql -q <<SQL
BEGIN;
ALTER DATABASE cashless RENAME TO $antiga;
ALTER DATABASE cashless_nova RENAME TO cashless;
COMMIT;
SQL
echo "Cópia em uso. A base de dados anterior ficou guardada como $antiga."
