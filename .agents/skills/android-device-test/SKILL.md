---
name: android-device-test
description: "Testa páginas web locais em um celular ou tablet Android físico ligado por USB, com toque real do sistema (adb) e leitura da página pelo Chrome DevTools. Use quando o usuário pedir para testar no celular, no aparelho, no smartphone ou em dispositivo real, quando mencionar adb, depuração USB ou Android conectado, e depois de mudar arrastar e soltar, toque longo, gestos, rolagem ou layout mobile: a emulação do navegador não reproduz o toque longo do Android nem a barra de endereço. Não use para apps nativos ou jogos Godot, nem para iPhone."
---

# Teste em Android físico

O aparelho abre a página servida neste computador, recebe gestos do próprio Android e o
script lê o resultado pelo DevTools. Exemplo do que isso pega: com o dedo parado meio
segundo antes de arrastar, o Android tenta selecionar texto, dispara `contextmenu` e
cancela o arraste. No Chrome emulado o mesmo teste passa.

Use primeiro a emulação para o grosso (é mais rápida) e o aparelho para gestos e para a
conferência final.

## O aparelho é pessoal

Ele tem abas, notificações e mensagens de verdade, e alguém pode estar com ele na mão.

- Avise o usuário antes de começar e peça para não mexer no aparelho durante o teste.
- Faça gestos e capturas só por `scripts/phone.cjs`. Antes de cada um ele confere se o
  Chrome está em foco e a aba de teste visível, e para se não estiver. Um `adb shell input`
  solto pode tocar em outro app. A conferência não é perfeita: uma notificação pode surgir
  entre ela e o toque.
- Se o script parar com "aparelho em uso", não insista: veja o que houve e avise.
- Não liste nem leia as outras abas. Se uma captura pegar conteúdo pessoal, apague e conte.
- Não troque configurações, não use root nem contorne bloqueios do Android. `adb tcpip`
  (depuração por Wi-Fi) abre uma porta na rede: só com autorização do usuário.
- Não teste contra produção nem grave no banco de desenvolvimento: use uma cópia
  descartável dos dados.

## Preparo

Requisitos: `adb` e Node 22 ou mais novo no computador; Chrome no aparelho.

1. `adb devices`. Se aparecer `unauthorized`, ativar a depuração não basta: o usuário
   precisa desbloquear a tela e aceitar "Permitir depuração USB?". `adb reconnect offline`
   mostra o aviso de novo. Com mais de um aparelho, defina `ANDROID_SERIAL`.
2. Rode o autoteste, que usa uma página própria e não depende do projeto:

   ```sh
   node .agents/skills/android-device-test/scripts/check.cjs
   ```

   Se ele falhar, resolva a conexão antes de investigar a aplicação.
3. Suba a aplicação e descubra **todas** as portas que o navegador usa (página, API,
   imagens). Cada uma precisa de redirecionamento, senão a página abre sem dados.
4. Se cookies, CORS ou iframes dependem do domínio, use nomes `*.localhost`
   (`app.exemplo.localhost`, `api.exemplo.localhost`): o Chrome os resolve para o próprio
   aparelho, sem mexer em DNS. Libere essas origens no backend de teste.
5. Reproduza os cabeçalhos que o proxy de produção acrescenta (CSP, `frame-ancestors`),
   quando fizerem diferença.

## Escrever o teste

Coloque o teste na pasta temporária da sessão, não no repositório.

```js
const { connect, ok } = require('/caminho/do/repo/.agents/skills/android-device-test/scripts/phone.cjs');

(async () => {
  const p = await connect({
    url: 'http://app.exemplo.localhost:3000/',
    ports: { 3000: 3000, 8080: 8080 }, // porta no aparelho: porta no computador
  });
  try {
    await p.go('/lista', '.item');              // abre e espera o seletor
    await p.scrollTo('.item:nth-child(2)', 0.3); // deixa o elemento a 30% da altura
    const de = await p.box('.item:nth-child(2) .alca');
    const ate = await p.box('.item:nth-child(4)');
    await p.drag(de, { x: ate.x, y: ate.bottom - 4 });
    ok('moveu', (await p.eval(() => document.querySelector('.item').id)) !== 'a');
    ok('sem erros', !p.errors.length, p.errors.join('; '));
  } finally {
    await p.close({ clear: ['http://app.exemplo.localhost:3000', 'http://api.exemplo.localhost:8080'] });
  }
})().catch((e) => { console.error(e.message); process.exitCode = 1; });
```

