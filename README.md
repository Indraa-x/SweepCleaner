<div align="center">
  <img src="docs/img/sweepcleaner.png" alt="Ícone do SweepCleaner" width="88" height="88">
  <h1>SweepCleaner</h1>
  <p>Análise de cache e controle de prioridade para Windows 11.</p>
  <p>
    <a href="https://github.com/Indraa-x/SweepCleaner/releases/latest"><img src="https://img.shields.io/github/v/release/Indraa-x/SweepCleaner?style=flat-square&amp;label=release&amp;color=2563eb" alt="Release mais recente"></a>
    <img src="https://img.shields.io/badge/Windows-11%20x64-334155?style=flat-square&amp;logo=windows" alt="Windows 11 x64">
    <img src="https://img.shields.io/badge/Go-00ADD8?style=flat-square&amp;logo=go&amp;logoColor=white" alt="Feito em Go">
  </p>
  <p><strong><a href="https://github.com/Indraa-x/SweepCleaner/releases/latest">↓ Baixar para Windows</a></strong> · <a href="https://github.com/Indraa-x/SweepCleaner/releases">Todas as versões</a></p>
</div>

## Conquistas

| Resultado | Como foi verificado |
| --- | --- |
| **16,68 s → 0,45 s** na análise | Mediana de quatro execuções por versão com 10 mil arquivos de teste. As versões 7.4 e 7.5 encontraram os mesmos 9 mil arquivos elegíveis. |
| **160 trocas de categoria sem flashes brancos** | Sequência rápida nos temas claro e escuro, verificada no Windows. |
| **Prioridade reversível** | Um processo de teste passou de prioridade normal para abaixo do normal e voltou à normal. |

## O que você pode fazer

- **Analisar caches** de navegadores, Discord, shaders e arquivos temporários antigos. A exclusão exige confirmação.
- **Reduzir a disputa por CPU** em **Otimizar → Gerenciar eficiência**, escolhendo um processo em segundo plano. A prioridade pode ser restaurada pelo app e é restaurada ao fechar normalmente.
- **Escolher o visual** com temas claro, escuro ou do sistema, fonte Inter e opção de reduzir movimento.

<p align="center"><img src="docs/img/modo-de-eficiencia.png" alt="Tela Otimizar em tema escuro com o botão Gerenciar eficiência" width="680"></p>

## Download e compilação

O executável é portátil e não tem assinatura digital. Cada release inclui o EXE, o código-fonte e os hashes SHA-256.

Para compilar no PowerShell com Go 1.23 ou posterior:

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags='-H windowsgui -s -w' -o SweepCleaner.exe .
```

[Histórico de desenvolvimento](docs/HISTORICO.md) · [Licença da fonte Inter](fonts/LICENSE.txt)
