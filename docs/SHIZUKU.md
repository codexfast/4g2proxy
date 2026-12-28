# Troca de IP com Shizuku

A partir do APK 1.4, o 4G2Proxy pode alternar o modo avião sem root por meio
do [Shizuku](https://shizuku.rikka.app/). A integração é opcional e desativada
por padrão. O compartilhamento de internet funciona sem ela.
Esta integração requer Android 7 ou superior; o proxy continua compatível
com Android 6, onde o provider Shizuku fica desabilitado.

## Configurar

1. Instale o Shizuku pelo [site oficial](https://shizuku.rikka.app/download/).
2. Inicie o serviço conforme o [guia oficial](https://shizuku.rikka.app/guide/setup/).
   - Android 10 ou anterior: conecte ao computador por USB e execute o comando
     exibido pelo Shizuku em **Ver o comando**. Repita após reiniciar o aparelho.
   - Android 11 ou superior: pode usar a depuração sem fio conforme o guia.
3. No menu de três pontos do 4G2Proxy, abra **Troca de IP sem root**.
4. Ative **Usar Shizuku para trocar IP**.
5. Toque em **Autorizar Shizuku** e permita o acesso no diálogo do Shizuku.
6. Toque em **Testar modo avião**. O teste interrompe a rede por cerca de
   cinco segundos e mostra o resultado na mesma tela.
7. Com o compartilhamento ativo, use **Detalhes → Trocar IP** no painel.

O suporte ao comando varia por fabricante e firmware. Shizuku não faz root,
não desbloqueia o bootloader e não garante que a operadora forneça outro IP.

## Funcionamento

- O APK inclui apenas a API oficial Shizuku 13.1.5, sob licença MIT.
  O aplicativo Shizuku é instalado separadamente pelo usuário.
- O pacote `com.fourgtwoproxy.rotation` isola a interface de configuração,
  a conexão com Shizuku e o serviço privilegiado.
- A API AIDL aceita apenas iniciar um ciclo e consultar o resultado. Não
  recebe comandos, caminhos ou argumentos arbitrários do painel.
- O ciclo executa no UserService do Shizuku, no próprio celular. A perda do
  túnel durante o modo avião não cancela a etapa de desligamento.
- O serviço recusa ciclos simultâneos e verifica o estado do modo avião.
  O desligamento é tentado em `finally`, inclusive após erro de ativação.
- O painel confirma que a rotação foi **iniciada**, não que o IP mudou.
  Após reconectar, confira o IP no painel. O teste local apresenta o resultado
  do ciclo na tela de configuração.
- Se Shizuku estiver habilitado e autorizado, ele tem preferência. Quando
  estiver indisponível, o método root existente pode ser usado, se autorizado.
  Não há fallback depois de despachar um ciclo pelo Shizuku.
- O controle Go → Java permanece em loopback e exige um token efêmero por
  execução, entregue ao agente por variável de ambiente.

## Resolver problemas

| Mensagem / situação | Ação |
| --- | --- |
| Shizuku não instalado | Use o link de download oficial na tela |
| Shizuku parado | Abra e inicie o serviço novamente |
| Falta autorizar | Toque em Autorizar; se negou permanentemente, autorize pelo Shizuku |
| Android não permitiu consultar o modo avião | Esse firmware pode não suportar o comando com privilégios ADB |
| Modo avião já ligado | Desligue manualmente antes de testar |
| Conexão Shizuku perdida | Confira o estado do modo avião no aparelho antes de tentar novamente |
| IP permanece igual | A operadora pode reutilizar o endereço após a reconexão |

Mantenha o Shizuku permitido em segundo plano. Encerrar à força o serviço,
reiniciar o aparelho ou revogar a autorização durante o ciclo pode impedir
a restauração automática; nesse caso, desligue o modo avião manualmente.

## Compatibilidade

Validado em aparelho físico LG K42 (LM-K420), Android 10, com Shizuku
13.6.0 iniciado via ADB: autorização pelo diálogo oficial, ciclo iniciado
no APK 1.4 e conclusão com modo avião desligado. O UserService executou
como `shell`, sem root. Esse teste não garante suporte em outros firmwares.

O protocolo de túnel continua na versão 2, compatível com o servidor 1.3.
O painel recompilado inclui o texto sobre Shizuku; nenhum cadastro ou novo QR
é necessário. APK e agente Go embarcado devem ser compilados juntos, pois o
controle local agora é autenticado.

A licença da API acompanha o APK em `assets/licenses/Shizuku-API.txt`.
