# Análise do iProxy (com.iproxy.android) — como ele transforma o celular em proxy

APK analisado: **iProxy – Mobile Proxies 2026.12-582.0** (`com.iproxy.android`),
baixado do link oficial `https://iproxy.online/android`
(SHA-256 `FBF45BEA0E235C6CBFFBE9424CCE75657FC024939742FB035777D62B7D09A848`,
31.554.344 bytes).

Ferramentas usadas: JADX 1.5.7 (decompilação Java/Kotlin), leitura direta do
manifest/recursos, inspeção de strings/metadados das bibliotecas nativas
(ELF/Go). O APK não foi executado.

Observação: o código da aplicação está ofuscado com R8; os nomes de pacotes e
classes próprias preservados (`com.iproxy.android.*`, `online.iproxy.android.*`,
`gost.*`, `qg.*`, `de.*`) permitiram reconstruir o fluxo. Onde é inferência e
não evidência direta, está marcado.

---

## 1. Resumo em uma frase

O celular **não** fica acessível diretamente pela internet (4G fica atrás de
CGNAT). O iProxy resolve isso assim:

```
Cliente (antidetect/bot/etc.)
   │  SOCKS5/HTTP para  gateway público da iProxy (IP fixo do provedor)
   ▼
Gateway/VPS da iProxy
   │  túnel VPN (OpenVPN) iniciado PELO CELULAR (conexão de saída)
   ▼
Celular Android (app iProxy)
   │  proxy SOCKS5 local (Go/gost) escutando em 0.0.0.0:<socks5_port>
   │  sockets de saída presos à rede móvel (4G), ignorando a VPN
   ▼
Internet via IP da operadora (4G)
```

Ou seja: o **inbound** chega pelo túnel VPN que o celular abre para o servidor
da iProxy; o **egress** (conexão de saída para o site destino) é feito pelo
próprio celular usando a rede móvel, graças a um binding de socket na rede
celular (`android_setsocknetwork`) que contorna a VPN.

---

## 2. Componentes encontrados no APK

| Componente | Onde | Função |
|---|---|---|
| `libgojni.so` | `lib/<abi>/` | Biblioteca Go (gomobile) com o **gost** (`github.com/go-gost/x v0.15.1`) + pacote próprio `github.com/iproxy-online/gostlib`. Expõe `gost.Gost.{initialize,configure,startSocks5Server,stopServer,isRunning,egressStats}`. |
| `libfinger.so` | `lib/<abi>/` | Daemon Go com **iptables + NFQUEUE** (`github.com/florianl/go-nfqueue`, `mdlayher/netlink`) para reescrever fingerprint TCP/IP (TTL, janela, MSS, DSCP, opções TCP). Pacote `github.com/iproxy-online/iprx-android-app/fingerprint`. Precisa de root. |
| `libnative-lib.so` | `lib/<abi>/` | JNI pequeno (`online.iproxy.ndk.Native`) que só ajusta `RLIMIT_NOFILE` (mais arquivos abertos para muitas conexões). |
| `assets/agent.apk` | `assets/` | APK auxiliar `online.iproxy.agent`, instalado como **Device Owner** (permissões `signature`). Tem `RequestRootService` (roda `su`) e `AppInstallerService` (instala APK via `pm install -r -g -t` como root). Serve para auto-atualização/root. |
| `de.blinkt.openvpn` | código | Integração AIDL com o app de terceiros **OpenVPN for Android**, incluindo `ALLOW_VPN_BYPASS=true`. É o app OpenVPN que cria a VPN do sistema. |
| Netty (`io.netty`) | código | Usado no proxy DNS local (`com.iproxy.dns.proxy.DnsClient` / `DnsProxyServer`). |
| Retrofit/OkHttp, kotlinx.serialization, Compose, Firebase | código | App e API. |

O `libgojni.so` foi compilado com Go 1.26.5, `-buildmode=c-shared`, a partir de
`/Users/denis/work/iprx/iprx-android-app/...`. Dependências principais:
`go-gost/x`, `go-gost/core`, `go-gost/gosocks5`, `xtaci/smux`,
`hashicorp/yamux`, `gorilla/websocket`, etc.