Coordenadas são sempre pixels CSS da janela; o script converte para a tela.

| Método | O que faz |
|---|---|
| `tap(x, y)` | toque curto |
| `swipe(x, y, dy, ms)` | desliza sem segurar; com `ms` alto, arrasta sem toque longo |
| `drag(de, ate, ms)` | **segura até o toque longo**, move em linha reta e solta |
| `box(seletor)` | posição: `x`, `y` (centro), `left`, `top`, `right`, `bottom` |
| `eval(fn, arg)` / `evalIn(origem, fn, arg)` | roda na página / dentro de um iframe de outra origem |
| `setCookie({...})` | parâmetros de `Network.setCookie` do DevTools |
| `record()` / `events()` | grava e devolve os eventos de toque recebidos pela página |
| `shot(arquivo.png)` | captura da tela |

## O que testar em telas com gestos

- **Arrastar das duas formas:** `drag` (segurando) e `swipe` lento a partir da alça (sem
  segurar). O navegador trata as duas de modo diferente.
- **Rolar com o dedo sobre itens arrastáveis:** a página rola e nada muda de lugar.
- **Arrastar até a borda:** a página rola sozinha. Comece perto da borda e use `ms` alto
  (6000 a 9000), porque a rolagem só acontece enquanto o dedo está nos últimos pixels.
- **Salvar e recarregar:** compare o que voltou do backend com o que estava na tela.
- **Iframes:** some a posição do iframe e a escala do CSS ao calcular o toque.

## Quando um gesto falha

Antes de mudar código, veja os eventos: `await p.record()`, o gesto, `await p.events()`.

| Sequência | Causa provável |
|---|---|
| `contextmenu` e depois `pointercancel` | toque longo tomou o gesto: `user-select: none`, `-webkit-touch-callout: none` e `preventDefault` no `contextmenu` de toque, só nos itens arrastáveis |
| `pointercancel` logo no início, com `scroll` | o navegador assumiu a rolagem: `touch-action: none` na alça (não no item inteiro, ou a lista deixa de rolar) |
| nenhum evento | algo por cima do elemento, coordenada fora da tela ou teclado aberto |

Confirme que a falha é da aplicação e não do teste, e repita o teste depois de corrigir.
Confira também o mouse no desktop: arrastar e botão direito devem continuar iguais.

## Armadilhas

- `scroll-behavior: smooth` faz medir a posição no meio da animação. `scrollTo` do script já
  rola de forma instantânea.
- O teclado virtual muda a altura da janela e invalida as coordenadas. Preencha campos por
  `eval` (valor mais evento `input`) ou feche o teclado antes do próximo gesto.
- Queda do USB apaga os redirecionamentos. `journalctl -k | grep usb` confirma; troque o
  cabo ou a porta, use testes curtos e rode de novo.
- Na **emulação** do Chrome, o toque sintético dentro de iframe isolado cai deslocado, e o
  `boundingBox` do Playwright ignora `transform: scale` do iframe. Não são defeitos da
  página.

## Encerrar e relatar

`close()` apaga cookies e dados das origens em `clear`, fecha a aba e desfaz os
redirecionamentos. Se o USB caiu antes, diga ao usuário qual aba fechar. Pare também os
servidores e contêineres que você criou.

No relato, informe modelo do Android e versão do Chrome (`p.device`), o que foi testado, o
que ficou de fora (iPhone, outros navegadores) e lembre que a depuração USB pode ser
desativada.
