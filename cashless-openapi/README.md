# Cashless API

API em Go + PostgreSQL. Rotas em `/api/v2` (lista completa em `routes/routes.go`).

## Arrancar
1. Copiar `.env.example` para `.env` e preencher.
2. `docker compose up --build`

A base de dados tem de ser nova. O servidor recusa arrancar sobre a estrutura antiga, sem a alterar.

## Testes
`go test ./tests` — descarrega e usa um PostgreSQL temporário; não toca em nenhuma base de dados existente.

## Regras
- Valores em **centavos** (`10000` = 100,00 MZN). Percentagens em **pontos base** (`1000` = 10%).
- O saldo pertence a uma carteira, única por cartão e evento.
- Transacções nunca são alteradas nem apagadas; cancelar cria um movimento contrário.
- Cada operação envia um `idempotency_key` (UUID). Em caso de falha de rede, repetir **com a mesma chave**.
- Rotas `/pos/*` exigem `Authorization: Bearer <token>` e `X-Terminal-Key: <chave>`.
- Erros: `{"error": "mensagem", "code": "codigo_estavel"}`.
