# 4G2Proxy

Proxy SOCKS5 e HTTP com saída pela conexão móvel de um Android, administrado na sua VPS.

[![build](https://github.com/codexfast/4g2proxy/actions/workflows/build.yml/badge.svg)](https://github.com/codexfast/4g2proxy/actions/workflows/build.yml)
[![release](https://img.shields.io/github/v/release/codexfast/4g2proxy)](https://github.com/codexfast/4g2proxy/releases)
[![license: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[**Baixar APK e binários**](https://github.com/codexfast/4g2proxy/releases) ·
[Visão geral](#interface) · [Instalação](#começar-em-3-etapas) · [Configuração](#configuração-do-servidor) ·
[Compilar](#compilar-localmente) · [Resolver problemas](#resolver-problemas)

O celular mantém um túnel de saída até a VPS. O servidor autentica os clientes
e expõe uma porta por dispositivo; o Android abre as conexões de destino.
O endereço de saída é o da conexão de internet do celular.

No app, basta parear por QR e iniciar o compartilhamento. Portas, usuários
e senhas ficam no painel. Você precisa de uma VPS e de um plano de dados.

## Interface

### Painel de dispositivos

Status, IP de saída, porta e tráfego por celular, com busca e acesso aos detalhes.

![Painel web do 4G2Proxy com dois dispositivos](docs/images/painel.png)

<table>
  <tr>
    <th>Android</th>
    <th>Configuração na VPS</th>
  </tr>
  <tr>
    <td align="center" width="30%"><img src="docs/images/android.png" width="260" alt="App Android: pareamento, iniciar e parar, rede e bateria"></td>
    <td align="center"><img src="docs/images/editar-proxy.png" width="760" alt="Painel: edição de porta, usuário e senha do proxy"></td>
  </tr>
</table>

Capturas da interface 1.3. O app foi capturado em um aparelho físico; o painel
usa dados fictícios de demonstração.

## O que está disponível

| Componente | Recursos |
| --- | --- |
| **App Android** | Tela única Material Design 3: parear por QR, iniciar/parar, estado da conexão, rede e bateria |
| **Painel web** | Tabler, tabela pesquisável, detalhes e credenciais por dispositivo, QR, online/offline, IP de saída, tráfego e logs |
| **Proxy** | SOCKS5 e HTTP na mesma porta, autenticação opcional por usuário/senha |
| **Conexão** | Túnel reverso com TLS e multiplexação yamux; o celular não precisa receber conexões de entrada |
| **Troca de IP** | Ciclo de modo avião pelo painel, com Shizuku opcional ou root |

O app **não é uma VPN** e não usa `VpnService`. Para a saída ser pela rede
móvel, desligue o Wi-Fi do telefone.

## Como funciona

```text
Cliente / navegador / script
          │ SOCKS5 ou HTTP
          ▼
Seu VPS · porta 10801 por exemplo
   4g2proxy-server
          │ túnel reverso TLS + yamux
          │ iniciado pelo celular
          ▼
Android · app 4G2Proxy + agente Go
          │ conexão de dados móveis
          ▼
Internet · IP de saída do celular
```

O tráfego passa pelo VPS. A velocidade depende da rede móvel e da capacidade
do servidor.

## Começar em 3 etapas

### 1. Subir o servidor

Você precisa de um VPS com Docker e Docker Compose, endereço acessível pelo
celular e as portas abaixo liberadas.

Na pasta do projeto, no VPS:

```bash
mkdir -p data
cp config.example.json data/config.json
```

Edite `data/config.json`:

- `public_addr`: IP ou domínio do VPS, com a porta do túnel, por exemplo `proxy.example.com:7443`.
- `admin_user` e `admin_pass`: login do painel.
- `phones`: use `[]` para cadastrar os celulares pelo painel; se mantiver os
  exemplos, substitua os tokens e as senhas antes de conectar.

Depois:

```bash
docker compose up -d --build
docker compose logs -f
```

| Porta TCP padrão | Uso |
| --- | --- |
| `7443` | Túnel entre Android e VPS |
| `8089` | Painel web e QR |
| `10801–10900` | Portas públicas dos proxies |

O Compose já publica toda a faixa `10801–10900`. Os arquivos persistentes
ficam em `data/`, montado em `/data` no container.

### 2. Cadastrar e conectar o celular

1. Abra `http://IP_DO_VPS:8089/` e entre com o login definido na configuração.
2. Clique em **Adicionar dispositivo**. Informe um nome como `phone1`,
   usuário do proxy e senha; senha e porta podem ser geradas automaticamente.
3. Clique em **Criar e mostrar QR**.
4. Instale o [`4g2proxy.apk`](https://github.com/codexfast/4g2proxy/releases)
   no celular — Android 6 ou superior, ARM64 ou ARMv7.
5. No app, toque em **Parear por QR code**. Leia o código e toque em **Iniciar**.
6. Libere a otimização de bateria quando solicitado e desligue o Wi-Fi para
   usar os dados móveis.

O painel mostra o dispositivo online quando o túnel está conectado. No app,
**Compartilhando internet** indica túnel conectado; **Conectando à VPS…**
indica que o serviço ainda está tentando conectar.

### 3. Usar o proxy

Copie host, porta, usuário e senha pelo painel. SOCKS5 e HTTP usam a mesma
porta do dispositivo.

```text
Host:      IP_DO_VPS
Porta:     10801
Protocolo: SOCKS5 ou HTTP
```

Exemplos com valores fictícios; substitua pelos dados do seu dispositivo:

```bash
# SOCKS5, com resolução do destino pelo proxy
curl --proxy socks5h://IP_DO_VPS:10801 --proxy-user 'USUARIO:SENHA' https://api.ipify.org

# HTTP proxy, com CONNECT para o destino HTTPS
curl --proxy http://IP_DO_VPS:10801 --proxy-user 'USUARIO:SENHA' https://api.ipify.org
```

## Configuração do servidor

Exemplo mínimo para cadastrar dispositivos pelo painel:

```json
{
  "tunnel_listen": "0.0.0.0:7443",
  "public_addr": "proxy.example.com:7443",
  "admin_listen": "0.0.0.0:8089",
  "admin_user": "admin",
  "admin_pass": "SUBSTITUA-POR-UMA-SENHA-FORTE",
  "tls": {
    "enabled": true,
    "cert": "",
    "key": ""
  },
  "phones": []
}
```

| Campo | Significado |
| --- | --- |
| `tunnel_listen` | Endereço de escuta do túnel no servidor |
| `public_addr` | Endereço acessível pelo celular, incluído no QR |
| `admin_listen` | Endereço de escuta do painel |
| `admin_user`, `admin_pass` | Autenticação HTTP Basic do painel; ambos vazios deixam o painel sem autenticação |
| `tls` | Ativa TLS e permite informar certificado e chave próprios |
| `phones` | Dispositivos cadastrados e suas portas |

Com TLS ativo e `cert`/`key` vazios, o servidor gera `tls-cert.pem` e
`tls-key.pem` no diretório de execução (`/data` no Docker). O QR inclui o
fingerprint do certificado atual.

Para cadastrar um telefone manualmente, veja o
[`config.example.json`](config.example.json). Cada telefone tem `name`,
`token`, `proxy_listen` e, opcionalmente, `proxy_user`/`proxy_pass`.
Usuário e senha são validados na VPS e não são enviados ao celular.
Em **Detalhes → Editar proxy**, altere porta, usuário e senha sem novo pareamento.
As alterações valem para novas conexões; conexões existentes continuam até encerrar.

## App Android

A interface usa **Material Components para Android**, sem WebView. A logo
de quatro barras foi preservada, com a cor roxa da paleta Material.

- **Parear por QR:** recebe os dados de conexão com a VPS.
- **Iniciar / Parar:** controla o compartilhamento.
- **Estado:** mostra conexão, rede, bateria e última mensagem do agente.
- **Menu → Troca de IP sem root:** configuração opcional do Shizuku.

Portas e credenciais do proxy são administradas exclusivamente no painel.
O APK não abre um proxy local. Ao atualizar, mantém o pareamento existente
e remove as antigas credenciais de proxy armazenadas no telefone.

### Atualização para 1.3

Atualize servidor e APK juntos: o protocolo de túnel versão 2 faz a
autenticação SOCKS5/HTTP na VPS e solicita ao celular apenas conexões TCP.
Versões anteriores são recusadas com uma mensagem de atualização.
O pareamento existente é preservado. A preferência antiga de início no boot,
se já habilitada, continua sendo respeitada.

### QR code

O painel fornece `GET /qr/<nome>.png`, protegido pelo login do painel quando
configurado. O app lê JSON no formato:

```json
{
  "server": "proxy.example.com:7443",
  "name": "phone1",
  "token": "TOKEN-DE-EXEMPLO",
  "tls": true,
  "fp": "FINGERPRINT-SHA256-DO-CERTIFICADO",
  "version": 2
}
```

`server`, `name` e `token` são obrigatórios. `tls` assume `true` e `fp`
assume vazio quando ausentes. Campos antigos `user` e `pass` são ignorados.
Com o serviço ativo, trocar o pareamento pede confirmação antes de parar.
Depois, toque em **Iniciar** para conectar.

### Bateria e execução

O app mantém serviço em primeiro plano, notificação e `PARTIAL_WAKE_LOCK`.
O botão **Liberar bateria** solicita a exclusão da otimização de bateria.
O serviço tenta reiniciar o agente caso o processo encerre, mas as restrições
do Android e do fabricante ainda podem afetar a execução em segundo plano.

### Trocar IP pelo painel

**Detalhes → Trocar IP** envia um comando ao telefone, que ativa o modo
avião, aguarda cerca de 5 segundos e o desativa localmente.

- Use **Shizuku autorizado** ou **root (`su`)** no celular.
- Shizuku é uma instalação separada e opcional. No menu do app, abra
  **Troca de IP sem root** para instalar, autorizar e testar.
  Veja o [guia de configuração e limitações](docs/SHIZUKU.md).
- `WRITE_SECURE_SETTINGS` via ADB, sozinho, não é suficiente para esse fluxo.
- Sem Shizuku ou root, o proxy funciona normalmente; a troca de rede é manual.
- Reconectar à rede não garante um IP diferente: isso depende da operadora.

## Painel e API

Veja [autenticação, exemplos e respostas da API de rotação](docs/API.md).

O painel usa **Tabler 1.0 / Bootstrap 5.3**, com os arquivos CSS e JavaScript
embutidos no binário Go. Não depende de CDN para abrir. A logo original
aparece em azul, acompanhando a paleta do painel.

- A tabela permite buscar pelo nome.
- Clique no nome ou em **Detalhes** para copiar host, porta e credenciais.
- A senha fica oculta até clicar em **Mostrar**.
- **Editar proxy** altera porta, usuário e senha na VPS.
- QR, remoção e troca de IP ficam nos detalhes do dispositivo.
- Os logs ficam em uma aba própria. Falhas de atualização são exibidas sem
  apagar os últimos dados conhecidos.

O painel atualiza status e logs a cada 4 segundos enquanto a página está
visível. Adicionar um dispositivo salva a configuração e abre a porta
automaticamente. Remover um dispositivo desconecta sua sessão.

| Método | Caminho | Uso |
| --- | --- | --- |
| `GET` | `/` | Painel web |
| `GET` | `/assets/*` | CSS, JavaScript e logo embutidos; mesma autenticação do painel |
| `GET` | `/healthz` | Verificação básica de saúde, sem autenticação |
| `GET` | `/api/status` | Status e configuração dos proxies |
| `GET` | `/api/logs` | Últimas linhas de log |
| `GET` | `/status` | Lista de status dos dispositivos |
| `POST` | `/api/phones` | Cadastrar dispositivo |
| `PATCH` | `/api/phone/<nome>` | Alterar `proxy_user`, `proxy_pass` e/ou `proxy_port` |
| `DELETE` | `/api/phone/<nome>` | Remover dispositivo |
| `POST` | `/api/phone/<nome>/airplane` | Solicitar ciclo de modo avião |
| `POST` | `/api/phone/<nome>/rotate` | Iniciar ciclo de rotação; retorna `202 Accepted` |
| `GET` | `/qr/<nome>.png` | QR de configuração do app |

Exceto `/healthz`, essas rotas usam a autenticação configurada para o painel.
O status inclui credenciais dos proxies; trate seu conteúdo e os QR codes
como dados de acesso.

## Resolver problemas

| Sintoma | O que conferir |
| --- | --- |
| App está conectando, painel está offline | Confira a última mensagem, acesso à VPS e compatibilidade de versão entre servidor e APK |
| IP de saída é o do Wi-Fi | Desligue o Wi-Fi e confirme que os dados móveis estão ativos |
| QR aponta para endereço errado | Corrija `public_addr` no servidor e gere/leia o QR novamente |
| Erro de TLS após trocar certificado | Leia um QR novo para atualizar o fingerprint |
| Funciona com a tela ligada e para depois | Libere a otimização de bateria e confira restrições de segundo plano do fabricante |
| Proxy não conecta | Confira status online, porta atribuída, firewall do VPS e autenticação do proxy |
| Troca de IP pede Shizuku ou root | Configure a integração no menu do app ou autorize `su` |
| APK não atualiza sobre o anterior | Confira se ambos foram assinados pelo mesmo keystore |

## Compilar localmente

### Servidor e agente

Requisitos: **Go 1.24+** e PowerShell para o script de build.

```powershell
.\scripts\build.ps1
```

Os binários ficam em `dist/`:

- `4g2proxy-server-linux-amd64`
- `4g2proxy-server-windows-amd64.exe`
- `4g2proxy-agent-android-arm64` e `4g2proxy-agent-android-arm`
- `4g2proxy-agent-linux-amd64`
- `4g2proxy-agent-windows-amd64.exe`

Para executar sem Docker, copie o binário correspondente e a configuração
para o servidor:

```bash
./4g2proxy-server-linux-amd64 -config config.json
```

### APK

Além de Go e PowerShell, são necessários:

- **JDK 21**, em `tools/jdk21/` ou via `JAVA_HOME`;
- **Android SDK**, em `tools/android-sdk/` ou via `ANDROID_HOME`;
- plataforma **android-34** e build-tools **36.0.0** ou **34.0.0**;
- acesso à internet no primeiro build para Gradle e dependências Maven.

```powershell
.\scripts\build-apk.ps1
```

Saída: `dist/4g2proxy.apk`. O script obtém Gradle 8.7 com verificação de SHA-256,
compila o agente para ARM64/ARMv7 e executa `assembleRelease`, `lintRelease`
e `testReleaseUnitTest` (testes locais de interface/configuração com Robolectric).
O Gradle resolve Material Components, AppCompat e ZXing. Depois, o script
alinha, assina e verifica o APK. Não é necessário instalar Gradle globalmente.

O aplicativo mantém o pacote `com.fourgtwoproxy`, as preferências existentes
e o keystore local; a versão atual é **1.4** (`versionCode=5`).

O keystore local fica em `android/keystore.jks`, ignorado pelo Git.
**Preserve o mesmo keystore para instalar atualizações sobre versões anteriores.**

### CI e releases

O [workflow de build](.github/workflows/build.yml) roda em pushes para `main`,
tags `v*`, pull requests e execução manual. Publicações de tags `v*` anexam
APK e binários à página de Releases.

O secret `ANDROID_KEYSTORE_B64` fornece o keystore da CI. Sem ele, o build
gera um novo: nesse caso, não há garantia de atualização sobre APKs anteriores.
Os artefatos compilados não são versionados no Git.

## Alternativa: Termux

Copie o agente Android da arquitetura do celular e
[`scripts/termux-start.sh`](scripts/termux-start.sh) para a mesma pasta.
Exemplo para ARM64:

```bash
chmod +x 4g2proxy-agent-android-arm64 termux-start.sh
./termux-start.sh proxy.example.com:7443 phone1 TOKEN-DE-EXEMPLO \
  --tls --fp FINGERPRINT-SHA256-DO-CERTIFICADO
```

Opções adicionais do agente:

| Opção | Uso |
| --- | --- |
| `--listen 127.0.0.1:1080` | Abrir um proxy local opcional, independente do proxy da VPS; desativado por padrão |
| `--user <usuário> --pass <senha>` | Credenciais somente desse proxy local opcional |
| `--fp <sha256>` | Validar o certificado pelo fingerprint |
| `--ca <arquivo>` | Usar um certificado CA no cliente TLS |
| `--dns 1.1.1.1:53,8.8.8.8:53` | Definir resolvedores DNS |
| `--rotate-every <minutos> --rotate-cmd "<comando>"` | Executar um comando local de rotação em intervalo definido |

## Segurança e limites

- Use TLS e um token forte por telefone. Prefira o QR com fingerprint ou
  configure a validação do certificado manualmente.
- Configure usuário/senha no proxy ou restrinja seus clientes por firewall.
- O painel padrão usa **HTTP Basic sobre HTTP**; para acesso pela internet,
  proteja-o com HTTPS em um proxy reverso ou restrinja o acesso pela rede.
- Configurações, certificados privados, keystore, QR e credenciais não devem
  ser publicados.
- SOCKS5 implementa **CONNECT TCP**, sem `UDP ASSOCIATE`.
- HTTP suporta `CONNECT` e HTTP absoluto simples, uma requisição por conexão.
- Não há VPN para clientes, alteração de fingerprint TCP/IP ou traffic split.

## Estrutura do projeto

```text
agent/                  Agente Go: túnel reverso e conexões TCP de saída
server/                 Servidor Go, painel HTML embutido e API
server/assets/          Tabler, scripts, estilos e logo locais
internal/proxy/         Implementação SOCKS5 e HTTP
internal/tunnel/        Transporte de conexões TCP pelo túnel
android/                App Java/Material 3, recursos e configuração Gradle
scripts/                Build e inicialização via Termux
docs/                   Documentação técnica
.github/workflows/      CI e publicação de releases
config.example.json     Modelo de configuração
Dockerfile              Imagem multi-stage do servidor
docker-compose.yml      Servidor e portas publicadas
```

O histórico de análise que originou o projeto está em
[`docs/ANALISE-IPROXY.md`](docs/ANALISE-IPROXY.md). O 4G2Proxy é uma
implementação independente.

## Licença

[MIT](LICENSE).
