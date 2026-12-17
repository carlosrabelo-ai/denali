# Denali

Retém documentos em um servidor de impressão escolar e encaminha os trabalhos autorizados para a impressora física.

> Português | [English](README.md)

## Destaques

- Monitora uma fila virtual compartilhada e pausa trabalhos recebidos até a conclusão do spooling
- Encaminha documentos aprovados para a impressora física no Windows Server e no Linux CUPS
- Sincroniza contas do Active Directory periodicamente e libera automaticamente estações ingressadas no domínio ou com sessão registrada
- Verifica a conectividade com o servidor antes de solicitar credenciais explícitas em estações fora do domínio
- Oferece uma Estação de Liberação web onde professores consultam, liberam ou cancelam trabalhos retidos e acompanham o uso
- Aplica bloqueios locais de contas e cotas hierárquicas de páginas por dia, semana ou mês
- Registra um histórico append-only de impressões com retenção opcional de arquivos spool, exportação CSV e downloads
- Disponibiliza interfaces web e aplicativo cliente na bandeja localizadas em inglês e português brasileiro

## Visão Geral

O Denali separa o servidor central de liberação de impressão (`denali`) do aplicativo cliente opcional na bandeja das estações (`denali-client`). Os professores imprimem em uma fila virtual compartilhada no servidor em vez de imprimir diretamente na impressora física. Ao avaliar cada documento, o servidor verifica contas bloqueadas, cotas de páginas (`conta > grupo > todos`), sessões ativas de estação, contas sincronizadas do Active Directory (`denali-accounts.json`) e consultas diretas ao diretório.

Quando a estação está fora do Active Directory, o cliente da bandeja valida as credenciais explícitas via LDAP uma única vez pela API de estações sem gravar senhas em disco, mantendo a sessão com renovações via `X-Denali-Token`. Quando um trabalho fica retido, o professor recebe o motivo traduzido em um aviso na tela ou abre diretamente a Estação de Liberação usando um ticket temporário de uso único. Todos os binários de servidor e cliente para Windows são compilados com Go 1.20.14 para compatibilidade com Windows Server 2008 R2 e Windows 7.

Para detalhes internos dos componentes e instruções passo a passo de implantação, consulte o [Guia de Arquitetura](docs/architecture-PT.md) e o [Guia de Implantação](docs/deployment-PT.md).

## Pré-requisitos

- **Go 1.20.14+** — necessário para compilar no Linux (`1.20+`) e realizar cross-compilation para Windows 6.1 (`Server 2008 R2` / `Windows 7`) via `GOTOOLCHAIN=go1.20.14`
- **Servidor de Impressão Windows** — uma impressora física instalada localmente e uma fila virtual compartilhada na porta `NUL:` (criada automaticamente ou pelo Gerenciamento de Impressão)
- **Linux CUPS** — `cupsd`, `lpstat`, `lp`, `lpmove` e `lpadmin` ao executar o servidor em Linux
- **Active Directory / LDAP** — URL LDAP acessível, DN base de busca e uma conta de serviço somente leitura para sincronização e validação de usuários
- **Cliente Desktop Linux** (opcional) — barramento de sessão D-Bus com Python 3 GTK3 (`PyGObject`) ou `zenity` para os diálogos da bandeja

## Instalação

### Compilar a partir do Código-fonte

```bash
git clone https://github.com/carlosrabelo/denali.git
cd denali
make test
make build
```

Também é possível compilar por plataforma alvo:

```bash
make build-linux     # Binários Linux server/bin/denali e client/bin/denali-client
make build-windows   # Binários Windows server/bin/denali.exe e client/bin/denali-client.exe
```

### Instalação no Windows Server

Copie `server/bin/denali.exe` para a pasta do serviço (por exemplo `C:\Program Files\Denali\denali.exe`), registre e inicie o Serviço do Windows:

```bat
sc create PrintControlAgent binPath= "\"C:\Program Files\Denali\denali.exe\" --service" start= auto DisplayName= "Denali Print Control"
sc start PrintControlAgent
```

No Windows, todos os arquivos de configuração, logs e histórico ficam na mesma pasta do executável `denali.exe`.

### Instalação no Linux Server

Compile o binário Linux e instale a unidade systemd de [server/deploy/denali.service](server/deploy/denali.service):

```bash
make build-linux
sudo install -m 0755 server/bin/denali /usr/local/bin/denali
sudo mkdir -p /etc/denali /var/lib/denali
sudo install -m 0644 server/deploy/denali.service /etc/systemd/system/denali.service
sudo systemctl daemon-reload
sudo systemctl enable --now denali
```

Um modelo inicial de configuração está disponível em [denali-settings.example.json](denali-settings.example.json).

### Arquivos de Dados

| Arquivo / Diretório | Finalidade | Permissão |
| --- | --- | --- |
| `denali-settings.json` | Impressoras, endereços de escuta, senhas, LDAP, idioma, formato de data e retenção | `0600` |
| `denali-accounts.json` | Cópia da última sincronização bem-sucedida com o diretório | `0600` |
| `denali-blocks.json` | Nomes de contas bloqueadas localmente | `0600` |
| `denali-quotas.json` | Regras de cota de páginas para todos, grupos e contas | `0600` |
| `denali-prints.jsonl` | Histórico append-only de impressões em JSON Lines | `0600` |
| `denali-archives/` | Arquivos spool retidos (`<jobID>-<unix>.bin`) | `0700` / `0600` |
| `denali.log` | Arquivo de log do servidor (ou `-` para stderr) | `0644` |
| `denali-client.json` | `server` e `user` lembrados pelo cliente (nunca senhas) | `0600` |

