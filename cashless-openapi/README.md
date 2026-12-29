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

## Perfis

| Perfil | Pode |
|---|---|
| `admin` | Tudo (Etickets) |
| `supervisor` | Consultar tudo e aprovar cancelamentos |
| `recharge_operator` | Recargas, devoluções e cancelamentos no terminal |
| `seller` | Vender nos bares a que está associado |
| `organizer` | Gerir os seus eventos, bares, produtos, preços e vendedores |
| `organizer_viewer` | Só consultar os dados do seu organizador |

Um utilizador com `organizer_id` nunca vê nem altera dados de outro organizador. Taxas, limites,
comissão, métodos de pagamento, terminais e cartões são só da Etickets.

## Estados de um evento

`draft` → `submitted` (enviado pelo organizador) → `active` (aprovado pela Etickets) → `closed`.
A Etickets pode devolver um evento enviado, com uma nota. O fecho é definitivo.

A comissão (`commission_bp`, em pontos base: 500 = 5%) incide sobre as vendas sem os cancelamentos.
