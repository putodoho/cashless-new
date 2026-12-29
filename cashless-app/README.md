# Cashless: app dos terminais

Uma só app para vendas e recargas. O tipo do terminal, definido no painel, decide o modo:
**azul** vende, **roxo** recarrega, cancela e devolve saldo.

## Usar

1. No painel, crie o terminal e gere o código de activação.
2. Abra a app, escreva o código (uma só vez) e entre com o utilizador.
3. Nas recargas, abra a caixa com o dinheiro que tem para trocos.
4. Encoste o cartão. Também pode ler o QR ou escrever o número.

Um cartão MIFARE Classic que ainda não exista é registado na primeira recarga.

No fim do turno: Menu, **Fechar caixa**. Conta-se o dinheiro primeiro; a app só depois mostra quanto
devia estar e imprime o talão. Sem internet não é possível abrir nem fechar.

## Compilar

Precisa do JDK do Android Studio em `JAVA_HOME`.

```
./gradlew assembleDebug                                              # "Cashless Teste", instala-se ao lado da app real
./gradlew assembleRelease -PapiUrl=https://o-seu-servidor/api/v2     # só aceita https
```

A versão de teste usa `http://localhost:8089/api/v2`. Com o terminal ligado por USB a um
computador que tenha a API nessa porta: `adb reverse tcp:8089 tcp:8089`.

## Testar

`./gradlew testDebugUnitTest` corre os testes de lógica.
`FlowTest`, em `androidTest`, percorre a app num terminal, com leitura NFC simulada. Precisa de uma
API de teste com dados e de um intermediário que corte respostas em `/__drop?n=`.

## Sem rede

A app nunca vende sem ligação. Se a resposta se perder, repete com a mesma chave e o servidor conta
uma só vez. Se continuar sem resposta, bloqueia até se saber se a operação foi feita.