### Configuração Inicial

1. Abra a interface web administrativa na porta `:8081` (`http://<servidor>:8081`) e entre com usuário `owner` e senha inicial `denali`.
2. Altere imediatamente as senhas da administração e da estação de liberação na aba **Acesso**.
3. Selecione a impressora física real e crie ou selecione a fila virtual compartilhada na aba **Impressoras**.
4. Configure a URL LDAP, bind DN, senha e base de busca na aba **Diretório** e execute uma sincronização manual.

### Cliente nas Estações

Copie `client/bin/denali-client.exe` (Windows) ou `client/bin/denali-client` (Linux) para as estações dos professores. O `denali-client` não aceita flags públicas de linha de comando: coordena uma única instância por sessão de usuário, exibe um ícone na bandeja do sistema (`Denali`), autentica automaticamente contas Windows ingressadas no domínio, pede credenciais explícitas apenas após confirmar resposta do servidor fora do domínio e salva somente `server` e `user` em `<UserConfigDir>/denali/denali-client.json`.

## Uso

### Iniciar o Servidor

```bash
denali --listen 0.0.0.0:8080 --admin 0.0.0.0:8081
```

Sobrescreva o caminho de configuração ou o destino de log quando necessário:

```bash
denali --settings /etc/denali/denali-settings.json --log /var/lib/denali/denali.log --interval 1s
```

### Flags Públicas de CLI (`denali`)

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--listen` | `127.0.0.1:8080` | Endereço HTTP da Estação de Liberação e `/api/*` |
| `--admin` | `127.0.0.1:8081` | Endereço HTTP isolado da interface de Administração |
| `--settings` | Caminho da plataforma | Caminho para `denali-settings.json` (define diretórios de config e dados) |
| `--interval` | `1s` | Intervalo de consulta à fila virtual (`> 0`) |
| `--log` | Caminho da plataforma | Caminho do arquivo de log ou `-` apenas para stderr |
| `--service` | `false` | Executa sob o Service Control Manager do Windows |

### Exemplo de Log em Execução

```text
watching queue Denali
release station at http://0.0.0.0:8080
administration at http://0.0.0.0:8081
[HELD] JobID: 1042 | User: maria | Host: \\LAB-01 | Doc: exam.pdf | Reason: quota
[FORWARDED] JobID: 1043 | User: joao.souza | Host: \\SEC-14 | Doc: attendance.xlsx
```

### Isolamento de Listeners e Ordem de Política

- `--listen` atende apenas a **Estação de Liberação** (`/`, `/login`, `/usage`, `/enter`, `/release`, `/cancel`, `/logout`) e a **API de Estações** (`POST /api/domain`, `/api/login`, `/api/online`, `/api/logout`, `/api/usage`, `/api/held`, `/api/open`).
- `--admin` atende apenas a **Administração** (`/`, `/printers`, `/directory`, `/directory/sync`, `/users`, `/administrators`, `/sessions/end`, `/quota`, `/record`, `/record.csv`, `/record/file`, `/access`) com senha `owner` e cookies separados.
- Cada impressão concluída é avaliada em ordem estrita: **Conta bloqueada** → **Cota de páginas** → **Sessão ativa da estação** → **Conta sincronizada no diretório** → **Consulta direta ao diretório**.

## Estrutura do Projeto

```text
Makefile                       # Orquestrador raiz para builds Linux, Windows e testes
denali-settings.example.json   # Arquivo de exemplo de configuração do servidor
server/
  go.mod                       # Módulo Go do servidor (Go 1.20)
  Makefile                     # Alvos de build, teste, qualidade e instalação do servidor
  .make/                       # Scripts de build e teste Linux/Windows do servidor
  deploy/denali.service        # Unidade systemd
  server/cmd/denali/           # Ponto de entrada CLI e serviço Windows do servidor
  server/internal/             # Polling da fila, gate de política, UIs web, LDAP, cotas e logs
client/
  go.mod                       # Módulo Go do cliente (Go 1.20)
  Makefile                     # Alvos de build, teste, qualidade e instalação do cliente
  .make/                       # Scripts de build e teste Linux/Windows do cliente
  client/cmd/denali/           # Ponto de entrada da bandeja do cliente
  client/internal/             # Identidade, cliente da API, instância única, bandeja e diálogos
```

## Desenvolvimento

```bash
make build           # Compila servidor e cliente para Linux e Windows
make build-linux     # Compila binários Linux em server/bin e client/bin
make build-windows   # Realiza cross-compilation Windows (Go 1.20.14)
make test            # Executa todos os testes unitários Go do servidor e cliente
make quality         # Formata e executa go vet em ambos os componentes
make clean           # Remove artefatos de compilação
make run-server      # Executa o servidor Linux usando os diretórios locais em dev/
make run-client      # Executa o cliente Linux na bandeja
```

## Licença

Este projeto é licenciado sob a Licença MIT — veja [LICENSE](LICENSE) para detalhes.
