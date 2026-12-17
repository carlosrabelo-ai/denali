# Guia de Implantação e Operação do Denali

> Português | [English](deployment.md) · [Arquitetura](architecture-PT.md) · Voltar ao [README](../README-PT.md)

## Windows Server 2008 R2 e Windows 7

O Denali é compatível com Windows versão 6.1 (**Windows Server 2008 R2** no servidor e **Windows 7** ou superior nas estações dos professores) por meio de executáveis estáticos compilados com Go 1.20.14 (`CGO_ENABLED=0`).

### 1. Compilar os Binários Windows

Execute `winver` no host Windows de destino para confirmar a versão do sistema e gere ambos os executáveis a partir do código-fonte:

```bash
make build-windows
```

Esse comando gera `server/bin/denali.exe` e `client/bin/denali-client.exe`.

### 2. Configurar Filas Física e Virtual

1. Instale a impressora física localmente no **Gerenciamento de Impressão** do Windows com o driver oficial e porta própria, deixando-a **não compartilhada** para impedir envios diretos sem controle.
2. Abra a interface administrativa (`http://<servidor>:8081`) ou o Gerenciamento de Impressão para criar a fila virtual (por exemplo `Denali`) na porta `NUL:` marcada como **Compartilhada**.
3. Garanta que a fila virtual utilize o mesmo driver (ou um driver universal PCL 6 / PostScript compatível) da impressora física, pois o Denali encaminha os bytes spool em modo `RAW`.
4. Mantenha a fila virtual pausada no Gerenciamento de Impressão para que os trabalhos recebidos aguardem o Denali em vez de serem descartados imediatamente em `NUL:`.
5. Mapeie `\\<servidor>\<fila-virtual>` nos computadores das estações (manualmente ou via GPO).

### 3. Instalar e Executar o Serviço do Windows

Coloque `denali.exe` em uma pasta dedicada como `C:\Program Files\Denali\`. Todos os arquivos de configuração, logs e registros (`denali-settings.json`, `denali-accounts.json`, `denali-blocks.json`, `denali-quotas.json`, `denali-prints.jsonl`, `denali-archives/` e `denali.log`) ficam na mesma pasta de `denali.exe`.

```bat
sc create PrintControlAgent binPath= "\"C:\Program Files\Denali\denali.exe\" --service" start= auto DisplayName= "Denali Print Control"
sc start PrintControlAgent
sc query PrintControlAgent
```

Para parar ou remover o serviço depois:

```bat
sc stop PrintControlAgent
sc delete PrintControlAgent
```

Libere no firewall a porta `:8080` (`--listen`) para as sub-redes das estações e restrinja a porta `:8081` (`--admin`) aos hosts da equipe de TI.

### 4. Implantar `denali-client.exe` nas Estações dos Professores

Copie `client/bin/denali-client.exe` para os computadores dos professores e adicione um atalho na inicialização automática, se desejar.

- **PCs Windows no domínio**: o `denali-client.exe` detecta o ingresso no AD (`NetGetJoinInformation`), lê o usuário logado `DOMÍNIO\usuário` (`GetUserNameEx`) e registra a sessão via `POST /api/domain` sem pedir senha.
- **Notebooks fora do domínio / Wi-Fi**: o `denali-client.exe` verifica antes se o servidor responde e só então solicita usuário e senha do AD, enviando a senha uma única vez em `POST /api/login` e salvando apenas `server` e `user` em `%AppData%\denali\denali-client.json` (`0600`).

## Servidor Linux e Estações

### 1. Preparar Filas CUPS e Diretórios

Instale e configure a impressora física no CUPS (não compartilhada) e uma fila virtual compartilhada (`lpadmin`), permitindo que o `lpmove` mova trabalhos localmente quando ambas estiverem no mesmo servidor CUPS:

```bash
sudo mkdir -p /etc/denali /var/lib/denali
sudo chmod 0700 /etc/denali /var/lib/denali
sudo cp denali-settings.example.json /etc/denali/denali-settings.json
sudo chmod 0600 /etc/denali/denali-settings.json
```

Veja [denali-settings.example.json](../denali-settings.example.json) para o formato inicial de configuração.

### 2. Instalar o Binário e o Serviço Systemd

Compile os binários Linux e instale [denali.service](../server/deploy/denali.service):

```bash
make build-linux
sudo install -m 0755 server/bin/denali /usr/local/bin/denali
sudo install -m 0644 server/deploy/denali.service /etc/systemd/system/denali.service
sudo systemctl daemon-reload
sudo systemctl enable --now denali
```

Acompanhe os logs pelo systemd ou diretamente em `/var/lib/denali/denali.log`:

```bash
journalctl -u denali -f
```

### 3. Cliente Desktop Linux (`denali-client`)

Instale `client/bin/denali-client` em `/usr/local/bin/denali-client` (ou `~/.local/bin/`). A sessão gráfica requer:

- Barramento D-Bus de sessão ativo (para instância única `org.denali.Client` e bandeja `StatusNotifierItem`).
- Um host `StatusNotifierWatcher` (nativo no KDE Plasma/XFCE ou via extensão AppIndicator no GNOME).
- Python 3 com GTK3 (`python3-gi`) ou `zenity` para as janelas nativas de conexão, status e avisos.

Se não houver bandeja disponível, o `denali-client` abre diretamente o diálogo nativo.

## Active Directory, Cotas e Operação

### 1. Primeiro Acesso e Troca de Senhas

1. Acesse `http://<servidor>:8081` e entre com usuário `owner` e senha inicial `denali`.
2. Abra **Acesso**, defina senhas fortes e distintas para **Senha da estação** e **Senha da administração**, ajuste endereços de escuta, formato de data (`iso`, `dmy`, `mdy`), idioma (`en` ou `pt`), gravação de histórico e retenção de arquivos (`keep_files` / `keep_days`), e salve.
3. Abra **Impressoras**, selecione a fila virtual e a impressora física de destino, e salve.

