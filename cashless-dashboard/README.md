# Painel Cashless

Painel web da Etickets e dos organizadores (Next.js).

1. Copiar `.env.example` para `.env.local`.
2. `npm install` e `npm run dev`, em http://localhost:2500

A API tem de incluir o endereço do painel em `ALLOWED_ORIGINS`.

Docker: `docker build --build-arg NEXT_PUBLIC_API_URL=https://.../api/v2 -t cashless-painel .`
