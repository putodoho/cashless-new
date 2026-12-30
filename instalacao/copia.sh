#!/usr/bin/env bash
# Cópia da base de dados. Guarda uma por hora durante 2 dias e a das 03h durante 14 dias.
set -euo pipefail
cd "$(dirname "$0")"
PASTA=${PASTA:-/var/backups/cashless}
umask 077
mkdir -p "$PASTA"
novo="$PASTA/cashless_$(date +%Y-%m-%d_%Hh%M).dump"
trap 'rm -f "$novo.parcial"' EXIT

docker compose exec -T db pg_dump -U cashless -Fc cashless > "$novo.parcial"
# Uma cópia ilegível não conta como cópia.
docker compose exec -T db pg_restore --list < "$novo.parcial" > /dev/null
mv "$novo.parcial" "$novo"

# Só apaga cópias antigas depois de a nova estar boa.
find "$PASTA" -maxdepth 1 -name 'cashless_*.dump' ! -name 'cashless_*_03h*.dump' -mmin +2880 -delete
find "$PASTA" -maxdepth 1 -name 'cashless_*.dump' -mtime +14 -delete
echo "$(date '+%F %T') cópia feita: $novo ($(du -h "$novo" | cut -f1))"
