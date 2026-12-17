# Arquitetura do Denali

> Português | [English](architecture.md) · Voltar ao [README](../README-PT.md)

## Fronteiras do Monorepo

O Denali é estruturado como um monorepo Go 1.20 de dois componentes coordenados por um `Makefile` raiz. Nem a raiz do repositório nem serviços externos compartilham pacotes Go entre os limites; servidor e cliente se comunicam exclusivamente por endpoints HTTP JSON.

- **`server/` (`github.com/carlosrabelo/denali/server`)**: servidor central de impressão (`denali`) que monitora filas virtuais, executa verificações de política, encaminha trabalhos aprovados e serve as interfaces web.
- **`client/` (`github.com/carlosrabelo/denali/client`)**: aplicativo opcional de bandeja para estações (`denali-client`) que registra sessões ativas, consulta trabalhos retidos e abre sessões autenticadas no navegador.
- **Compatibilidade Alvo**: ambos os módulos declaram `go 1.20` e realizam cross-compilation para Windows Server 2008 R2 e Windows 7 (`Windows 6.1`) com `GOTOOLCHAIN=go1.20.14 GOOS=windows GOARCH=amd64 CGO_ENABLED=0`.

### Pacotes do Servidor (`server/server/internal/`)

| Pacote | Responsabilidade |
| --- | --- |
| `account` | Normaliza nomes Windows/UPN (`DOMÍNIO\usuário`, `usuário@domínio`) e faz comparações sem distinção de maiúsculas |
| `admin` | Interface web administrativa isolada, autenticação, seleção de impressoras, LDAP, cotas e registros |
| `agent` | Loop de consulta à fila coordenando pausa, notificações de retenção e encaminhamento automático |
| `api` | API HTTP JSON para estações (`POST /api/*`) protegida por tokens de sessão |
| `config` | Leitura e validação de flags CLI do servidor |
| `cups` | Wrapper CLI do CUPS Linux e parser de trabalhos do `lpstat` |
| `desk` | Snapshot em memória de trabalhos retidos e histórico recente de até 20 ações |
| `directory` | Cliente LDAP / Active Directory, catálogo em memória `Book` e consultas diretas |
| `forward` | Move ou transmite bytes spool para a impressora física, registra impressões e arquiva arquivos |
| `gate` | Avaliação estrita de política de liberação em cinco etapas |
| `hold` | Rastreia IDs entre ciclos de polling para registrar avisos apenas uma vez por pausa |
| `i18n` | Catálogos de tradução embutidos `en.json` e `pt.json` |
| `job` | Estrutura `Job` e constantes Win32 `JOB_STATUS_*` / `JOB_CONTROL_*` |
| `logging` | Inicialização de log em stderr ou arquivo em modo append (`0644`) |
| `notify` | Interface de notificação de trabalhos retidos e adaptador de log |
| `pass` | Tickets de uso único de 90 segundos (16 bytes aleatórios) para abertura da estação no navegador |
| `paths` | Resolução de diretórios de configuração, dados e arquivos por plataforma |
| `printers` | Abstração de catálogo de impressoras e implementações Windows/CUPS/Memory |
| `record` | Persistência JSON atômica (`accounts`, `blocks`, `quotas`), JSONL (`prints`) e limpeza de retenção |
| `service` | Integração com o Windows Service Control Manager |
| `session` | Armazenamento em memória de sessões de estações e normalização de nomes UNC |
| `settings` | Persistência de `denali-settings.json`, padrões e acesso thread-safe em tempo real |
| `spool` | Polling da fila virtual, placeholder `Idle`, troca ao vivo `Follow`, CUPS e spooler Win32 |
| `stamp` | Formatação configurável de data/hora (`iso`, `dmy`, `mdy`) |
| `station` | Orquestrador principal do servidor ligando stores, filas, agente, listeners e sincronização periódica |
| `ui` | Folha de estilos compartilhada embutida (`theme.css`) |
| `web` | Estação de Liberação web, proteção CSRF, sessões de usuário, consulta de uso e troca de ticket em `/enter` |

### Pacotes do Cliente (`client/client/internal/`)