Funções próprias relevantes do gostlib (símbolos presentes no binário):
`StartSocks5Server`, `StopServer`, `IsRunning`, `Configure`, `EgressStats`,
`Initialize`, além de `android_setsocknetwork` / `android_getaddrinfofornetwork`
(chamadas C via cgo para prender o socket à rede escolhida).

---

## 3. Configuração do gost (egress) enviada pela parte Java

A classe `qg.m` monta um JSON (kotlinx.serialization) e chama
`Gost.configure(json)`. Depois chama
`Gost.startSocks5Server("0.0.0.0:" + socks5_port)`.

Estrutura do JSON (nomes dos campos tirados dos serializers):

```json
{
  "network": { "bind": "bound | unbound | blocked", "handle": 123 },
  "ipStack": "dual | ipv4 | ipv6",
  "dns": { "servers": [ ... ] },
  "tcp4": { "sourcePortReuse": true, "closeWithRst": false },
  "socket": { "ttl": 64, "hopLimit": 64, "dscp": 0, "windowClamp": 0 }
}
```

- `network.bind = "bound"` + `network.handle` = handle de rede do Android
  (`ConnectivityManager`) usado para prender os sockets de saída à rede móvel.
  `"unbound"`/`"blocked"` servem para desligar/bloquear o egress.
- `socket`/`tcp4` implementam parte do fingerprint TCP/IP no próprio gost
  (TTL, DSCP, clamp de janela, reuso de porta, RST ao fechar).
- `dns.servers` permite DNS customizado.

O servidor SOCKS5 sobe em `0.0.0.0:<socks5_port>` — ou seja, acessível pela
interface da VPN (vinda do gateway) e por qualquer interface local.

---

## 4. Fluxo de conexão (transporte)

Classes principais: `com.iproxy.android.service.transport.TransportService`,
`TransportManager` e `TransportManager$StartCommand/StopCommand/RestartCommand`.

1. O app faz login e obtém um `phoneId`. A API REST é
   `https://iproxy.com/mobile-api/` (retrofit em `fn.l`), com endpoints:
   - `POST v2/login`, `POST v2/connection/login` (PIN)
   - `GET v2/my-phones`, `GET v2/phone/{phoneId}`, `GET v2/phone/{phoneId}/config`
   - `POST v2/select_connection`, `POST v2/phone/{phoneId}/device_info`
   - `GET v2/configuration`, `POST v2/device_metrics`, `POST v2/telemetry`
   - histórico de IP, upload de logs, token FCM, etc.
2. `GET v2/phone/{phoneId}/config` devolve `TransportConfigResponse`:
   ```json
   {
     "name": "...",
     "ovpn": {
       "config_base64": "...",
       "config_sha1": "...",
       "vnet4_ip": "...",
       "vnet4": { "gateway": "..." }
     },
     "socks5_port": 10001,
     "heartbeat_rcv_port": ...,
     "heartbeat_snd_port": ...
   }
   ```
   O app valida o SHA-1 do OpenVPN, decodifica o perfil e o entrega ao
   **OpenVPN for Android** via AIDL (`IOpenVPNAPIService`), com permissão de
   bypass (`ALLOW_VPN_BYPASS`). A VPN dá ao celular um IP virtual na rede do
   provedor.
3. O `TransportManager` configura o gost (prendendo o egress na rede móvel) e
   inicia o SOCKS5 na porta `socks5_port`.
4. O gateway da iProxy encaminha conexões de clientes para
   `<vnet4_ip>:<socks5_port>` através da VPN. O gost aceita SOCKS5, resolve o
   destino, abre socket TCP preso à rede celular (4G) e faz o relay.
   Portas de heartbeat (`heartbeat_rcv_port`/`heartbeat_snd_port`) mantêm o
   túnel/NAT vivo e medem latência.
5. O app recebe comandos remotos (trocar IP, restart, etc.) por um WebSocket
   **Centrifugo** (`wss://<host>/centrifugo/connection/websocket?format=protobuf`)
   e também usa FCM. A troca de IP é feita mexendo no modo avião/dados móveis
   (`ChangeIpWorker`, `FixLteWorker`, etc.), com suporte a root/agente quando
   disponível.
