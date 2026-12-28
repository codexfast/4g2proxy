# API HTTP da VPS

Base: o mesmo endereço do painel. Use HTTPS na publicação externa.
A API usa HTTP Basic com `admin_user` e `admin_pass` do `config.json`;
são as credenciais administrativas, não o usuário/senha do proxy.

## Rotacionar IP

```http
POST /api/phone/{nome}/rotate
Authorization: Basic <credenciais administrativas>
```

Sem corpo. `{nome}` é o nome cadastrado no painel, codificado para URL.
O endpoint envia ao celular um ciclo de modo avião: liga, espera cerca
de 5 segundos e desliga. O ciclo inteiro roda no aparelho, por Shizuku
autorizado ou root, mesmo quando o túnel com a VPS cair.

Exemplo com valores fictícios (`curl` solicita a senha sem gravá-la no comando):

```bash
curl --fail-with-body --user admin --request POST \
  https://proxy.example.com/api/phone/phone1/rotate
```

Resposta `202 Accepted`:

```json
{
  "ok": true,
  "status": "accepted",
  "device": "phone1",
  "result": "rotação iniciada via Shizuku"
}
```

Isso confirma o início, **não a troca efetiva do IP**. A conexão pode cair
brevemente; consulte `GET /api/status` após reconectar para conferir `online`
e `egress_ip`. A operadora pode fornecer o mesmo IP.

| HTTP | `code` | Significado |
| --- | --- | --- |
| 202 | — | Celular aceitou o ciclo |
| 401 | — | Autenticação administrativa ausente ou inválida |
| 404 | `device_not_found` | Nome não cadastrado |
| 405 | `method_not_allowed` | Use POST |
| 409 | `rotation_rejected` | Celular recusou: por exemplo, permissão ausente ou ciclo já em andamento |
| 503 | `device_offline` | Sem sessão conectada |
| 502 | `delivery_unknown` | Conexão interrompida, timeout ou resposta inesperada; não há confirmação |

Erros de rotação usam JSON com `ok: false`, `code` e `error`. O `401` usa
o desafio HTTP Basic padrão.

**Não repita automaticamente em caso de `delivery_unknown`:** o comando
pode ter sido executado antes da resposta se perder. Confira o aparelho
e a reconexão antes de solicitar outro ciclo.

O alias legado `POST /api/phone/{nome}/airplane` permanece disponível,
retornando `200` quando aceito, com o mesmo corpo. Ele executa o ciclo
completo; não deixa o modo avião permanentemente ligado.

## Consultar estado

```bash
curl --fail-with-body --user admin https://proxy.example.com/api/status
```

A resposta inclui `phones`, com nome, `online`, IP de saída e tráfego.
Também inclui credenciais dos proxies: não publique nem registre a resposta
completa em logs.

## Preparar o celular

1. Instale e pareie o 4G2Proxy com a VPS.
2. Configure [Shizuku](SHIZUKU.md) ou autorize root.
3. Inicie o compartilhamento para estabelecer o túnel.
4. Solicite a rotação pela API ou pelo painel.

O servidor não precisa instalar Shizuku. Ele encaminha o comando pelo
túnel autenticado; o APK escolhe o método autorizado no aparelho.