| Pacote | Responsabilidade |
| --- | --- |
| `config` | Configuração inicial do cliente e callbacks (`Ready`, `Notice`) |
| `form` | Diálogos nativos Linux (GTK3 / `zenity`) e Windows (`DLGTEMPLATE` / `MessageBoxW`) de conexão, status e alerta |
| `identity` | Detecção do usuário do sistema operacional e ingresso no domínio Active Directory (`NetGetJoinInformation`) |
| `instance` | Trava de instância única e sinalização de abertura (D-Bus `org.denali.Client` no Linux; mutex `Local\DenaliClient` + mensagem à janela no Windows) |
| `panel` | Preferências (`denali-client.json`), frases EN/PT, fallback web loopback e orquestração da bandeja/sessão |
| `register` | Cliente HTTP JSON para `/api/*` e verificação de disponibilidade do servidor (`Reachable`) |
| `run` | Registro, renovação periódica a cada 1 minuto, reautenticação em 401, consulta de retenções e logout no encerramento |
| `tray` | Integração na área de notificação (`StatusNotifierItem` + `dbusmenu` no Linux; `Shell_NotifyIconW` no Windows) |

## Ciclo de Polling e Encaminhamento

1. `spool.Follow` acompanha a fila virtual ativa configurada em `denali-settings.json`. Quando um administrador troca de fila no painel, `agent.Agent.Reset()` limpa os IDs rastreados e `desk.Board.Rename()` reinicia o estado retido.
2. A cada ciclo de `--interval` (padrão `1s`), `agent.Agent` lista os trabalhos da fila virtual:
   - Trabalhos ainda recebendo spooling (`JOB_STATUS_SPOOLING`, `0x00000008`) nunca são pausados nem encaminhados; aparecem em `desk.Board` como em recebimento até concluir o spool.
   - Trabalhos já concluídos são avaliados pelo `gate.Gate`.
   - Trabalhos pausados são reavaliados a cada novo ciclo, permitindo encaminhamento automático após sincronização do diretório, ajuste de cota, desbloqueio ou nova sessão de estação.
3. Trabalhos aprovados seguem pelo `forward.Forwarder`:
   - Quando o driver suporta movimentação nativa (`lpmove` no CUPS local), `Move` é executado diretamente.
   - Caso contrário, `Catalog.Send` copia os dados spool brutos (em blocos de `64 KiB` no Win32) para a impressora física e remove o trabalho da fila virtual.
   - Após o encaminhamento, o `Forwarder` opcionalmente arquiva o arquivo spool em `denali-archives/` e acrescenta uma linha ao `denali-prints.jsonl`.

## Ordem de Precedência da Política

Cada trabalho concluído passa por `gate.Gate.Allow(job)` em ordem estrita de prioridade:

| Etapa | Verificação | Origem | Motivo de Retenção |
| --- | --- | --- | --- |
| 1 | Bloqueio local de conta | `denali-blocks.json` | `blocked` |
| 2 | Cota hierárquica de páginas | `denali-quotas.json` + `denali-prints.jsonl` | `quota` |
| 3 | Sessão ativa da estação | `session.Store` (`user` + `machine`) | Continua para a próxima etapa |
| 4 | Snapshot sincronizado do diretório | `directory.Book` (`denali-accounts.json`) | `unsynced`, `missing` ou `disabled` |
| 5 | Consulta direta ao diretório | `directory.Directory.Enabled` (apenas se `Book` for nil) | Motivo vazio |

A resolução de cotas segue a precedência **Conta > Grupo > Todos** e soma as páginas registradas desde o início do período ativo (`day`, `week` ou `month` em UTC).

### Regras de Normalização

