<p align="center"><a href="README.md">English</a> · <a href="README.hi.md">हिन्दी</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.id.md">Bahasa Indonesia</a> · <a href="README.ur.md">اردو</a> · <a href="README.ha.md">Hausa</a> · <strong>Português (Brasil)</strong> · <a href="README.bn.md">বাংলা</a> · <a href="README.ru.md">Русский</a> · <a href="README.am.md">አማርኛ</a></p>

<p align="center">
  <img src="brand/icon.png" width="112" height="112" alt="Ícone do MixMusic: dois anéis rosa e um botão de reproduzir sobre fundo preto" />
</p>

<h1 align="center">MixMusic</h1>

<p align="center"><strong>Um único player para YouTube Music e Spotify.</strong></p>

<p align="center">Cliente de YouTube Music e Spotify para macOS, Windows, Linux, Android, iPhone e iPad. O YouTube Music funciona sem conta. Uma busca, uma fila, playlists mistas, letras sincronizadas, podcasts, seus próprios arquivos de música, transmissão para outros aparelhos, temas e plugins.</p>

<p align="center"><sub>Esta é uma tradução do <a href="README.md">README em inglês</a>. Se houver diferenças, vale a versão atual em inglês.</sub></p>

<p align="center">
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml"><img src="https://github.com/fzn0x/mixmusic/actions/workflows/pages.yml/badge.svg" alt="Site" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases/latest"><img src="https://img.shields.io/github/v/release/fzn0x/mixmusic" alt="Última versão" /></a>
  <a href="https://github.com/fzn0x/mixmusic/releases"><img src="https://img.shields.io/github/downloads/fzn0x/mixmusic/total" alt="Downloads" /></a>
  <a href="https://pkg.go.dev/github.com/fzn0x/mixmusic"><img src="https://pkg.go.dev/badge/github.com/fzn0x/mixmusic.svg" alt="Referência do Go" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/fzn0x/mixmusic" alt="Versão do Go" /></a>
  <a href="https://awesomemygo.dev/apps/mixmusic"><img src="https://awesomemygo.dev/badge.svg" height="20" alt="Listado no Awesome MyGo" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-lightgrey" alt="macOS, Windows, Linux, Android, iPhone e iPad" />
  <a href="#licença"><img src="https://img.shields.io/badge/license-MIT%20or%20GPL--3.0-blue" alt="MIT ou GPL-3.0" /></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/313095?utm_source=trendshift-badge&amp;utm_medium=badge&amp;utm_campaign=badge-trendshift-313095" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/trendshift/repositories/313095/daily?language=Go" alt="fzn0x%2Fmixmusic | Trendshift" width="250" height="55"/></a>
  <a href="https://mixmusic.functionx.dev/make-a-theme/"><img src="docs/make-a-theme-badge.svg" alt="Crie um tema para a MixMusic no seu navegador" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="https://mixmusic.functionx.dev/">Site</a> ·
  <a href="https://github.com/fzn0x/mixmusic/releases/latest">Baixar</a> ·
  <a href="https://mixmusic.functionx.dev/docs/">Documentação</a> ·
  <a href="docs/features.md">Todos os recursos</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <img src="docs/banner.webp" alt="MixMusic no Android e no desktop exibindo a tela Início do Android ao lado do Tocando agora do desktop com letras sincronizadas palavra por palavra, romaji, tradução em inglês, espectro ao vivo, fila A seguir e barra de progresso ondulada no layout Glass." />
</p>

<p align="center"><sub>Início do Android ao lado do Tocando agora no desktop com letras palavra por palavra, romaji, tradução e uma barra de progresso ondulada (perfil de demonstração).</sub></p>

## Sumário