6. `Gost.egressStats()` fornece contadores de tráfego usados na telemetria.

Recursos adicionais do produto que aparecem no código:
- **Traffic Split**: usa Wi-Fi/LAN para download e rede móvel para upload
  (túnel + split de rotas); documentado nas strings do app.
- **OpenVPN/WireGuard para clientes**: configs geradas no painel para o
  cliente conectar; o servidor OpenVPN fica no lado da iProxy/gateway.
- **Fingerprint TCP/IP** via `libfinger.so` (root): regras iptables marcam
  pacotes com determinado DSCP/owner e o daemon NFQUEUE reescreve TTL/janela/MSS.
- **DNS proxy** local em Netty (`com.iproxy.dns.proxy.*`).
- **Múltiplos acessos por celular**, whitelist de IP, auth com/sem senha —
  controlados no painel/gateway.

---

## 5. O que o nosso 4g2proxy faz (MVP)

O objetivo é o mesmo resultado (celular 4G vira proxy SOCKS5/HTTP acessível de
fora) sem depender do app OpenVPN for Android, sem root e sem serviço pago,
usando apenas um VPS nosso.

Arquitetura escolhida (mais simples que a deles e 100% nossa):

```
Cliente ──SOCKS5/HTTP──▶ VPS:10801 (4g2proxy-server)
                              │  túnel reverso TLS + yamux (saída do celular)
                              ▼
                        Celular (4g2proxy-agent)
                          ├─ proxy SOCKS5/HTTP local (127.0.0.1:1080)
                          └─ saída pela rede ativa do celular (4G; Wi-Fi desligado)
                              ▼
                           Internet (IP da operadora)
```

- **Servidor (`4g2proxy-server`)** — roda no VPS (Go puro, sem dependências
  além de `hashicorp/yamux`). Escuta o túnel (`tunnel_listen`, com TLS
  opcional/autoassinado), uma porta pública de proxy por celular
  (`proxy_listen`), valida `name`+`token` de cada celular, multiplexa as
  conexões dos clientes em streams yamux e expõe `GET /status` (online,
  tráfego por celular) em `admin_listen`.
- **Agente (`4g2proxy-agent`)** — roda no celular (hoje via Termux; binário
  Go estático arm64/arm). Sobe SOCKS5 + HTTP proxy local na mesma porta, abre
  o túnel de saída para o VPS, aceita os streams e conecta cada um ao proxy
  local. Suporta auth usuário/senha no proxy e comando opcional de rotação de
  IP por intervalo (`--rotate-every` + `--rotate-cmd`).
- A saída para a internet usa a rede padrão do celular. Num aparelho dedicado
  com **Wi-Fi desligado e dados móveis ligados**, todo o tráfego sai pelo 4G
  naturalmente — sem precisar de VPN nem root (diferente do iProxy, que usa
  OpenVPN + binding de rede para conseguir usar 4G mesmo com outra VPN ativa).

### Limitações conscientes do MVP
- SOCKS5 só com `CONNECT` (TCP); sem `UDP ASSOCIATE` por enquanto.
- HTTP proxy: `CONNECT` (HTTPS) e requisições HTTP absolutas simples
  (uma requisição por conexão).
- Sem fingerprint TCP/IP, sem traffic split, sem app APK nativo ainda.
- O tráfego de dados passa pelo VPS (como no iProxy); a velocidade é limitada
  pelo 4G do celular e pela banda do VPS.
- Rotação de IP automática depende de comando com permissão (root/`svc data`
  no Termux) ou de ação manual (modo avião/dados).

### Próximos passos possíveis
1. Transformar o agente em app Android nativo (foreground service + gomobile ou
   implementação Kotlin), com binding explícito à rede celular via
   `ConnectivityManager`/`bindSocket` e opção de usar 4G mesmo com Wi-Fi ligado.
2. Suporte a UDP ASSOCIATE e HTTP/2/WebSocket upgrades.
3. Rotação de IP via API do servidor (comando pelo túnel/HTTP admin).
4. Múltiplos protocolos/clientes (WireGuard/OpenVPN para clientes) e painel web.
