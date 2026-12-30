#!/usr/bin/env bash
# Cria o .env com passwords novas, geradas nesta máquina. Nunca substitui um que já exista:
# mudar a password da base de dados depois de criada deixaria a API sem acesso.
set -euo pipefail
cd "$(dirname "$0")"

if [ -e .env ]; then
  echo "O ficheiro .env já existe. Não mudei nada."
  exit 0
fi
for porta in 8110 2510; do
  if command -v ss >/dev/null && ss -tln | grep -q ":$porta "; then
    echo "A porta $porta já está ocupada. Não mudei nada." >&2
    exit 1
  fi
done
umask 077
cat > .env <<FIM
DB_PASSWORD=$(openssl rand -hex 24)
JWT_SECRET=$(openssl rand -hex 32)
ADMIN_PASSWORD=$(openssl rand -hex 10)
VERSAO=latest
FIM
echo "Ficheiro .env criado, com passwords novas que só esta máquina conhece."