- [Por que o MixMusic](#por-que-o-mixmusic)
- [Comparação](#comparação)
- [Uma olhada](#uma-olhada)
- [Instalação](#instalação)
- [Comunidade](#comunidade)
  - [Crie um tema](#crie-um-tema)
  - [Crie um plugin](#crie-um-plugin)
  - [Compartilhe](#compartilhe)
- [Acessibilidade](#acessibilidade)
- [Créditos](#créditos)
- [Contribuindo](#contribuindo)
- [Licença](#licença)
- [Histórico de estrelas](#histórico-de-estrelas)
- [Contribuidores](#contribuidores)

## Por que o MixMusic

Se a sua música está dividida entre o YouTube Music e o Spotify, você costuma precisar de dois apps, com duas buscas, duas filas e duas bibliotecas. O MixMusic reúne os dois serviços em um só player nativo, junto com seus arquivos locais, servidores auto-hospedados e rádio.

| Recurso | MixMusic | YouTube Music | Spotify Desktop |
|---|---|---|---|
| Serviços e fila unificada | YouTube Music, Spotify, arquivos locais, Navidrome/Jellyfin e rádio em uma só fila | Apenas YouTube Music | Apenas Spotify e arquivos locais |
| Conta obrigatória | Não para o YouTube Music; opcional para Spotify e biblioteca | Não para reprodução básica na web; conta Google para biblioteca/mixes (anúncios no plano gratuito) | Sim (gratuito com anúncios; Premium para lossless e offline) |
| Memória e arquitetura | UI nativa em GPU com Go/MyGo; 84 MB medidos* | Navegador/Chromium PWA; 399 MB medidos* | App desktop Chromium/CEF; 578 MB medidos* |
| Letras sincronizadas e tradução | Sim: palavra por palavra, 9+ fontes, tradução em 47 idiomas, romaji/romanização | Letras sincronizadas; tradução sendo liberada aos poucos (Premium) | Letras sincronizadas; tradução oficial apenas no celular |
| Equalizador e som | EQ de 10 bandas (23 predefinições), 8.800+ AutoEq, DSP, modo exclusivo, Windows ASIO, espectrograma | Sem EQ integrado no desktop/PWA | EQ integrado no desktop (apenas reprodução local, não no Connect) |
| Layouts / temas / plugins | 5 layouts, 15 temas embutidos, temas da comunidade e plugins JS | Não | Não |
| Idiomas e RTL | 67 (EN + 66; 65 traduzidos por máquina); 4 RTL (AR/HE/FA/UR) | Dezenas via conta Google; RTL completo | Dezenas; suporte a RTL |
| Transmissão e ouvir junto | Cast (Chromecast/DLNA/FCast) + Ouvir com amigos P2P | Google Cast nativo; sem ouvir junto nativo | Spotify Connect + Jam (iniciado no celular, desktop entra) |
| Privacidade e telemetria | Sem conta, servidor, análise de uso ou telemetria próprios | Rastreamento da conta Google e anúncios no plano gratuito | Telemetria de conta, análise de escuta e anúncios no plano gratuito |
| Plataformas | macOS, Windows, Linux, Android, Android TV, iOS/iPadOS | Web/PWA (desktop/ChromeOS), apps móveis e de TV | Windows, macOS, Linux, apps móveis e de TV |
| Licença | MIT ou GPL-3.0 (builds do Windows: GPL-3.0 devido ao ASIO) | Proprietária | Proprietária |

\*Benchmark de memória (2026-11-12, Windows 11 Pro 32 GB): média do private working set entre todos os processos nos últimos 3 minutos de 10 minutos de reprodução no mudo de "Local Forecast - Elevator", de Kevin MacLeod: MixMusic 0.5.10 (84 MB, 1 processo, sem login), Chrome 147 tocando YouTube Music (399 MB, 10 processos, sem login, uma única aba) e Spotify 1.3.9 (578 MB, 7 processos, logado no volume 0, já que o Spotify exige login para tocar).

## Comparação

[docs/features.md](docs/features.md) lista cada recurso área por área, com a versão em que cada um chegou.

| Recurso | MixMusic | Spotube | Pear Desktop | Feishin | Nuclear |
|---|---|---|---|---|---|
| Arquitetura / stack de UI | Go + MyGo UI nativa em GPU + decodificadores em Go puro | Kotlin / Compose Multiplatform + Rust + GraalVM + vlcj | Electron 45 + SolidJS (wrapper web do YouTube Music) | Electron 43 + React 19 (MPV/Web) + Web/Docker | Tauri (Rust + React) |
| Fontes de música | YouTube Music, Spotify, local, Navidrome/Jellyfin, rádio | Apenas via plugins (traga seus próprios plugins de metadados/áudio) | Apenas YouTube Music | Apenas auto-hospedados (Navidrome, Jellyfin, OpenSubsonic) | Apenas via plugins (traga seus próprios plugins de metadados/áudio) |
| Busca unificada e fila mista | Sim (YouTube Music + Spotify + local + servidor) | Via plugins; fila mista no player | Não (apenas YouTube Music) | Não (um único servidor ativo) | Via plugins; um único provedor de metadados ativo |
| Reprodução sem conta | Sim (YouTube Music integrado) | Sim (depende dos plugins instalados) | Sim (igual ao YouTube Music na web) | Não (exige login em servidor auto-hospedado) | Sim (depende dos plugins instalados) |
| Letras sincronizadas palavra por palavra e romaji/tradução | Sim: palavra por palavra, 9+ fontes, romaji/romanização no dispositivo, tradução em 47 idiomas | Letras sincronizadas via LRCLIB/plugins (sem confirmação de sincronia por palavra) | Plugin: sincronizada por linha (LRCLIB/Genius/Megalobiz/YTMusic) + romanização | Sincronizada/simples (LRCLIB/Genius/NetEase/etc.) + furigana/romaji via Kuroshiro | Via plugins: palavra por palavra, furigana/pinyin, romanização e tradução |
| EQ / AutoEq / espectrograma | 10 bandas (23 predefinições), 8.800+ AutoEq, espectrograma, Exclusivo, ASIO | EQ de 10 bandas + predefinições, crossfade, norm. de volume (v6.2.0); sem AutoEq/espectrograma | Plugin: Web Audio EQ (predefinição `bass-booster`); sem AutoEq/espectrograma | EQ de 12 bandas (MPV/WebAudio); sem AutoEq/espectrograma | Plugin de Web Audio EQ; sem AutoEq/espectrograma |
| Layouts / temas / plugins | 5 layouts, 15 temas embutidos, temas e plugins JS do marketplace | 2 temas embutidos (Millennium, Modern) + pacotes ZIP de tema/ícones + plugins Zipline JS | Temas CSS personalizados + plugins embutidos ativáveis (SponsorBlock, downloader, etc.) | Temas embutidos + JSON personalizados (apenas desktop); sem loja de plugins | Temas básicos + JSON + lojas de Temas e Plugins |
| Transmissão / Ouvir junto / MCP | Cast (Chromecast/DLNA/FCast), Ouvir com amigos, controle remoto, MCP stdio | Salas sincronizadas Jam + seletor de saída; sem Cast/MCP | `music-together` (PeerJS) + HTTP `api-server`; sem Cast/MCP | Cast DLNA + controle remoto web; sem ouvir junto/MCP | Nuclear Jam remoto LAN para celular + MCP HTTP + servidores MPD; sem Cast |
| Arquivos de música locais | Sim (pastas, monitoramento, edição de tags, 9 formatos incl. ALAC/AIFF) | Sim (explorador de arquivos locais + playlists/álbuns/artistas locais) | Não | Não (apenas arquivos hospedados no servidor) | Nenhum scanner local integrado confirmado |
| Plataformas incl. Android TV | macOS, Win (x64/Arm), Linux, Android, Android TV, iOS | Win x64, macOS (Arm/Intel), Linux, Android, iOS IPA (sem manifest de Android TV) | Win, macOS, Linux (sem celular/TV) | Win, macOS, Linux, Web/Docker (sem celular/TV) | Win, macOS, Linux (sem celular/TV) |
| Licença | MIT ou GPL-3.0 (builds do Windows: GPL-3.0) | AGPL-3.0-or-later | MIT | GPL-3.0 | AGPL-3.0 |

## Uma olhada

<p align="center">
  <img src="docs/look-glass.webp" alt="Duas janelas do MixMusic no layout Glass: a tela Início, com fileiras de mixes e de músicas para descobrir e os comentários da música no painel ao lado; e as letras em tela cheia, iluminadas palavra por palavra sobre as cores em movimento da capa da música, com um player e um selo da qualidade do som sob a capa." />
</p>

<p align="center"><sub>O layout Glass: o Início com os comentários da música ao lado, e as letras em tela cheia sobre a capa em movimento.</sub></p>

<p align="center">
  <img src="docs/look-listen.webp" alt="Closes do MixMusic: letras sincronizadas iluminadas palavra por palavra, com romaji e tradução em inglês sob cada linha e seus controles; a fila A seguir; os controles de Tocando agora com barra de progresso ondulada; e os botões da barra do player para letras, fila, comentários, velocidade, timer de sono, volume e mini player." />
</p>

<p align="center"><sub>Letras iluminadas palavra por palavra com romaji e tradução, filas só suas e os botões do player.</sub></p>

<p align="center">
  <img src="docs/look-sound.webp" alt="Closes do MixMusic: o equalizador de 10 bandas com predefinições, headroom automático e perfis de fones de ouvido do AutoEq; os climas sonoros Slowed + reverb, Nightcore e 8D; o mini player sempre no topo; e os sete estilos de letras." />
</p>

<p align="center"><sub>Equalizador de 10 bandas com AutoEq, climas sonoros, o mini player e sete estilos de letras.</sub></p>

<p align="center">
  <img src="docs/look-yours.webp" alt="Closes do MixMusic: os 15 temas embutidos; sugestões de busca enquanto você digita; e a paleta de comandos, com cada ação e seu atalho." />
</p>

<p align="center"><sub>15 temas embutidos, busca enquanto você digita e a paleta de comandos.</sub></p>

## Instalação

Baixe o arquivo para o seu sistema na [última versão](https://github.com/fzn0x/mixmusic/releases/latest). O guia [Getting started](docs/getting-started.md) (em inglês) diz qual arquivo escolher. O [site](https://mixmusic.functionx.dev/pt-br/#download) tem um botão que baixa o arquivo para macOS, Windows, Linux e Android. No Android, `mixmusic-<version>-android.apk` funciona em qualquer celular.

O MixMusic precisa do macOS 13 ou mais recente e, no Linux, do GTK 4.14 com WebKitGTK 6.0: Ubuntu 24.04, Debian 13 e Fedora 40 ou mais novos, e não Ubuntu 22.04, Debian 12 nem Linux Mint 21. O Flatpak traz as próprias bibliotecas.

Um gerenciador de pacotes também pode instalá-lo e mantê-lo atualizado:

- **macOS**, Apple silicon ou Intel, com o [Homebrew](https://brew.sh):

  ```sh
  brew install --cask fzn0x/tap/mixmusic
  ```

- **Linux**, x86_64 ou arm64, com o [Nix](https://nixos.org) e os flakes ativados. O Nix compila o MixMusic a partir do código mais novo da main, à frente da última versão, e `nix profile upgrade` acompanha a main. `nix run github:fzn0x/mixmusic` o abre sem instalar.

  ```sh
  nix profile install github:fzn0x/mixmusic
  ```

- **Android**, com o [Obtainium](https://github.com/ImranR98/Obtainium), que instala os APKs das versões e as atualizações deles. No celular, toque no selo:

  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.mixmusic%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Ffzn0x%2Fmixmusic%22%2C%22author%22%3A%22fzn0x%22%2C%22name%22%3A%22MixMusic%22%2C%22additionalSettings%22%3A%22%7B%5C%22includePrereleases%5C%22%3Afalse%2C%5C%22apkFilterRegEx%5C%22%3A%5C%22-android-%28arm64-v8a%7Carmeabi-v7a%7Cx86_64%29%5C%5C%5C%5C.apk%24%5C%22%2C%5C%22autoApkFilterByArch%5C%22%3Atrue%7D%22%7D"><img src="docs/obtainium.png" width="161" height="48" alt="Get it on Obtainium" /></a>

  Ou escolha **Add app**, informe `https://github.com/fzn0x/mixmusic` como App source URL e defina **Filter links by regex** como a linha abaixo. O Obtainium então escolhe o APK do chip do seu celular e deixa de fora os da TV.

  ```text
  -android-(arm64-v8a|armeabi-v7a|x86_64)\.apk$
  ```

- **Android**, com o [F-Droid](https://f-droid.org), ou outro app que leia os repositórios dele. No F-Droid, abra Configurações › Repositórios, adicione o repositório do próprio MixMusic, com o endereço abaixo, e procure por MixMusic. O F-Droid então oferece cada versão. O [guia de primeiros passos](docs/getting-started.md#install) (em inglês) tem um código para escanear.

  ```text
  https://mixmusic.functionx.dev/fdroid/repo?fingerprint=3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8
  ```

## Comunidade

Qualquer pessoa pode instalar temas e plugins da comunidade pelo marketplace,
o ícone de loja na barra lateral, e você pode adicionar os seus.

### Temas

- **[Temas](https://mixmusic.functionx.dev/themes/)**: todos os temas, da MixMusic e da comunidade, desenhados no próprio visual, com uma página para cada um.
- **[Crie um tema](https://mixmusic.functionx.dev/make-a-theme/)**: comece por qualquer tema, mude as cores e as fontes no navegador, veja o contraste conferido enquanto edita e depois baixe o tema.

### Crie um tema

Um tema é um arquivo `theme.json` que define cores, fontes e cantos, que
aparecem no layout que o usuário escolheu.
[docs/themes.md](docs/themes.md) lista todos os tokens e mostra um tema
completo. Para testar o seu, coloque a pasta dele na pasta de temas
(Settings › Appearance › open themes folder, ou Configurações › Aparência ›
abrir pasta de temas) e escolha-o em Settings › Appearance.

### Crie um plugin

Um plugin é um módulo pequeno, escrito em TypeScript ou JavaScript, que
adiciona páginas, comandos, ações de faixa e widgets.
[docs/plugins.md](docs/plugins.md) documenta a API, com seus
[tipos](sdk/index.d.ts) para o seu editor. O
[sleep timer](community/plugins/sleep-timer) e o
[spectrum](community/plugins/spectrum) da comunidade são exemplos
funcionais.

### Compartilhe

1. Faça um fork deste repositório.
2. Adicione uma pasta: `community/themes/<id>/` com o `theme.json` dele para
   um tema, ou `community/plugins/<id>/` com o `plugin.json` e o `index.ts`
   dele para um plugin.
3. Rode `bun install`, `bun run build:plugins`, `go run ./tools/registry` e
   `go run ./tools/registry -check`.
4. Abra um pull request, com uma captura de tela.

Depois que ele for integrado, o CI o publica na
[branch registry](https://github.com/fzn0x/mixmusic/tree/registry), e ele
aparece no marketplace de todo mundo.
[community/README.md](community/README.md) traz os detalhes.

## Acessibilidade

O MixMusic busca atender às WCAG 2.2 AA. Cada controle tem um nome para os
leitores de tela e pode ser alcançado pelo teclado, a janela amplia até 200%,
e as animações param enquanto o seu sistema pede menos movimento. Ele ainda não
chegou lá: [Acessibilidade](docs/accessibility.md) conta o que funciona, o que ainda não, e como
começar só de ouvido. Se algo impede você de usar o MixMusic,
[conte para nós](https://github.com/fzn0x/mixmusic/issues/new?template=accessibility.yml).

## Créditos

O MixMusic é construído sobre estes projetos:

- **[MyGo](https://github.com/egoist/mygo)**, o framework de desktop com que
  o MixMusic é feito. O MixMusic usa a UI nativa do MyGo: o MyGo desenha cada
  janela por conta própria, em Go, sem webview, das páginas e da barra do
  player ao mini player. A linha de comando dele empacota o app, com os
  instaladores e as atualizações assinadas pelas quais ele se atualiza.
- **[Go](https://go.dev)**, a linguagem do app, com
  [purego](https://github.com/ebitengine/purego), que chama as bibliotecas
  do sistema sem cgo, e [golang.org/x/image](https://pkg.go.dev/golang.org/x/image)
  e [golang.org/x/text](https://pkg.go.dev/golang.org/x/text).
- **[Sobek](https://github.com/grafana/sobek)**, o motor de JavaScript em que
  cada plugin roda.
- **[Nix](https://nixos.org)**, que fixa as ferramentas com que as versões
  são compiladas e compila o MixMusic para Linux a partir do código-fonte.
- **[GoReleaser](https://goreleaser.com)**, que publica as versões, e o
  [nFPM](https://nfpm.goreleaser.com) dele, que gera os pacotes RPM.
- **[Bun](https://bun.sh)**, que roda a compilação, e
  **[TypeScript](https://www.typescriptlang.org)**, que compila os plugins e
  verifica os tipos do SDK de plugins.
- **[Zola](https://www.getzola.org)**, que compila o site.
- **[NSIS](https://nsis.sourceforge.io)**, que faz os instaladores do
  Windows, e o [appimagetool](https://github.com/AppImage/appimagetool), os
  AppImages.
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)**, que encontra o áudio das
  faixas que o MixMusic não consegue encontrar sozinho.
- **[SponsorBlock](https://sponsor.ajay.app)**, o banco de dados aberto e
  colaborativo das partes de vídeos do YouTube, de Ajay Ramachandran e seus
  colaboradores, cujas partes o MixMusic pula quando você pede. Uses
  SponsorBlock data licensed under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/)
  from https://sponsor.ajay.app/.
- **[Better Lyrics](https://betterlyrics.org)**, cujo serviço guarda letras
  sincronizadas palavra por palavra.
- **[Unison](https://unison.betterlyrics.org)**, o banco de dados aberto e
  colaborativo de letras, sob a Unison Community License, e **[LRCLIB](https://lrclib.net)**, o
  banco de dados aberto de letras sincronizadas.
- **[kagome](https://github.com/ikawaha/kagome)**, o analisador morfológico
  de japonês que lê os kanji das letras para gerar o romaji, com o
  dicionário IPA do
  [kagome-dict](https://github.com/ikawaha/kagome-dict), feito a partir do
  mecab-ipadic, que o MixMusic baixa na primeira vez que o romaji é ligado.
- **[libopus](https://opus-codec.org)**, de quem o decodificador Opus é um
  port, e **[SharpJaad](https://github.com/jimm98y/SharpJaad)**, o port em
  C# do [JAAD](https://sourceforge.net/projects/jaadec/) de que o
  decodificador AAC deriva.
- **[Chromium](https://www.chromium.org)**, com o Web Audio dele, de que os
  filtros do equalizador, o nivelamento de volume e o visualizador são
  ports, a partir do biquad, do DynamicsCompressor e do AnalyserNode.
- **[AutoEq](https://github.com/jaakkopasanen/AutoEq)**, de Jaakko Pasanen
  e seus colaboradores, cujos perfis corrigem o som dos fones de ouvido, no
  formato do [Equalizer APO](https://sourceforge.net/projects/equalizerapo/).
- **[go-mp3](https://github.com/hajimehoshi/go-mp3)** e
  **[jfreymuth/vorbis](https://github.com/jfreymuth/vorbis)**, que
  decodificam os arquivos MP3 e Vorbis do seu computador, e
  **[Xiph.Org](https://xiph.org)**, de quem `flac` e `ogg` leem o FLAC e o
  Ogg.
- **[FFmpeg](https://ffmpeg.org)**, com o qual os testes dos decodificadores
  comparam.
- **[Selawik](https://github.com/microsoft/Selawik)**,
  **[Quicksand](https://github.com/andrew-paglinawan/QuicksandFamily)**,
  **[Roboto Flex](https://github.com/googlefonts/roboto-flex)**,
  **[Archivo](https://github.com/Omnibus-Type/Archivo)** e
  **[Inter](https://github.com/rsms/inter)**, as fontes das
  janelas.
- **[Material Color Utilities](https://github.com/material-foundation/material-color-utilities)**,
  de quem a ciência de cor HCT, da qual vêm as cores dos temas Material, é um
  port.
- **[FCast](https://docs.fcast.org)**, o protocolo aberto com que o MixMusic
  toca em receptores FCast. O MixMusic é uma implementação independente dele e
  não é afiliado à FUTO; FCast é marca registrada da FUTO.
- **[Kevin MacLeod](https://incompetech.com)**, cuja música, sob
  [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), toca no site.

[Créditos](docs/credits.md) nomeia cada projeto, artigo e padrão em que o
MixMusic se baseia.

## Contribuindo

Correções, recursos, temas, plugins e relatos de bugs são todos bem-vindos.

- **Relate um problema** em Settings › About › report a problem
  (Configurações › Sobre › relatar um problema). Ele abre uma nova issue no
  GitHub com sua versão, sistema, tema e plugins já preenchidos. Ou
  [abra uma issue](https://github.com/fzn0x/mixmusic/issues/new) você mesmo.
- **Envie uma mudança** como um pull request. O
  [CONTRIBUTING.md](CONTRIBUTING.md) explica as verificações a rodar, o
  estilo dos commits e a entrada no changelog que uma mudança que as pessoas
  vão notar exige.
- **Compartilhe um tema ou um plugin:** veja [Comunidade](#comunidade).
- **Relate uma vulnerabilidade** em particular, como diz o
  [SECURITY.md](SECURITY.md).

Todos que participam seguem o [código de conduta](CODE_OF_CONDUCT.md).
O [CONTRIBUTORS.md](CONTRIBUTORS.md) agradece às pessoas cujo código, ideias
e relatos moldaram o MixMusic.

## Licença

O MixMusic tem licença dupla: use-o sob a [licença MIT](LICENSE-MIT) ou a
[GNU General Public License, versão 3](LICENSE-GPL), a que você preferir.
As contribuições são aceitas sob as duas. As fontes em `fonts` estão sob a
SIL Open Font License: a do [Selawik](fonts/OFL.txt), a do
[Quicksand](fonts/quicksand-OFL.txt), a do
[Roboto Flex](fonts/robotoflex-OFL.txt), a do
[Archivo](fonts/archivo-OFL.txt) e a da
[Inter](fonts/interdisplay-OFL.txt). O decodificador Opus é um port do
libopus, sob [a licença BSD dele](opus/LICENSE.libopus), o decodificador AAC
deriva do SharpJaad, sob [a licença MIT dele](aac/LICENSE.sharpjaad), e a
ciência de cor HCT é um port do Material Color Utilities, sob
[a licença Apache dele](internal/hct/LICENSE.material-color-utilities). Outras
partes mantêm as licenças daquilo de que derivam, como os filtros do Web
Audio do Chromium, o go-mp3, o jfreymuth/vorbis, o kagome e os dados do
Unihan: [Licença](docs/license.md) lista cada uma.

As builds do MixMusic para Windows incluem um pacote sob a GPL,
versão 3 apenas, então essas builds estão sob a GPL, versão 3, como um todo:
[Licença](docs/license.md) diz qual pacote, e como fazer a build sem ele.

O MixMusic não é afiliado, endossado nem patrocinado pelo Spotify ou pelo
Google. Ele toca o que esses serviços oferecem a seus usuários, pelas
interfaces dos próprios serviços; use-o como os termos deles permitirem.
Spotify e YouTube Music são marcas registradas de seus donos.

## Histórico de estrelas

<a href="https://www.star-history.com/#fzn0x/mixmusic&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
    <img alt="Gráfico do histórico de estrelas" src="https://api.star-history.com/svg?repos=fzn0x/mixmusic&type=Date" />
  </picture>
</a>

## Contribuidores

Obrigado a todos cujo código, temas, plugins, traduções, ideias e relatos de bugs moldaram o MixMusic. Veja [CONTRIBUTORS.md](CONTRIBUTORS.md) para a lista completa.

<a href="https://github.com/fzn0x/mixmusic/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=fzn0x/mixmusic" alt="Contribuidores do MixMusic" />
</a>