### 2. Configurar Sincronização LDAP / Active Directory

Crie uma conta de serviço dedicada somente leitura no AD para pesquisar contas de usuário. Na aba **Diretório**:

1. Preencha **URL LDAP** (por exemplo `ldap://dc.escola.local:389` ou `ldaps://dc.escola.local:636`).
2. Informe **Base de busca** (por exemplo `DC=escola,DC=local`).
3. Preencha **Bind DN** e **Senha** (deixar a senha em branco em edições futuras preserva o valor já salvo).
4. Opcionalmente informe **Domínio UPN** (para normalizar usuários curtos em bind simples), **Grupo obrigatório** (DN) e **Intervalo de sincronização** (padrão de `15` minutos).
5. Salve e clique em **Sincronizar agora** para confirmar os selos **LDAP acessível** e **Sincronizado**.

Cada sincronização bem-sucedida atualiza `denali-accounts.json`; caso o controlador de domínio fique temporariamente indisponível, o Denali continua operando com base no último snapshot salvo.

### 3. Gerenciar Bloqueios, Administradores, Cotas e Registros

Na aba **Usuários**:

- Bloqueie ou desbloqueie contas localmente (`denali-blocks.json`).
- Adicione contas do AD como administradores (`Administrators` em `denali-settings.json`) para que a equipe gerencie o painel com suas próprias credenciais.
- Defina cotas hierárquicas de páginas (`Todos`, `Grupo`, `Conta` com janela `day`, `week` ou `month` em `denali-quotas.json`).
- Consulte ou encerre sessões ativas das estações (`/sessions/end`).

Na aba **Registros**, filtre o histórico por usuário e intervalo de datas, exporte `denali-prints.csv` ou baixe os arquivos spool arquivados quando a retenção estiver habilitada.

## Solução de Problemas

- **Selo do diretório indica `LDAP did not answer` ou `Sync failed`**: verifique conectividade TCP nas portas `389`/`636`, confira as credenciais do Bind DN e valide o certificado TLS ao usar `ldaps://`. Os dados de `denali-accounts.json` mantêm a liberação funcionando até a recuperação do AD.
- **Trabalhos permanecem retidos na fila virtual**: confira a etiqueta do motivo na Estação de Liberação ou em **Impressoras** no Admin (`blocked`, `quota`, `missing`, `disabled`, `unsynced`), valide o status da conta em **Usuários** ou verifique se a sessão da estação não expirou (`12h`).
- **Impressões no Windows saem corrompidas ou somem em `NUL:`**: confirme que o driver da fila virtual usa a mesma linguagem da impressora física (PCL 6 ou PostScript) e verifique se a fila virtual está pausada no Gerenciamento de Impressão.
- **Ícone da bandeja não aparece no Linux**: garanta que `DBUS_SESSION_BUS_ADDRESS` esteja definido e exista um `StatusNotifierWatcher` ativo no ambiente gráfico; verifique também `python3 -c "import gi"` ou `which zenity`.
