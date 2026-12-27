# 4g2proxy — celular 4G como proxy SOCKS5/HTTP (sistema próprio)

[![build](https://github.com/codexfast/4g2proxy/actions/workflows/build.yml/badge.svg)](https://github.com/codexfast/4g2proxy/actions/workflows/build.yml)
[![release](https://img.shields.io/github/v/release/codexfast/4g2proxy)](https://github.com/codexfast/4g2proxy/releases)
[![license: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

⬇️ **APK e binários:** [Releases](https://github.com/codexfast/4g2proxy/releases)

Sistema próprio, leve e sem serviço pago, para transformar um Android com dados
móveis em proxy SOCKS5/HTTP acessível pela internet. É uma alternativa
independente ao iProxy: o celular mantém um túnel reverso TLS até um VPS nosso e
o VPS expõe uma porta de proxy pública para cada celular.

```
Cliente ──SOCKS5/HTTP──▶ VPS:10801 (4g2proxy-server)
                              │ túnel reverso TLS + yamux (saída do celular)
                              ▼
                        Celular (app 4G2Proxy / agente Go embutido)
                          ├─ proxy SOCKS5/HTTP local
                          └─ internet pela rede móvel (4G)
```

A análise do APK do iProxy que originou este projeto está em
[`docs/ANALISE-IPROXY.md`](docs/ANALISE-IPROXY.md).

## Download / Releases

O APK e os binários do servidor/agente **não ficam no Git**. O GitHub Actions
(`.github/workflows/build.yml`) compila tudo a cada push e, ao publicar uma tag
`v*`, anexa os arquivos na página de **Releases** do repositório:

- `4g2proxy.apk` — app Android (arm64/armv7)
- `4g2proxy-server-linux-amd64` / `-windows-amd64.exe`
- `4g2proxy-agent-*` (Android arm64/arm, Linux e Windows)

O APK de release é assinado com o keystore guardado no secret
`ANDROID_KEYSTORE_B64` do repositório, então as atualizações instalam por cima
da versão anterior.

## Estrutura

```
4g2proxy/
  server/                 servidor do VPS (túnel + portas de proxy + /status)
  agent/                  agente do celular (proxy local + túnel reverso)
  internal/proxy/         SOCKS5 + HTTP proxy (Go puro)
  android/                app Android (Java + agente Go embutido como libagent.so)
  Dockerfile              imagem do servidor (multi-stage, Go + Alpine)
  docker-compose.yml      sobe o servidor no VPS com um comando
  scripts/build.ps1       compila servidor/agente em dist/
  scripts/build-apk.ps1   gera dist/4g2proxy.apk
  scripts/termux-start.sh alternativa sem instalar APK (Termux)
  config.example.json
  docs/ANALISE-IPROXY.md
```

## 1. Instalar no celular (jeito fácil: APK)

O APK **`dist/4g2proxy.apk`** é só instalar (Android 6+, arm64/armv7) e abrir.
Ele é um app simples com campos de configuração e botão INICIAR; o serviço roda
em primeiro plano (notificação), reinicia sozinho se o processo cair e pode
iniciar no boot do celular.

1. Ative "instalar apps de fontes desconhecidas" e instale `4g2proxy.apk`.
2. Preencha (ou toque em **LER QR** para carregar tudo de um QR code):
   - **Servidor**: `IP_DO_VPS:7443` (porta `tunnel_listen` do servidor)
   - **Nome do celular** e **Token**: iguais aos definidos no `config.json` do servidor
   - **Usar TLS**: ligado (padrão)
   - **Fingerprint TLS SHA-256** (opcional): o servidor imprime o sha256 na
     primeira vez que cria `tls-cert.pem`. Colocando o fingerprint, o TLS é
     validado sem `--insecure`. Vazio = aceita certificado autoassinado.
   - **Usuário/Senha do proxy** (opcional): auth do SOCKS5/HTTP para os clientes
3. Toque em **INICIAR**. O botão vira **RODANDO** (desabilitado) e **PARAR**
   habilita; o app mostra o status da rede e o log do agente.
4. **Desligue o Wi-Fi** do celular (deixe só dados móveis) para que a navegação
   saia pelo 4G. O app avisa quando o Wi-Fi está ativo.

O app **não usa VPN**: não existe VpnService nem permissão de VPN. Ele só abre
uma conexão de saída TLS até o VPS e mantém esse túnel; por isso não há chavinha
de VPN para ligar.

### QR code

**LER QR** abre a câmera e carrega a configuração de um JSON como:

```json
{"server":"IP_DO_VPS:7443","name":"phone1","token":"TOKEN","tls":true,"fp":"SHA256","user":"gilberto","pass":"senha"}
```

Campos ausentes no JSON mantêm o valor atual; `tls` padrão é `true`.

O servidor gera o QR pronto no painel admin: `GET /qr/<nome>.png` (exige login
do painel). Para isso preencha `public_addr` (ex.: `IP_DA_VPS:7443`) e, se
quiser que o QR leve a auth do proxy, `proxy_user`/`proxy_pass` no celular no
`config.json`. O QR usa o fingerprint do certificado TLS atual.

### Painel na VPS

O mesmo container serve um painel (Bootstrap, tema escuro) em
`http://IP_DA_VPS:8089/` com autenticação HTTP Basic (`admin_user` /
`admin_pass` do `config.json`):

- **Adicionar dispositivo**: cria nome, token, usuário/senha e porta
  automaticamente (10801–10900), salva no `config.json`, abre a porta na hora
  e já mostra o **QR code** para ler no app (LER QR);
- **Remover dispositivo** e QR/config individual (host, porta, usuário, senha
  com botões de copiar);
- status online/offline, tempo conectado, tráfego e **IP atual de saída** de
  cada celular (o agente consulta o IP via túnel e o painel mostra);
- últimas linhas de log do servidor;
- atualização automática a cada 4s sem recriar a tela/QR (sem piscar);
- botão **Trocar IP (modo avião)**: o servidor manda um comando pelo túnel; o
  celular liga o modo avião, aguarda 5s e desliga (troca o IP do 4G). O modo
  avião não fica ligado remotamente porque, com o celular sem rede, não há
  como mandar o comando de desligar depois.

O `docker-compose.yml` publica a faixa `10801-10900` para que dispositivos
adicionados pelo painel fiquem acessíveis sem editar o compose.

### Bateria e modo avião no Android

- O app mantém serviço em primeiro plano + `PARTIAL_WAKE_LOCK`, e tem o botão
  **LIBERAR BATERIA** (também abre o pedido automaticamente ao iniciar) para
  marcar o app como "sem otimização de bateria" — evita o Android matar o
  agente por economia de energia.
- **Modo avião pelo painel (trocar IP):** requer **root (`su`)** no celular.
  O Android não permite que apps comuns liguem/desliguem o modo avião; mesmo
  com `WRITE_SECURE_SETTINGS` via ADB o broadcast de modo avião é protegido
  (testado em Android 10: a config grava, mas o rádio não desliga). Sem root,
  o botão do painel mostra "requer root (su)" e o resto do app continua
  funcionando normalmente; nesse caso troque o IP manualmente pelo modo avião
  ou dados móveis.
5. No cliente (antidetect, curl, scripts):
   ```
   SOCKS5: IP_DO_VPS:10801   (porta proxy_listen do celular no config.json)
   HTTP:   IP_DO_VPS:10801   (CONNECT para HTTPS e HTTP absoluto)
   ```
   Ex.: `curl --socks5-hostname gil:senha@IP_DO_VPS:10801 https://api.ipify.org`

Para regerar o APK (requer SDK Android build-tools 34+ e JDK 21, que o script
procura em `tools/` ou `ANDROID_HOME`/`JAVA_HOME`; o keystore fica local em
`android/keystore.jks`, ignorado pelo Git):

```powershell
cd 4g2proxy
.\scripts\build-apk.ps1
```

## 2. Servidor no VPS com Docker

Crie o `data/config.json` (baseado em `config.example.json`; veja abaixo) e rode:

```bash
cd 4g2proxy
docker compose up -d --build
docker compose logs -f
```

`docker-compose.yml` publica `7443` (túnel), `10801` (proxy do phone1) e
`8089` (painel/QR com login do `config.json`). Ajuste as portas conforme
adicionar celulares. O `data/` fica montado em `/data` no container
(config + `tls-cert.pem`/`tls-key.pem`).

### config.json do servidor

```json
{
  "tunnel_listen": "0.0.0.0:7443",
  "admin_listen": "0.0.0.0:8089",
  "tls": { "enabled": true, "cert": "", "key": "" },
  "phones": [
    { "name": "phone1", "token": "TOKEN-FORTE-1", "proxy_listen": "0.0.0.0:10801" },
    { "name": "phone2", "token": "TOKEN-FORTE-2", "proxy_listen": "0.0.0.0:10802" }
  ]
}
```

- Cada celular tem `name`/`token` únicos e uma porta pública `proxy_listen`.
- Com `tls.enabled=true` e `cert`/`key` vazios, o servidor gera
  `tls-cert.pem`/`tls-key.pem` em `/data` e imprime o SHA-256 do certificado
  (use esse valor no campo "Fingerprint TLS" do app, ou copie
  `data/tls-cert.pem` e use `--ca` no agente CLI).
- Painel: `http://IP_DA_VPS:8089/` (login `admin_user`/`admin_pass`).
  API JSON: `GET /api/status`, `GET /api/logs`, `POST /api/phone/<nome>/airplane`.

Sem Docker:

```powershell
cd 4g2proxy
.\scripts\build.ps1
# copie dist/4g2proxy-server-linux-amd64 + config.json para o VPS e execute:
./4g2proxy-server-linux-amd64 -config config.json
```

## 3. Alternativa sem APK: Termux

Se preferir não instalar o APK, o mesmo agente Go roda no Termux (Android 6+):

```bash
# copie dist/4g2proxy-agent-android-arm64 e scripts/termux-start.sh para o celular
chmod +x 4g2proxy-agent-android-arm64 termux-start.sh
./termux-start.sh SEU_VPS:7443 phone1 TOKEN-FORTE-1 --tls --insecure --user gil --pass senha
```

Opções úteis do agente: `--listen 0.0.0.0:1080` (serve também a LAN),
`--fp <sha256>` (pin do certificado),
`--dns 1.1.1.1:53,8.8.8.8:53` (no Android sem `/etc/resolv.conf` o agente já usa
esses resolvedores automaticamente),
`--rotate-every 30 --rotate-cmd "su -c 'svc data disable; sleep 3; svc data enable'"`.

## Segurança

- Use TLS (`tls.enabled=true`) e tokens longos/aleatórios por celular.
- Defina usuário/senha no proxy (`--user`/`--pass` no agente ou campos do app)
  ou limite por firewall os IPs que podem acessar a porta pública do proxy.
- O painel/QR na porta 8089 usa HTTP Basic; use senha forte (ou coloque atrás
  de HTTPS/Traefik). `config.json`, `tls-key.pem` e o keystore são locais e
  ignorados pelo Git.

## Licença

[MIT](LICENSE) — projeto open source.

## Limitações atuais do MVP

- SOCKS5 só `CONNECT` (TCP), sem `UDP ASSOCIATE`.
- HTTP proxy: `CONNECT` (HTTPS) e HTTP absoluto simples (uma requisição por conexão).
- Sem fingerprint TCP/IP, traffic split ou app de VPN para clientes.
- O tráfego de dados passa pelo VPS (como no iProxy); a velocidade é limitada
  pelo 4G do celular e pela banda do VPS.
- A troca de IP pelo painel usa modo avião (root ou `WRITE_SECURE_SETTINGS` via
  ADB; sem isso, troque manualmente pelo modo avião/dados).
