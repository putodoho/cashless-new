# Instalar o Cashless na VPS

| Endereço | O que é | Porta interna |
|---|---|---|
| `https://cashless.eticketsmz.site` | painel | 2510 |
| `https://api.cashless.eticketsmz.site` | API, usada pelo painel e pelos terminais | 8110 |

As portas internas só respondem dentro da VPS; quem recebe a internet é o Nginx. A base de dados não tem porta nenhuma.

## Primeira instalação

```bash
git clone --depth 1 https://github.com/putodoho/cashless-new.git /opt/cashless
cd /opt/cashless/instalacao
bash preparar.sh
docker compose pull
docker compose up -d
docker compose ps
curl http://127.0.0.1:8110/api/v2/health
```

A última linha deve responder `{"status":"ok"}`. Depois, os domínios e o HTTPS:

```bash
cp nginx/cashless.conf /etc/nginx/sites-available/cashless.conf
ln -s /etc/nginx/sites-available/cashless.conf /etc/nginx/sites-enabled/
nginx -t && systemctl reload nginx
certbot --nginx --redirect -d api.cashless.eticketsmz.site -d cashless.eticketsmz.site
```

Se `nginx -t` der erro, não recarregue: os outros sites continuam a funcionar com a configuração antiga.
Não volte a copiar o `cashless.conf` depois do Certbot, porque apagaria o HTTPS.

## Primeira entrada

`grep ADMIN_PASSWORD .env` mostra a password do utilizador `admin`. Entre no painel e mude-a logo.
O ficheiro `.env` tem as chaves do sistema: não o envie a ninguém e guarde uma cópia num sítio seguro.

## Cópias de segurança

```bash
echo '7 * * * * root bash /opt/cashless/instalacao/copia.sh >> /var/log/cashless-copia.log 2>&1' > /etc/cron.d/cashless
bash copia.sh
bash testar-copia.sh
```

Faz uma cópia por hora em `/var/backups/cashless`. Guarda as horárias 2 dias e a das 03h 14 dias.
`testar-copia.sh` recupera a última à parte e confere os saldos; corra-o antes de cada evento.
Estas cópias ficam na própria VPS: se ela se perder, perdem-se também. Antes de um evento real, guarde-as também noutro sítio.

Para pôr uma cópia em uso (o que foi registado depois dela deixa de aparecer; a base anterior fica guardada):

```bash
bash recuperar.sh /var/backups/cashless/cashless_AAAA-MM-DD_HHhMM.dump
```

## Actualizar

Nunca durante um evento.

```bash
cd /opt/cashless/instalacao
bash copia.sh && git pull && docker compose pull && docker compose up -d
```

Para fixar uma versão, ponha em `VERSAO`, no `.env`, os 7 caracteres do commit e corra `docker compose up -d`.
Voltar a uma versão anterior não desfaz mudanças na base de dados; se a actualização a mudou, recupere também a cópia.

## Ver o que se passa

```bash
docker compose ps
docker compose logs --tail 50 api
tail /var/log/cashless-copia.log
```

Nunca use `docker compose down -v`: o `-v` apaga a base de dados.
