# SweepCleaner 7.6

Aplicativo portátil para Windows 11 x64. Analisa caches conhecidos e permite escolher o que limpar, com confirmação antes da exclusão. Também inclui controle reversível da prioridade de CPU de aplicativos em segundo plano.

- [Baixar o SweepCleaner 7.6 para Windows x64](https://github.com/Indraa-x/SweepCleaner/releases/download/v7.6/SweepCleaner-7.6.exe)
- [Ver todas as versões e o código-fonte de cada release](https://github.com/Indraa-x/SweepCleaner/releases)

A janela inicial se ajusta à área útil da tela. O modo de eficiência volta ao estado normal da interface assim que a sessão selecionada termina. O vidro local deixa de excluir a janela de capturas quando ela fica parcialmente fora do monitor e retoma o desfoque quando volta à área visível.

## Otimizações introduzidas na versão 7.5

Na análise, o SweepCleaner usa os atributos Win32 que o Windows já devolve ao enumerar os arquivos. Os diretórios continuam sendo verificados, e a confirmação e as verificações individuais antes de uma remoção continuam obrigatórias.

Em **Otimizar → Gerenciar eficiência**, escolha um aplicativo da sua sessão que esteja executando trabalho em segundo plano. O SweepCleaner aplica a classe de prioridade de CPU `BELOW_NORMAL_PRIORITY_CLASS` ao processo escolhido. Isso pode reduzir a disputa por CPU quando há outros aplicativos trabalhando ao mesmo tempo. Use **Restaurar prioridade** para desfazer. A prioridade também é restaurada ao fechar normalmente o SweepCleaner. O modo atua em um processo por vez e não modifica arquivos.

Em quatro execuções por versão em Windows, a mediana da análise de uma pasta de teste com 10 mil arquivos passou de 16,68 s na 7.4 para 0,45 s na 7.5. As duas versões reportaram 9 mil arquivos elegíveis e os mesmos totais. Uma junção apontando para fora do cache foi ignorada. Em um processo descartável, o Windows confirmou a sequência de prioridade normal, abaixo do normal e normal. Nenhuma limpeza foi executada.

## Confirmações da versão 7.4

As confirmações e os avisos usam a paleta, a fonte Inter e os botões arredondados da interface. Na confirmação de limpeza, Cancelar recebe o foco inicial e Esc fecha a janela. A limpeza continua dependendo de uma confirmação explícita.

## Correção de pintura introduzida na versão 7.3

Na troca de categorias, o Windows agora reposiciona e mostra ou esconde os controles em um único lote. A pintura do novo painel ocorre depois que o lote termina, sem limpar os botões com a cor padrão do Windows. O layout da 6.9 e a opção de vidro local são preservados.

No Windows 11, uma sequência de 160 trocas rápidas nos temas escuro e claro reproduziu 60 áreas claras indevidas na 7.2. A mesma sequência não encontrou áreas claras, imagens da página anterior ou erros de visibilidade na 7.3.

## Interface restaurada na versão 7.2

Esta versão retoma a interface da 6.9, com seus ícones, cores, fonte Inter e posições dos controles. O acrílico nativo usa a área de trabalho e as janelas atrás do aplicativo quando o Windows oferece o efeito. Quando a transparência do sistema está desligada, a aparência sólida da 6.9 é usada por padrão.

O menu da janela (`Alt+Espaço`) oferece **Vidro local** como opção. O modo usa somente o retângulo atrás do SweepCleaner enquanto ele está em primeiro plano, desfoca os pixels em memória e os descarta ao perder o foco ou desligar o vidro. Não salva nem envia imagens e não mexe na configuração global do Windows. Durante o uso, o Windows exclui a janela do SweepCleaner de certas capturas e gravações. O modo exige confirmação para ser ativado pelo menu.

O teste no Windows comparou dois estados de uma janela sintética colocada atrás do aplicativo. O vidro acompanhou a mudança de cor e misturou a transição entre os dois lados com a transparência global desligada.

## Tipografia introduzida na versão 6.9

A interface usa Inter 4.1 em títulos, valores, textos, navegação, botões e no conteúdo das janelas de confirmação. Os pesos Regular e SemiBold são carregados pelo próprio executável, sem instalar fontes no Windows. A barra de título nativa segue a tipografia do sistema.

A fonte Inter foi fornecida pelo [projeto oficial](https://github.com/rsms/inter/releases/tag/v4.1) e é redistribuída sob a SIL Open Font License 1.1, incluída em `fonts/LICENSE.txt` e no executável. A licença embutida pode ser consultada com `SweepCleaner-7.6.exe --font-license`.

## Ícones introduzidos na versão 6.8

A versão 6.8 redesenha os ícones em uma grade comum, com traços ajustados ao tamanho e às cores do tema. O painel usa símbolos distintos para espaço recuperável, análise em andamento e limpeza concluída. A navegação, as categorias, os ajustes, a seção de privacidade e os botões de ação também receberam novos símbolos. O ícone usado pelo Windows vem incorporado em seis tamanhos.

Para regenerar o ícone do aplicativo, execute `python make_app_icon.py` e `python make_icon_resource.py` nesta pasta.

## Desempenho introduzido na versão 6.7

A versão 6.7 parte do código da 6.6 e mantém o formato portátil para Windows x64. O temporizador roda sob demanda, usa o tempo monotônico decorrido entre quadros e interrompe os pulsos quando a janela está parada ou minimizada. O resultado da análise chega à janela por mensagem, sem consulta periódica. O desenho reaproveita buffers, objetos e contornos e atualiza regiões independentes, como o indicador lateral, o resumo e a barra de progresso.

### Testes da 6.7 em Windows 11 25H2

O perfil comparou builds instrumentadas da 6.6 e da 6.7 em três execuções de cerca de 7,45 segundos por versão. A sequência percorreu as páginas, alternou temas e mudou a seleção das categorias. Os totais da tabela mostram a mediana das três execuções. O intervalo de pintura usa o percentil 95 de todos os intervalos medidos durante a troca de tema.

| Medição | 6.6 | 6.7 |
| --- | ---: | ---: |
| Redesenhos completos da área principal | 171 | 27 |
| Criações de contextos de desenho GDI+ durante a medição | 7.996 | 5 |
| Picos de objetos GDI mantidos pelo processo | 34 | 64 |
| Tempo de CPU do processo | 1.344 ms | 1.234 ms |
| Intervalo entre pinturas da janela na troca de tema, p95 | 31,9 ms | 17,0 ms |
| Atualizações de animação no trecho final de 350 ms em repouso | 4 | 0 |

Os tempos foram medidos na aplicação Win32. A taxa de apresentação pelo compositor varia conforme o sistema. Também foram verificados o desenho claro e escuro, a navegação por botões nativos, a seleção, a redução de movimento, a minimização e restauração e a entrega do resultado de uma análise real com um arquivo de teste isolado. A análise deixou o arquivo intacto.

## Recursos e histórico

Windows 11 x64, portátil, Go e Win32/GDI+. Nova barra lateral com cinco páginas reais: Início (todas as categorias), Caches (navegadores e Discord), Otimizar (shaders DirectX e drivers gráficos), Temporários (Temp do usuário, arquivos sem alteração há pelo menos 7 dias) e Ajustes (tema, movimento, análise inicial e seleção persistente). A análise examina todos os caminhos conhecidos, porém seleção, total e confirmação de limpeza são limitados à página atual. Temporários começam desmarcados. A navegação fica bloqueada durante operações. Otimizar não altera configurações do Windows nem promete melhorar FPS; shaders podem precisar ser recompilados. Não abrange todos os aplicativos.

Ícones desenhados com antialiasing, transição de destaque da navegação e entrada suave do título; suporta a preferência de redução de movimento do Windows. Mantém a lógica de análise e remoção da V5. Exclusão permanente mediante confirmação; feche os aplicativos antes. Não exige administrador. Nenhum arquivo foi removido no PC do usuário.

## Compilar no PowerShell (Go 1.23+)
```powershell
$env:GOOS='windows'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
$env:GO111MODULE='on'
go build -trimpath -ldflags='-H windowsgui -s -w' -o SweepCleaner-7.6.exe .
```

## Validação das versões anteriores
Compilação cruzada Windows x64 concluída; rotinas de análise e remoção comparadas com a V5 e preservadas. Sem execução em Windows real, portanto aparência, funcionamento e fluidez não foram validados no aparelho. Executável sem assinatura digital.

O ícone é incorporado no recurso PE RT_GROUP_ICON 101 e seis imagens RT_ICON. O arquivo .syso acompanha o código-fonte; para regenerá-lo, execute `python make_icon_resource.py`. A janela e a barra lateral carregam o recurso diretamente do executável, sem arquivo .ico externo. As seis imagens foram verificadas byte a byte no executável.

Na versão 6.3, o aviso redundante após uma análise sem erros foi removido; avisos de ocorrências ignoradas e resultados da limpeza permanecem.

Na versão 6.4, a barra lateral passou de 88 para 112 unidades lógicas, com botões de 100 unidades, logotipo centralizado e rótulos centralizados em linha única com margem. A área de conteúdo mantém suas dimensões. Compilação cruzada realizada; aparência no Windows real ainda não verificada.

## Novidades 6.5
Ajustes agrupados, controles de linha completa com ícones, interruptores animados, tema Sistema/Claro/Escuro (clique para alternar), análise ao abrir desativada por padrão, opção de lembrar seleção desativada por padrão e restauração de padrões com confirmação. Preferências armazenadas em %APPDATA%\SweepCleaner\preferences.json. A confirmação de exclusão continua obrigatória. O modo automático apenas analisa, nunca exclui. Compilação cruzada concluída, sem teste visual ou de execução no Windows.

## Novidades 6.6 — Motion refinado
Transições de conteúdo de 260 ms, entrada de 320 ms, deslocamento sutil do título, indicador lateral deslizante, feedback de clique e interruptores com leve deformação. A conclusão da limpeza recebe um símbolo animado; o contador e o progresso anteriores permanecem. Buffers GDI reutilizados para evitar criar bitmaps a cada pintura. Atualização por mensagens de entrada, temporizador de 16 ms durante animações e verificação de 80 ms em repouso. Respeita a redução de movimento; 60 FPS é uma meta, não uma medição. Lógica de limpeza e preferências preservadas. Compilação cruzada concluída; sem teste visual, benchmark ou execução em Windows real.