- **Contas de usuário (`account.Name`)**: remove espaços nas pontas, remove prefixo `DOMÍNIO\` após a última barra `\` e remove sufixo UPN `@domínio`; comparações ignoram maiúsculas/minúsculas.
- **Nomes de máquina (`session.Machine`)**: remove espaços nas pontas, remove barras `\` iniciais de nomes UNC e converte o identificador para minúsculas.

## Formatos de Armazenamento e Atomicidade

### Resolução de Diretórios

- **Windows**: arquivos de configuração, dados e logs ficam ao lado do executável `denali.exe`.
- **Linux**: configuração fica em `/etc/denali`; dados em execução e logs ficam em `/var/lib/denali`.
- **Sobrescrita por `--settings <caminho>`**: diretórios de configuração e de dados passam a usar `filepath.Dir(settingsPath)`.

### Permissões e Garantias

- Todos os diretórios gerenciados são criados com permissão `0700`.
- `denali-settings.json`, `denali-accounts.json`, `denali-blocks.json`, `denali-quotas.json` e `denali-client.json` (`<UserConfigDir>/denali/denali-client.json`) são gravados atomicamente em `<caminho>.tmp` com modo `0600` e renomeados para o destino final.
- `denali-prints.jsonl` é um registro append-only em JSON Lines aberto com modo `0600`.
- `denali-archives/` guarda arquivos spool retidos como `<jobID>-<unix>.bin` (`0600`); downloads rejeitam path traversal e aplicam limites de retenção (`keep_files` ou `keep_days`, padrão de 7 dias).
- `denali.log` abre em modo append (`0644`), ou os logs vão apenas para stderr quando `--log -` é informado.
- Senhas nunca são gravadas em log, exibidas no HTML administrativo ou salvas em `denali-client.json`.

## Isolamento de Listeners e API HTTP do Cliente

O servidor abre dois listeners HTTP independentes com handlers, credenciais e cookies separados:

- **Estação de Liberação + API do Cliente (`--listen`, padrão `127.0.0.1:8080`)**:
  - Rotas da Estação: `GET /`, `GET/POST /login`, `GET /usage`, `GET /enter`, `POST /release`, `POST /cancel`, `POST /logout`.
  - Rotas da API de Estações (apenas `POST`, limite de corpo JSON de `4096` bytes): `/api/domain`, `/api/login`, `/api/online`, `/api/logout`, `/api/usage`, `/api/held`, `/api/open`.
- **Administração (`--admin`, padrão `127.0.0.1:8081`)**:
  - Rotas administrativas: `GET /`, `GET/POST /login`, `POST /printers`, `GET/POST /directory`, `POST /directory/sync`, `GET/POST /users`, `POST /administrators`, `POST /sessions/end`, `POST /quota`, `GET /record`, `GET /record.csv`, `GET /record/file`, `GET/POST /access`, `POST /logout`.
  - Chamadas a `/api/*` na porta `--admin` retornam `404`.

### Ciclo de Vida da Sessão da Estação

1. Em uma estação ingressada no domínio (`identity.Joined()`), o `denali-client` envia `POST /api/domain` com `user` e `machine`.
2. Em uma estação fora do domínio, o `denali-client` consulta `Reachable(ctx, server)` (timeout `3s`, sem seguir redirecionamentos) antes de pedir senha e enviar `POST /api/login` uma única vez.
3. Requisições autenticadas incluem `X-Denali-Token` com TTL de `12h` em memória. `run.Run` renova a sessão a cada `1m` via `POST /api/online`, reautentica automaticamente em HTTP `401`, consulta `POST /api/held` e envia `POST /api/logout` (timeout `3s`) ao encerrar.
4. Ao selecionar **Abrir estação de liberação**, o cliente chama `POST /api/open`, que emite um ticket único de `90s` em `pass.Store` e abre `<estação>/enter?ticket=<id>` no navegador sem pedir senha novamente.

## Limites de Abstração de Plataforma

Código específico de sistema operacional permanece estritamente isolado em adaptadores selecionados por build tags do Go:

- **Servidor (`//go:build windows`, `!windows`)**: `paths`, `spool` (Win32 `EnumJobsW` vs CUPS `lpstat`), `printers` (Win32 `winspool.drv` vs CUPS `lp`/`lpadmin`), `cups` (executor apenas Linux), `service`, `console` e `cmd/denali/run_*.go`.
- **Cliente (`//go:build linux`, `windows`, `!linux && !windows`)**: `identity`, `instance`, `form`, `tray`, `panel/open_*.go` e `panel/console_*.go`.
- Avaliação de políticas, sincronização de diretório, contabilidade de cotas, persistência JSON/JSONL, APIs HTTP e catálogos de localização não possuem desvios por plataforma.
