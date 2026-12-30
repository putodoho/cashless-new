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
| `supervisor` | Consultar tudo, aprovar cancelamentos e tratar das caixas |
| `recharge_operator` | Recargas, devoluções e cancelamentos no terminal |
| `seller` | Vender nos bares a que está associado |
| `organizer` | Gerir os seus eventos, bares, produtos, preços e vendedores |
| `organizer_viewer` | Só consultar os dados do seu organizador |

Um utilizador com `organizer_id` nunca vê nem altera dados de outro organizador. A comissão, os
terminais novos e os cartões são sempre da Etickets; taxas, limites e métodos também, excepto em gestão própria.

## O que o organizador vê

Normalmente, só vendas. Recargas, devoluções, carteiras e dinheiro por método são da Etickets e nunca saem da API para um
organizador (`seesMoney`), excepto nos eventos em gestão própria. As taxas de devolução e o saldo que ninguém levanta no prazo também ficam para a Etickets.
`GET /events/:id/sales` detalha as vendas por hora, bar, produto e vendedor (filtros `bar_id`, `seller_id`, `from`, `to`).

## Livre passe

A Etickets pode dar livre passe a um organizador (`PUT /organizers/:id/free-pass`), com a comissão, as taxas, o prazo
e os métodos de pagamento acordados. A partir daí:
- os eventos que ele cria ficam logo `active`, com essas condições; ele pode mudar-lhes o nome e as datas;
- ele escolhe o bar dos terminais de venda que lhe foram entregues (`terminals.organizer_id`).

Fechar eventos, terminais de recarga, códigos de activação e caixas continuam na Etickets. Retirar o passe não
muda os eventos já abertos.

## Gestão própria

Para quem paga uma taxa anual e faz as recargas por conta própria. Define-se no mesmo sítio que o livre passe, que
inclui (`self_managed` e `plan_until`, o fim da anuidade). Nos eventos que abrir com este plano, o organizador:
- cria os seus operadores de recarga e supervisores, e gere as caixas deles;
- põe os terminais de recarga que lhe foram entregues nos seus eventos e gera os códigos de activação;
- define taxas de devolução, limites e métodos de pagamento, e fecha o evento;
- vê todo o dinheiro e fica com as taxas e o saldo não levantado. A comissão continua a ser definida pela Etickets.

O evento guarda o plano com que abriu (`events.self_managed`) e já não muda. Num evento em gestão própria só opera a
equipa do organizador; nos outros, só a da Etickets (`RequireTeam`), incluindo o supervisor que aprova cancelamentos.
Os cartões são comuns: o saldo é sempre por evento.

Depois de `plan_until` não se abrem eventos novos; os abertos continuam até ao fim das devoluções. A gestão própria
não pode ser retirada enquanto houver eventos abertos ou no prazo de devolução.

## Caixa dos operadores de recarga

O operador abre a caixa com o troco inicial (`POST /pos/cash/open`). Sem caixa aberta não há recargas,
devoluções nem cancelamentos. Há no máximo uma caixa aberta por terminal e por operador.

No fim conta o dinheiro e fecha (`POST /pos/cash/:id/close`), com um valor por método de pagamento.
Esperado = troco + recargas − devoluções pagas − recargas canceladas. A API só revela o esperado ao
terminal depois de gravar o contado, e uma caixa fechada já não muda.

A Etickets consulta em `/cash-sessions`, fecha a caixa de quem saiu sem a fechar (`/:id/close`, com motivo)
e regista a explicação de uma diferença (`/:id/review`). Os organizadores não vêem as caixas.

O troco pertence ao método com `is_cash`. A migração marca o método chamado "Dinheiro", ou cria-o.

## Estados de um evento

`draft` → `submitted` (enviado pelo organizador) → `active` (aprovado pela Etickets) → `closed`.
A Etickets pode devolver um evento enviado, com uma nota. O fecho é definitivo.

A comissão (`commission_bp`, em pontos base: 500 = 5%) incide sobre as vendas sem os cancelamentos.
