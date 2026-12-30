# 🎧 Rádio Som do Mato - Infraestrutura IRC

![Rádio Som do Mato](https://raw.githubusercontent.com/somdomato/somdomato/refs/heads/main/web/static/images/logo.svg "Rádio Som do Mato")

Infraestrutura de chat IRC completa usando Ergo, KiwiIRC e WebIRC Gateway.

| sistema | url | descrição |
| :--- | ---: | ---: |
| [Site](https://github.com/somdomato/somdomato) | [somdomato.com](https://somdomato.com) | Web Rádio Som do Mato |
| [Stream](https://github.com/somdomato/stream) | [radio.somdomato.com](https://radio.somdomato.com) | IceCast2 & LiquidSoap |
| [Chat](https://github.com/somdomato/chat) | [chat.somdomato.com](https://chat.somdomato.com) | Ergo IRC Server & Gamja IRC Web Client |
| [Mobile](https://github.com/somdomato/mobile) |  | Aplicativos iOS e Android da rádio |
| [Infra](https://github.com/somdomato/infra) |  | Imagens e contêineres do Podman e Ansible Playbooks para desenvolvimento local |

## Índice

- [Desenvolvimento Local (Podman)](#desenvolvimento-local-podman)
  - [Subir o ambiente](#subir-o-ambiente)
  - [Credenciais de teste](#credenciais-de-teste)
  - [Configurações Podman](#configurações-podman)
  - [Comandos Podman](#comandos-podman)
- [Arquitetura](#-arquitetura)
  - [Fluxo de Comunicação](#fluxo-de-comunicação)
  - [Componentes](#componentes)
  - [Resumo das Portas](#resumo-das-portas)
  - [Sistemas Operacionais Suportados](#sistemas-operacionais-suportados)
- [Configuração Detalhada dos Componentes](#-configuração-detalhada-dos-componentes)
  - [1. Ergo IRC Server](#1-ergo-irc-server)
  - [2. WebIRC Gateway](#2-webirc-gateway)
  - [3. Nginx](#3-nginx)
  - [4. KiwiIRC](#4-kiwiirc)
  - [Checklist de Configuração](#checklist-de-configuração)
  - [Ajustes de SELinux (Oracle Linux)](#ajustes-de-selinux-oracle-linux)
- [Instalação Rápida (Ansible)](#-instalação-rápida-ansible)
  - [1. Configurar Credenciais](#1-configurar-credenciais)
  - [2. Executar Ansible](#2-executar-ansible)
  - [3. Verificar Serviços](#3-verificar-serviços)
- [Pré-requisitos](#-pré-requisitos)
  - [No Servidor (VPS)](#no-servidor-vps)
  - [Na Máquina Local](#na-máquina-local)
- [Configuração do Cloudflare](#-configuração-do-cloudflare)
  - [Obter Credenciais (Modo Legacy)](#obter-credenciais-modo-legacy)
- [Configuração Avançada](#-configuração-avançada)
  - [Variáveis Globais](#variáveis-globais)
  - [SELinux (Oracle Linux / RHEL / Rocky)](#selinux-oracle-linux--rhel--rocky)
  - [Portas e Firewall](#portas-e-firewall)
- [Estrutura do Projeto](#-estrutura-do-projeto)
- [Comandos Úteis](#-comandos-úteis)
  - [Gerenciar Vault](#gerenciar-vault)
  - [Rodar comandos ansible-playbook manualmente (syntax-check, lint, --tags, etc)](#rodar-comandos-ansible-playbook-manualmente-syntax-check-lint---tags-etc)
  - [Gerenciar Serviços](#gerenciar-serviços)
  - [Sincronizar Alterações](#sincronizar-alterações)
- [Troubleshooting](#-troubleshooting)
  - [Erro: "Arquivo de senha do vault não encontrado"](#erro-arquivo-de-senha-do-vault-não-encontrado)
  - [Erro: Credenciais do Cloudflare Inválidas](#erro-credenciais-do-cloudflare-inválidas)
  - [Erro: Certificados SSL não criados](#erro-certificados-ssl-não-criados)
  - [Erro: Nginx não inicia](#erro-nginx-não-inicia)
  - [Erro: SELinux bloqueando conexões](#erro-selinux-bloqueando-conexões)
  - [Debug Modo Verbose](#debug-modo-verbose)
- [Temas do KiwiIRC, Gamja e The Lounge](#-temas-do-kiwiirc-gamja-e-the-lounge)
  - [Onde está cada coisa](#onde-está-cada-coisa)
  - [Como descobrir os nomes de classe certos para estilizar](#como-descobrir-os-nomes-de-classe-certos-para-estilizar)
  - [Editar e testar localmente (rebuild)](#editar-e-testar-localmente-rebuild)
  - [Publicar em produção](#publicar-em-produção)
  - [Reversão de alterações nos botões do header (Configurações / Informações)](#reversão-de-alterações-nos-botões-do-header-configurações--informações)
- [Atualizações](#-atualizações)
  - [Atualizar KiwiIRC](#atualizar-kiwiirc)
  - [Atualizar Ergo](#atualizar-ergo)
  - [Atualizar Configurações](#atualizar-configurações)
- [Logs e Monitoramento](#-logs-e-monitoramento)
- [Segurança](#-segurança)
  - [Firewall](#firewall)
  - [SELinux](#selinux)
  - [Certificados](#certificados)
  - [Backup](#backup)
- [Comandos do IRC (guia rápido)](#-comandos-do-irc-guia-rápido)
- [Soju IRC Bouncer + Senpai](#-soju-irc-bouncer--senpai)
  - [Arquitetura](#arquitetura)
  - [Configuração do soju](#configuração-do-soju)
  - [Gerenciar usuários (sojuctl)](#gerenciar-usuários-sojuctl)
  - [Configuração do senpai](#configuração-do-senpai)
  - [Adicionar redes IRC (via BouncerServ)](#adicionar-redes-irc-via-bouncerserv)
  - [Autojoin de canais](#autojoin-de-canais)
  - [Autenticação SASL nas redes upstream](#autenticação-sasl-nas-redes-upstream)
  - [Navegação no senpai](#navegação-no-senpai)
  - [Comandos úteis no senpai](#comandos-úteis-no-senpai)
  - [Checklist soju + senpai](#checklist-soju--senpai)
- [Ponte IRC <-> Telegram (Matterbridge)](#-ponte-irc---telegram-matterbridge)
- [Bot da Rádio (RadioBot)](#-bot-da-rádio-radiobot)
- [Contas do site](#-contas-do-site)
- [Gerenciar Histórico do Ergo (HistServ)](#-gerenciar-histórico-do-ergo-histserv)
  - [Comandos do HistServ que exigem oper](#comandos-do-histserv-que-exigem-oper)
  - [Apagar mensagens já gravadas](#apagar-mensagens-já-gravadas)
  - [Desativar histórico de um canal específico](#desativar-histórico-de-um-canal-específico)
  - [Desativar histórico para toda a rede](#desativar-histórico-para-toda-a-rede)
  - [Referência rápida do HistServ](#referência-rápida-do-histserv)
- [Conferência (Jitsi Meet self-hosted)](#-conferência-jitsi-meet-self-hosted)
  - [Subir o Jitsi localmente (opcional)](#subir-o-jitsi-localmente-opcional)
  - [Checklist de produção](#checklist-de-produção)
  - [Ajustar o tamanho da área de vídeo](#ajustar-o-tamanho-da-área-de-vídeo)
  - [Moderação (mutar/expulsar participantes)](#moderação-mutarexpulsar-participantes)
  - [Nota de segurança](#nota-de-segurança)
- [Contribuindo](#-contribuindo)
- [Licença](#-licença)
- [Links Úteis](#-links-úteis)

## Desenvolvimento Local (Podman)

Espelha o ambiente de produção (Oracle Linux 9 arm64) rodando em qualquer arquitetura (amd64/arm64).

### Subir o ambiente

Um único comando (idempotente — funciona tanto na primeira vez quanto para
atualizar depois de um `git pull`):

```bash
# Na pasta chat/
make deploy
```

Isso cria `podman/.env` (se não existir), builda as imagens e sobe tudo em
background. Equivale a rodar manualmente:

```bash
podman compose -f podman/compose.yml up -d --build
```

| Porta | Serviço |
|-------|---------|
| `9080` | KiwiIRC – `http://localhost:9080` |
| `9081` | Gamja – `http://localhost:9081` |
| `6667` | IRC plaintext (para clientes IRC diretos) |
| `9083` | Jitsi Meet – `http://localhost:9083` (opcional, ver [seção de conferência](#-conferência-jitsi-meet-self-hosted)) |

### Credenciais de teste

| Serviço | Credencial |
|---------|-----------|
| IRC oper | `/oper admin hackme` |

### Configurações Podman

| Arquivo | Função |
|---------|--------|
| `podman/ircd.podman.yaml` | Ergo sem TLS, WebSocket em `:8067` (KiwiIRC) e `:8097` (Gamja) |
| `podman/webircgateway.podman.conf` | Upstream aponta para `ergo:8067` (DNS da rede do Podman) |
| `podman/nginx.conf` | Porta 80 → KiwiIRC, porta 8080 → Gamja |
| `podman/kiwiirc.client.json` | Usa `/webirc` relativo (funciona com qualquer porta) |
| `podman/gamja.config.json` | `ws://localhost:9081/webirc` |

Diferenças do Podman vs produção:

| Aspecto | Podman | Produção |
|---------|--------|----------|
| TLS | Sem TLS (plaintext) | Let's Encrypt via Cloudflare |
| Ergo porta 6697 | Não exposta | IRC com TLS |
| WebIRC Gateway bind | `0.0.0.0:7778` | `127.0.0.1:7778` |
| SELinux | Não aplicável | Configurado pelo Ansible |

### Comandos Podman

```bash
# Logs de todos os serviços
podman compose -f podman/compose.yml logs -f

# Logs de um serviço específico
podman compose -f podman/compose.yml logs -f ergo

# Reiniciar serviço
podman compose -f podman/compose.yml restart ergo

# Parar tudo
podman compose -f podman/compose.yml down

# Apagar dados do Ergo (banco IRC) e recomeçar do zero
podman compose -f podman/compose.yml down -v
```

> **Ponte IRC ↔ Telegram (opcional):** não sobe com os comandos acima. Veja a
> seção [💬 Ponte IRC <-> Telegram (Matterbridge)](#-ponte-irc---telegram-matterbridge).
>
> **Bot da rádio (opcional):** também não sobe com os comandos acima — use
> `make up-radiobot`. Veja [🤖 Bot da Rádio (RadioBot)](#-bot-da-rádio-radiobot).

---

## 🎯 Arquitetura

### Fluxo de Comunicação

```
Usuário (Navegador) → NGINX (443/SSL) → WebIRC Gateway (8088) → Ergo IRC (6697)
                       ↓
                  KiwiIRC (arquivos estáticos)
```

### Componentes

- **Ergo IRC Server**: Servidor IRC moderno em `/usr/share/ergo`
  - Portas: 6667 (IRC), 6697 (IRC+SSL), 8067 (WebSocket)
  - Certificados SSL do Let's Encrypt
  
- **KiwiIRC Client**: Cliente web em `/usr/share/kiwiirc` (baixado do GitHub)
  - Servido como arquivos estáticos pelo Nginx
  - Interface web para conectar ao IRC
  
- **WebIRC Gateway**: Gateway para websockets em `/opt/webircgateway`
  - Porta: 8088 (localhost apenas)
  - Converte WebSocket (navegador) para protocolo IRC
  - Ponte entre KiwiIRC e Ergo
  
- **Nginx**: Proxy reverso com SSL (Let's Encrypt via Cloudflare DNS)
  - Serve arquivos estáticos do KiwiIRC
  - Faz proxy para WebIRC Gateway
  - Gerencia certificados SSL

### Resumo das Portas

| Serviço | Porta | Onde Escuta | Firewall | Descrição |
|---------|-------|-------------|----------|-----------|
| Ergo IRC | 6667 | 0.0.0.0 (público) | ✅ Abrir (opcional) | IRC sem SSL |
| Ergo IRC | 6697 | 0.0.0.0 (público) | ✅ Abrir | IRC com SSL/TLS |
| Ergo WebSocket | 8067 | 127.0.0.1 (local) | ❌ Não abrir | Acessado só pelo Nginx |
| WebIRC Gateway | 8088 | 127.0.0.1 (local) | ❌ Não abrir | Proxy WebSocket |
| Nginx HTTP | 80 | 0.0.0.0 (público) | ✅ Já aberto | Redireciona para HTTPS |
| Nginx HTTPS | 443 | 0.0.0.0 (público) | ✅ Já aberto | SSL/TLS |

### Sistemas Operacionais Suportados

- ✅ **Oracle Linux 9** (recomendado)
- ✅ Rocky Linux 8/9
- ✅ Debian 11/12
- ✅ Ubuntu 20.04/22.04/24.04

## 📚 Configuração Detalhada dos Componentes

### 1. Ergo IRC Server

**Localização:** `/usr/share/ergo/ircd.yaml`

**Configuração de Portas:**

```yaml
server:
    listeners:
        # IRC sem SSL (opcional - pode remover se não precisar)
        ":6667": {}
        
        # IRC com SSL/TLS (principal)
        ":6697":
            tls:
                cert: /usr/share/ergo/fullchain.pem
                key: /usr/share/ergo/privkey.pem
        
        # WebSocket (para clientes web)
        "127.0.0.1:8067":
            websocket: true
```

**Dicas:**
- Pode desabilitar a porta 6667 se quiser apenas conexões SSL
- A porta 8067 (WebSocket) só atende o Nginx, em loopback
- `make deploy-ergo` envia o `ircd.yaml` e recarrega o Ergo sem derrubar o chat
- Certificados são copiados automaticamente pelo playbook

### 2. WebIRC Gateway

**Localização:** `/etc/webircgateway/config.conf`

**Configuração:**

```ini
# Servidor WebSocket (local apenas)
[server.1]
bind = "127.0.0.1"
port = 8088

# Conectar ao Ergo IRC
[upstream.1]
hostname = "127.0.0.1"
port = 6697
tls = true
timeout = 5
throttle = 2

# Nome do gateway
gateway_name = "webircgateway"

# Cliente
[clients]
username = "%i"
realname = "Rádio Som do Mato"
```

**Explicação:**
- `bind = "127.0.0.1"` - escuta APENAS localmente (Nginx faz proxy)
- `port = 8088` - porta do WebSocket
- `hostname = "127.0.0.1", port = 6697, tls = true` - conecta ao Ergo via SSL

### 3. Nginx

**Localização:** `/etc/nginx/sites.d/52-chat.somdomato.com.conf`

**Configuração:**

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name chat.somdomato.com;
    
    # Redirecionar HTTP para HTTPS
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name chat.somdomato.com;

    # Certificados SSL
    ssl_certificate /etc/letsencrypt/live/chat.somdomato.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/chat.somdomato.com/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    # Servir KiwiIRC (arquivos estáticos)
    location / {
        root /usr/share/kiwiirc;
        try_files $uri $uri/ /index.html;
    }

    # Proxy para WebIRC Gateway (WebSocket)
    location /webirc {
        proxy_pass http://127.0.0.1:8067;
        proxy_http_version 1.1;
        
        # Essencial para WebSocket
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        
        # Headers
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        
        # Timeouts para conexões IRC
        proxy_read_timeout 600s;
        proxy_send_timeout 600s;
    }

    location /webirc/kiwiirc {
        proxy_pass http://127.0.0.1:8067/webirc/kiwiirc;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 600s;
        proxy_send_timeout 600s;
    }
}
```

### 4. KiwiIRC

**Localização:** `/usr/share/kiwiirc/static/config.json`

**Configuração:**

```json
{
    "windowTitle": "Rádio Som do Mato - Chat",
    "startupScreen": "welcome",
    "kiwiServer": "/webirc/kiwiirc/",
    "restricted": false,
    "theme": "Default",
    "themes": [
        { "name": "Default", "url": "static/themes/default" },
        { "name": "Dark", "url": "static/themes/dark" }
    ],
    "startupOptions": {
        "server": "irc.somdomato.com",
        "port": 6697,
        "tls": true,
        "channel": "#somdomato",
        "nick": "visitante?"
    }
}
```

**Explicação:**
- `kiwiServer: "/webirc/kiwiirc/"` - aponta para o proxy do Nginx
- `startupOptions` - configurações padrão ao abrir o cliente
- `startupOptions.autoConnect: true` - conecta direto com o nick aleatório (`{sdm_?}`) e entra em `#somdomato`, sem passar pela tela de boas-vindas (mesmo comportamento do `autoconnect` do Gamja)

### Checklist de Configuração

Após executar o playbook, verifique:

```bash
# 1. Verificar se portas estão escutando
sudo ss -tlnp | grep -E '(443|6667|6697|8067|8088)'

# 2. Verificar serviços
sudo systemctl status somdomato-ergo
sudo systemctl status somdomato-webircgateway
sudo systemctl status nginx

# 3. Testar WebIRC Gateway localmente
curl http://127.0.0.1:8088/

# 4. Testar via Nginx
curl -I https://chat.somdomato.com

# 5. Verificar logs se houver problemas
sudo journalctl -u somdomato-ergo -n 50
sudo journalctl -u somdomato-webircgateway -n 50
sudo journalctl -u nginx -n 50

# 6. Testar no navegador
# Abra: https://chat.somdomato.com
```

### Ajustes de SELinux (Oracle Linux)

```bash
# 1. Contexto dos diretórios
sudo restorecon -Rv /usr/share/ergo
sudo restorecon -Rv /usr/share/kiwiirc
sudo restorecon -Rv /opt/webircgateway

# 2. Permitir conexões de rede do Nginx
sudo setsebool -P httpd_can_network_connect 1
sudo setsebool -P httpd_can_network_relay 1

# 3. Verificar se há bloqueios
sudo ausearch -m avc -ts recent
```

## 🚀 Instalação Rápida (Ansible)

### 1. Configurar Credenciais

```bash
# Configurar vault (primeira vez)
./scripts/vault.sh setup

# Editar credenciais do Cloudflare
./scripts/vault.sh edit
```

Configure no vault:
```yaml
# Email e API Key do Cloudflare (modo legacy)
cloudflare_email: "seu_email@dominio.com"
cloudflare_api_key: "sua_global_api_key_aqui"
```

### 2. Executar Ansible

```bash
# Instalação completa automatizada
./scripts/ansible.sh
```

### 3. Verificar Serviços

```bash
# No servidor
sudo systemctl status somdomato-ergo
sudo systemctl status somdomato-webircgateway
sudo systemctl status nginx
```

## 📋 Pré-requisitos

### No Servidor (VPS)

- Oracle Linux 9, Rocky Linux 8/9, Debian 11+ ou Ubuntu 20.04+
- Acesso SSH com privilégios sudo/root
- Portas abertas: 80, 443, 6667, 6697, 8088
- DNS configurado apontando para o servidor

### Na Máquina Local

- Ansible 2.9+
- Python 3.6+
- SSH configurado para acesso ao servidor

## 🔐 Configuração do Cloudflare

### Obter Credenciais (Modo Legacy)

1. Acesse [Cloudflare Dashboard](https://dash.cloudflare.com/)
1. Acesse [Cloudflare Dashboard](https://dash.cloudflare.com/)
2. Vá em **My Profile** → **API Tokens**
3. Na seção **API Keys**, clique em **View** na **Global API Key**
4. Confirme sua senha e copie a API Key
5. Use seu email de login do Cloudflare + a Global API Key no vault

## ⚙️ Configuração Avançada

### Variáveis Globais

Edite [ansible/group_vars/all.yml](ansible/group_vars/all.yml):

```yaml
# Domínios
domains:
  irc: "irc.somdomato.com"
  chat: "chat.somdomato.com"

# Email para Let's Encrypt
letsencrypt_email: "seu_email@dominio.com"

# Diretórios das aplicações
app_dirs:
  ergo: "/usr/share/ergo"
  kiwiirc: "/usr/share/kiwiirc"
  webircgateway: "/opt/webircgateway"

# Configurações SSH
ansible_port: 2200
ansible_user: root
```

### SELinux (Oracle Linux / RHEL / Rocky)

O playbook configura automaticamente o SELinux para permitir:
- ✅ Nginx conectar em portas não-padrão
- ✅ Acesso aos diretórios das aplicações
- ✅ Contextos corretos para executáveis

Para verificar o SELinux:
```bash
# Verificar status
sudo getenforce

# Ver contextos
sudo ls -laZ /usr/share/ergo
sudo ls -laZ /opt/webircgateway

# Logs do SELinux
sudo ausearch -m avc -ts recent
```

### Portas e Firewall

Certifique-se de que as portas estejam abertas:

```bash
# Oracle Linux / RHEL / Rocky
sudo firewall-cmd --permanent --add-service=http
sudo firewall-cmd --permanent --add-service=https
sudo firewall-cmd --permanent --add-port=6667/tcp
sudo firewall-cmd --permanent --add-port=6697/tcp
sudo firewall-cmd --permanent --add-port=8088/tcp
sudo firewall-cmd --reload

# Debian / Ubuntu
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 6667/tcp
sudo ufw allow 6697/tcp
sudo ufw allow 8088/tcp
```

## 📁 Estrutura do Projeto

```
ansible/
├── ansible.cfg                    # Configurações do Ansible
├── playbook.yml                   # Playbook principal
├── group_vars/
│   ├── all.yml                    # Variáveis globais
│   └── vault.yml                  # Credenciais criptografadas
├── etc/
│   ├── nginx/sites.d/             # Configurações do Nginx
│   │   ├── 12-irc.somdomato.com.conf
│   │   └── 52-chat.somdomato.com.conf
│   ├── systemd/system/            # Serviços systemd
│   │   ├── somdomato-ergo.service
│   │   ├── somdomato-webircgateway.service
│   │   ├── somdomato-matterbridge.service   # ponte IRC <-> Telegram
│   │   └── somdomato-radiobot.service       # bot da rádio no IRC
│   ├── kiwiirc/                   # Configurações do KiwiIRC
│   ├── matterbridge/              # Template da config da ponte Telegram
│   ├── radiobot/                  # Template do .env do bot da rádio
│   └── letsencrypt/               # Hooks do Let's Encrypt
└── usr/share/
    ├── ergo/                      # Arquivos do Ergo IRC
    └── kiwiirc/                   # Temas customizados do KiwiIRC

scripts/
├── ansible.sh                     # Script principal
├── vault.sh                       # Gerenciador do vault
├── sync.sh                        # Sincronizar arquivos
└── legacy/                        # Scripts antigos (depreciados)

working/                           # Backup do que está rodando na VPS
├── etc/
├── opt/
└── var/

docs/
├── TELEGRAM_BRIDGE.md             # Ponte IRC <-> Telegram (Matterbridge) — guia completo
├── RADIOBOT.md                    # Bot da rádio no IRC — guia completo
├── CHANGELOG.md                   # Histórico de mudanças da infraestrutura
└── MIGRATION.md                   # Guia de migração para Oracle Linux 9
```

## 🔧 Comandos Úteis

### Gerenciar Vault

```bash
./scripts/vault.sh edit      # Editar credenciais
./scripts/vault.sh view      # Visualizar
./scripts/vault.sh setup     # Configuração inicial
./scripts/vault.sh rekey     # Alterar senha
```

### Rodar comandos `ansible-playbook` manualmente (syntax-check, lint, --tags, etc)

O `playbook.yml` carrega `group_vars/vault.yml`, que é **criptografado** (Ansible Vault). Qualquer comando `ansible-playbook` — incluindo `--syntax-check`, `ansible-lint` ou execuções parciais com `--tags` — precisa receber a senha do vault, senão falha com:

```
[ERROR]: Invalid vars_files file '.../group_vars/vault.yml': Attempting to decrypt but no vault secrets found.
```

`ansible/ansible.cfg` já define `vault_password_file = .vault_pass`, então basta rodar **de dentro da pasta `ansible/`** e a senha é lida automaticamente:

```bash
cd ansible
ansible-playbook playbook.yml --syntax-check
```

O caminho em `ansible.cfg` é relativo a essa pasta, e o Ansible só carrega esse arquivo automaticamente quando ele está no diretório atual. Rodando a partir da raiz do repo (ex.: `ansible-playbook ansible/playbook.yml`), aponte explicitamente para o config ou para o arquivo de senha:

```bash
ANSIBLE_CONFIG=ansible/ansible.cfg ansible-playbook ansible/playbook.yml --syntax-check
# ou
ansible-playbook ansible/playbook.yml --syntax-check --vault-password-file=ansible/.vault_pass
```

Não existe `ansible/.vault_pass`? Rode `./scripts/vault.sh setup` primeiro (veja "Erro: Arquivo de senha do vault não encontrado" no Troubleshooting).

### Gerenciar Serviços

```bash
# No servidor VPS
sudo systemctl status somdomato-ergo
sudo systemctl status somdomato-webircgateway
sudo systemctl status somdomato-matterbridge    # ponte Telegram (se configurada)
sudo systemctl status somdomato-radiobot        # bot da rádio (se configurado)
sudo systemctl status nginx

# Reiniciar serviços
sudo systemctl restart somdomato-ergo
sudo systemctl restart somdomato-webircgateway
sudo systemctl restart somdomato-matterbridge
sudo systemctl restart nginx

# Ver logs em tempo real
sudo journalctl -u somdomato-ergo -f
sudo journalctl -u somdomato-webircgateway -f
sudo journalctl -u somdomato-matterbridge -f
sudo journalctl -u nginx -f
```

### Sincronizar Alterações

```bash
# Sincronizar arquivos locais com o servidor
./scripts/sync.sh

# Executar apenas partes específicas do playbook
cd ansible
ansible-playbook playbook.yml -i ananke, --vault-password-file=.vault_pass --tags nginx
```

## 🐛 Troubleshooting

### Erro: "Arquivo de senha do vault não encontrado"

```bash
./scripts/vault.sh setup
```

### Erro: Credenciais do Cloudflare Inválidas

```bash
# 1. Verificar credenciais
./scripts/vault.sh view

# 2. Editar e corrigir
./scripts/vault.sh edit

# 3. Testar conexão (no servidor)
curl -X GET "https://api.cloudflare.com/client/v4/user" \
  -H "X-Auth-Email: seu_email@dominio.com" \
  -H "X-Auth-Key: sua_api_key"
```

### Erro: Certificados SSL não criados

Verifique se:
- ✅ Credenciais do Cloudflare estão corretas
- ✅ DNS está configurado corretamente
- ✅ Domínios estão gerenciados pelo Cloudflare

```bash
# No servidor
sudo tail -f /var/log/letsencrypt/letsencrypt.log
sudo certbot certificates
```

### Erro: Nginx não inicia

```bash
# Testar configuração
sudo nginx -t

# Ver logs
sudo journalctl -u nginx -n 50

# Verificar portas em uso
sudo ss -tlnp | grep -E ':(80|443|6667|6697|8067|8088)'
```

### Erro: SELinux bloqueando conexões

```bash
# Ver alertas do SELinux
sudo ausearch -m avc -ts recent

# Permitir temporariamente (para debug)
sudo setenforce 0

# Aplicar contextos novamente
sudo restorecon -Rv /usr/share/ergo
sudo restorecon -Rv /opt/webircgateway

# Habilitar SELinux novamente
sudo setenforce 1
```

### Debug Modo Verbose

```bash
cd ansible
ansible-playbook playbook.yml -i ananke, --vault-password-file=.vault_pass -vvv
```

## 🎨 Temas do KiwiIRC, Gamja e The Lounge

Guia completo para editar a aparência visual do chat, testar localmente e publicar em produção.

### Onde está cada coisa

| O quê | Onde | Observação |
|---|---|---|
| Temas do KiwiIRC | `ansible/usr/share/kiwiirc/static/themes/<nome>/theme.css` | Cada tema importa `../common/base.css` e sobrescreve variáveis/seletores |
| Estilos base (compartilhados por todos os temas) | `ansible/usr/share/kiwiirc/static/themes/common/base.css` | Editado raramente; afeta todos os temas |
| Tema ativo / lista de temas disponíveis | `ansible/etc/kiwiirc/client.json` (chave `theme` e `themes`) | Em produção. No Podman local, ver `podman/kiwiirc.client.json` |
| Idioma / joins, quits e trocas de nick ocultos no KiwiIRC | `client.json` (`language: "pt-br"`, `buffers.show_joinparts` e `buffers.show_nick_changes: false`), traduções em `ansible/usr/share/kiwiirc/static/locales/pt-br.json` e plugin `ansible/usr/share/kiwiirc/static/plugins/plugin-sdm.js` | O plugin descarta os "x joined the channel" / "x quit (...)" / "x changed nick to y" que o Ergo manda como PRIVMSG do `HistServ` no replay de histórico, e traduz o separador de data |
| Imagens usadas pelos temas (ex. `wood.jpg`, `favicon.png`) | `ansible/usr/share/kiwiirc/static/img/` | Referenciadas nos `theme.css` com caminho relativo `../../img/...` |
| Código-fonte completo do Gamja | `ansible/usr/share/gamja/` | Vendorizado por completo (não é só CSS) — `style.css` na raiz controla o visual |
| Config do Gamja | `ansible/usr/share/gamja/config.json` (prod) / `podman/gamja.config.json` (Podman) | |
| Tema do The Lounge ("Som do Mato") | `ansible/etc/thelounge/theme-somdomato/` (`theme.css`, `autoconnect.js`) | Pacote local instalado em `packages/node_modules/` do `THELOUNGE_HOME` (playbook / `podman/Containerfile.thelounge`) e ativado por `theme:` no `config.js` |
| Injeção do `autoconnect.js` | `ansible/etc/nginx/sites.d/15-lounge.somdomato.com.conf` / `podman/nginx.conf` (`location = /`, `sub_filter`) | Pula a tela "Connect" do modo público |

O Gamja e o The Lounge seguem a paleta do site (`web/css/input.css` do repositório `somdomato`): superfícies `#0b0d12`/`#16181d`, verde `#139948`/`#4cb86a`/`#83d494`, texto `#e5e5e5`/`#a1a1a1` e fonte Nunito — e ficam **sempre escuros**, porque aparecem num iframe dentro do card escuro da home. O site embute os dois **sem o canal na URL** (o `#somdomato` vem do `autojoin` / `defaults.join`): com `?channels=` o Gamja abre o diálogo "Entrar em canal", e com `?join=` o The Lounge mostra a tela "Connect". No The Lounge, o modo público sempre abre esse formulário, então o `autoconnect.js` do tema o envia sozinho (escondendo-o com "Conectando ao #somdomato…"); se nenhuma rede aparecer em 15s, o formulário volta.

Nos dois clientes a **barra lateral esquerda começa fechada**. No Gamja é só CSS (`style.css`): a lista de conversas fica recolhida em qualquer largura e o puxador abre/fecha. No The Lounge o `autoconnect.js` fecha a barra pelo botão ☰ na primeira abertura no desktop, só se o usuário nunca escolheu (`thelounge.state.sidebar` no localStorage); depois a escolha dele é mantida.

**iOS sem zoom:** os três clientes forçam `font-size: 16px` nos campos editáveis só no iOS (`@supports (-webkit-touch-callout: none)`), porque o Safari amplia a página — e, no iframe, o site inteiro — ao focar um campo com fonte menor. Não use `maximum-scale=1`/`user-scalable=no` no viewport: bloqueia o zoom de pinça (acessibilidade). O playbook recompila o Gamja sempre que o código em `usr/share/gamja/` muda (`gamja_source_changed`); antes, mudanças no `style.css` só chegavam com `refresh_apps=true`.

O **KiwiIRC** é distribuído como build pronto (baixado em `.zip` direto do GitHub pelo playbook/Containerfile) — por isso só os arquivos em `static/themes/` e `static/img/` são editáveis aqui; o restante (`static/js`, `static/css/app.*.css`) vem do release oficial. Já o **Gamja** está vendorizado como código-fonte completo e precisa ser compilado (`npm run build`, via Parcel) a cada alteração.

**Gamja em pt_BR:** o upstream não tem i18n, então a interface foi traduzida direto no código vendorizado (`components/*.js`, `commands.js`, `keybindings.js`, `lib/client.js`, `index.html`, `manifest.json`). Os nomes de privilégio exibidos (dono, operador, voz…) vêm de `STD_MEMBERSHIP_LABELS` em `lib/irc.js`; o `STD_MEMBERSHIP_NAMES` original ficou em inglês porque também é usado como classe CSS (`.membership.owner` etc.). Ao atualizar o Gamja a partir do upstream, essas strings precisam ser traduzidas de novo. Textos que vêm do servidor (MOTD, erros do Ergo) continuam no idioma do servidor.

### Como descobrir os nomes de classe certos para estilizar

Os temas do KiwiIRC sobrescrevem classes CSS de componentes Vue já compilados (não há acesso aos `.vue` originais aqui, só ao bundle minificado em `static/js/app.*.js`). Para confirmar a estrutura real do HTML antes de escrever uma regra nova:

```bash
# Procura nomes de classe relacionados a um termo (ex.: "header", "sidebar")
grep -o "kiwi-[a-zA-Z-]*header[a-zA-Z-]*" ansible/usr/share/kiwiirc/static/js/app.*.js | sort -u

# Mostra o trecho do template Vue renderizado em volta de uma classe específica
grep -o ".\{80\}kiwi-header-option-nicklist.\{120\}" ansible/usr/share/kiwiirc/static/js/app.*.js
```

Ou, mais simples: abra o DevTools do navegador (F12 → Elements) na instância local e inspecione o elemento diretamente.

### Editar e testar localmente (rebuild)

```bash
# 1. Edite os arquivos desejados, por exemplo:
#    ansible/usr/share/kiwiirc/static/themes/sdm-dark/theme.css
#    ansible/usr/share/gamja/style.css

# 2. Suba (ou reconstrua) a stack local — isso reempacota o tema do KiwiIRC
#    e recompila o Gamja (stage "gamja-builder" no podman/Containerfile.nginx)
podman compose -f podman/compose.yml up -d --build nginx

#    O tema do The Lounge vai na imagem dele:
podman compose -f podman/compose.yml up -d --build thelounge

# 3. Acesse no navegador
#    KiwiIRC    → http://localhost:9080
#    Gamja      → http://localhost:9081
#    The Lounge → http://localhost:9082
```

> Dica: o nginx local serve `static/themes/` com `Cache-Control: no-store` (ver `podman/nginx.conf`), então um simples reload da página já reflete mudanças de CSS — só é necessário `--build` quando o **Gamja** for alterado (precisa recompilar) ou quando o container ainda não existe.

### Publicar em produção

| Cenário | Comando | O que faz |
|---|---|---|
| Só mudei CSS/tema do KiwiIRC ou arquivos de config | `./scripts/sync.sh` | `rsync` direto dos diretórios `kiwiirc/`, `gamja/` etc. para a VPS e reinicia os serviços. Mais rápido, não recompila nada. |
| Mudei código-fonte do Gamja (componentes `.js`, `style.css`) | `./scripts/ansible.sh` (playbook completo) | Reexecuta a task "Executar build do Gamja (parcel)" do `ansible/playbook.yml`, ou seja, roda `npm run build` no servidor antes de publicar |

Depois de publicar, confira em produção:

```bash
sudo systemctl status somdomato-kiwiirc nginx
curl -I https://chat.somdomato.com
```

### Reversão de alterações nos botões do header (Configurações / Informações)

Os botões de **Configurações** (engrenagem) e **Informações** (about) do header do KiwiIRC foram intencionalmente ocultados nos temas `sdm` e `sdm-dark` (eles não tinham nenhuma função útil no modo restrito/simplificado usado aqui). O botão de **Lista de usuários** foi mantido e voltou a funcionar — antes ele estava quebrado porque o painel lateral (`.kiwi-sidebar`) era escondido por completo via CSS, o que também desabilitava a lista de usuários.

Para reexibir os botões de Configurações/Informações no futuro, localize e remova o bloco abaixo em **ambos** os arquivos (`static/themes/sdm/theme.css` e `static/themes/sdm-dark/theme.css`) — ele está marcado com um comentário `REVERSÃO:`:

```css
.kiwi-header-option-settings,
.kiwi-header-option-about {
    display: none !important;
}
```

## 🔄 Atualizações

### Atualizar KiwiIRC

O KiwiIRC é baixado automaticamente do GitHub. Para atualizar para uma nova versão:

1. Edite [ansible/playbook.yml](ansible/playbook.yml) e altere a URL da versão
2. Execute: `./scripts/ansible.sh`

### Atualizar Ergo

1. Substitua os arquivos em `ansible/usr/share/ergo/`
2. Execute: `./scripts/ansible.sh`

### Atualizar Configurações

```bash
# Sincronizar apenas configurações
./scripts/sync.sh

# Ou executar o playbook completo
./scripts/ansible.sh
```

## 📝 Logs e Monitoramento

```bash
# Logs do Ergo
sudo journalctl -u somdomato-ergo -f

# Logs do WebIRC Gateway
sudo journalctl -u somdomato-webircgateway -f

# Logs do Nginx
sudo tail -f /var/log/nginx/access.log
sudo tail -f /var/log/nginx/error.log

# Verificar certificados
sudo certbot certificates

# Renovar certificados manualmente
sudo certbot renew --dry-run
```

## 🔒 Segurança

### Firewall

Configure o firewall para permitir apenas as portas necessárias.

### SELinux

Mantenha o SELinux em modo `Enforcing` para máxima segurança. O playbook configura tudo automaticamente.

### Certificados

Os certificados são renovados automaticamente pelo certbot. Hook de deployment em:
- `/etc/letsencrypt/renewal-hooks/deploy/install-ergo-certificates`

### Backup

Faça backup regular de:
- Configurações: `/etc/nginx/`, `/usr/share/ergo/ircd.yaml`
- Dados do IRC: `/usr/share/ergo/ircd.db` (se usando SQLite)
- Certificados: `/etc/letsencrypt/`

---

## 💬 Comandos do IRC (guia rápido)

Comandos mais usados no `#somdomato`. Funcionam em qualquer cliente (KiwiIRC,
Gamja, The Lounge, senpai, WeeChat…). Os comandos com `/msg NickServ` e
`/msg ChanServ` são do Ergo. Os comandos do bot da rádio (`!tocando`,
`!pedir`…) estão em [🤖 Bot da Rádio](#-bot-da-rádio-radiobot).

### Básicos

| Comando | O que faz |
|---|---|
| `/join #somdomato` | Entra no canal |
| `/part #canal [motivo]` | Sai do canal |
| `/nick NovoNick` | Troca de nick (nick registrado por outra pessoa não é aceito). No **Gamja** também há o botão **Trocar apelido** no topo do canal, e `/nick` sem argumento abre o mesmo diálogo. Se o nick for registrado, um segundo diálogo pede a senha da conta e faz o login |
| `/msg Nick mensagem` | Mensagem privada (abre a conversa) |
| `/query Nick` | Abre uma janela de conversa privada |
| `/me está ouvindo modão` | Mensagem de ação (`* Nick está ouvindo modão`) |
| `/whois Nick` | Informações de um usuário (conta, canais, tempo ocioso) |
| `/topic` | Mostra o tópico do canal |
| `/names #somdomato` | Lista quem está no canal (`~` dono, `@` op, `%` halfop, `+` voz) |
| `/list` | Lista os canais públicos |
| `/away [motivo]` / `/away` | Marca/desmarca ausência |
| `/ignore Nick` | Ignora alguém (recurso do cliente; a sintaxe varia) |
| `/quit [mensagem]` | Desconecta |

### Conta (NickServ)

Este servidor usa `nick-reservation: strict` com `force-nick-equals-account`.
O nick **é** a conta: para usar um nick registrado é preciso estar logado (SASL
no cliente ou `IDENTIFY`). O registro não pede e-mail.

| Comando | O que faz |
|---|---|
| `/msg NickServ REGISTER <senha>` | Registra o nick atual como conta |
| `/msg NickServ IDENTIFY <conta> <senha>` | Faz login (prefira configurar SASL no cliente) |
| `/msg NickServ INFO [conta]` | Mostra dados da conta |
| `/msg NickServ PASSWD <senha-atual> <nova> <nova>` | Troca a senha |
| `/msg NickServ GHOST <nick>` | Derruba uma sessão sua "fantasma" que ficou presa no nick |
| `/msg NickServ SESSIONS` | Lista suas conexões ativas |
| `/msg NickServ HELP` | Todos os comandos |

### Canal e moderação (ChanServ / ops)

| Comando | O que faz | Quem pode |
|---|---|---|
| `/msg ChanServ REGISTER #canal` | Registra um canal novo (você vira fundador `~`) | Qualquer conta |
| `/msg ChanServ INFO #canal` | Fundador, data de registro etc. | Qualquer um |
| `/msg ChanServ OP #canal [nick]` | Dá `@` a você mesmo (ou a outro) | Quem tem acesso no ChanServ |
| `/msg ChanServ AMODE #canal +o <conta>` | Op **permanente** (aplicado sempre que a conta entra) | Fundador |
| `/msg ChanServ AMODE #canal -o <conta>` | Remove o op permanente | Fundador |
| `/topic #canal Novo tópico` | Muda o tópico | Op |
| `/mode #canal +o Nick` / `-o Nick` | Dá/tira op | Op |
| `/mode #canal +v Nick` | Dá voz (fala mesmo com o canal moderado) | Op |
| `/kick #canal Nick [motivo]` | Expulsa do canal | Op |
| `/mode #canal +b Nick!*@*` | Bane (`-b` desfaz); combine com `/kick` | Op |
| `/mode #canal +m` / `-m` | Canal moderado: só `@`/`+v` falam | Op |
| `/invite Nick #canal` | Convida alguém | Op (em canal `+i`) |
| `/msg Locutor !config ajuda` | Configura o bot da rádio (anúncios, avisos, pedidos, silêncio). Detalhes em [docs/RADIOBOT.md](docs/RADIOBOT.md#administração-pelo-chat-config) | Op/owner no `#somdomato` |

### Histórico (HistServ)

| Comando | O que faz |
|---|---|
| `/msg HistServ PLAY #canal [qtd]` | Reexibe mensagens recentes do canal |
| `/msg HistServ FORGET <conta>` | Apaga tudo o que uma conta enviou (só oper, após `/OPER`). Não existe comando para apagar o histórico de um canal inteiro. Mais em [📜 HistServ](#-gerenciar-histórico-do-ergo-histserv) |
| `/msg ChanServ SET #canal HISTORY off` | Para de gravar histórico no canal (fundador) |

---

## 🔌 Soju IRC Bouncer + Senpai

O [soju](https://soju.im/) é um bouncer IRC moderno que mantém suas conexões com redes IRC ativas mesmo quando você está offline, com replay de histórico ao reconectar. O [senpai](https://git.sr.ht/~taiite/senpai) é um cliente IRC de terminal que integra perfeitamente com o soju.

### Arquitetura

```
senpai (terminal) → soju :6698 (bouncer) → irc.libera.chat   (nick: sistematico)
                                          → irc.somdomato.com (nick: lucas)
```

### Configuração do soju

**Localização:** `/etc/soju/config`

```
listen unix+admin:///var/run/soju/admin
listen ircs://:6698
tls /etc/soju/fullchain.pem /etc/soju/privkey.pem
hostname irc.somdomato.com
db sqlite3 /var/lib/soju/main.db
```

O Ansible gerencia o serviço (`somdomato-soju.service`) e os certificados TLS automaticamente.

### Gerenciar usuários (sojuctl)

`sojuctl` gerencia apenas **usuários** do bouncer. Redes e canais são configurados via IRC (BouncerServ).

Comandos disponíveis: `user create`, `user delete`, `user update`, `user status`, `user run`

```bash
# Criar usuário admin
/usr/local/bin/sojuctl -config /etc/soju/config user create \
  -username lucas -password 'senha-segura' -admin

# Verificar usuários existentes
/usr/local/bin/sojuctl -config /etc/soju/config user status

# Alterar senha
/usr/local/bin/sojuctl -config /etc/soju/config user update \
  -username lucas -password 'nova-senha'
```

### Configuração do senpai

**Localização:** `~/.config/senpai/senpai.scfg`

```
address  ircs://irc.somdomato.com:6698
nickname lucas
password "senha-segura"
```

O senpai autentica no soju via SASL PLAIN usando `nickname` como usuário e `password` como senha.

### Adicionar redes IRC (via BouncerServ)

Redes são gerenciadas **dentro do IRC** pelo serviço `BouncerServ`. Conecte com o senpai e execute:

```irc
# Adicionar rede Som do Mato
/msg BouncerServ network create -addr irc.somdomato.com:6697 -name somdomato

# Adicionar Libera.chat
/msg BouncerServ network create -addr irc.libera.chat:6697 -name libera

# Listar redes cadastradas
/msg BouncerServ network status

# Remover rede
/msg BouncerServ network delete somdomato
```

### Autojoin de canais

O soju lembra automaticamente dos canais em que você está. Basta entrar no canal:

```irc
/join #somdomato
```

Da próxima vez que conectar, o soju já estará no canal e entregará o histórico. Para sair permanentemente (sem rejoinar no próximo login):

```irc
/part #somdomato
```

### Autenticação SASL nas redes upstream

Para autenticar automaticamente com NickServ via SASL PLAIN:

```irc
# Libera.chat
/msg BouncerServ network update libera -sasl-mechanism PLAIN -sasl-plain-username sistematico -sasl-plain-password senha-nickserv

# Som do Mato
/msg BouncerServ network update somdomato -sasl-mechanism PLAIN -sasl-plain-username lucas -sasl-plain-password senha-nickserv
```

Para remover a autenticação SASL de uma rede:

```irc
/msg BouncerServ network update libera -sasl-mechanism none
```

### Navegação no senpai

| Tecla | Ação |
|-------|------|
| `Alt+↑` / `Alt+↓` | Navegar entre buffers (canais/redes) |
| `Ctrl+L` | Limpar tela |
| `Ctrl+C` | Fechar senpai (soju continua conectado em background) |

### Comandos úteis no senpai

```irc
# Ver todas as redes e canais
/msg BouncerServ network status

# Entrar em canal
/join #somdomato

# Ver ajuda do BouncerServ
/msg BouncerServ help
```

### Checklist soju + senpai

```bash
# 1. Serviço rodando
sudo systemctl status somdomato-soju

# 2. Porta escutando
sudo ss -tlnp | grep 6698

# 3. Usuários existentes
/usr/local/bin/sojuctl -config /etc/soju/config user status

# 4. Testar conexão TLS
openssl s_client -connect irc.somdomato.com:6698

# 5. Logs de erro
sudo journalctl -u somdomato-soju -n 50
```

---

## 💬 Ponte IRC <-> Telegram (Matterbridge)

O canal `#somdomato` (Ergo) é espelhado no grupo do Telegram
[**Som do Mato**](https://t.me/somdomato) usando o
[**Matterbridge**](https://github.com/42wim/matterbridge) — uma ponte de chat
open source em Go, ativamente mantida, leve e a opção mais popular do gênero
(bridge genérica IRC/Telegram/Discord/Matrix/Slack/etc.). O Matterbridge
entra no canal `#somdomato` como **mais um cliente IRC comum** (como o
KiwiIRC, Gamja ou The Lounge) — é estritamente aditivo, não muda nada no
Ergo/WebIRC Gateway/Nginx, e só é instalado/habilitado se as credenciais do
Telegram existirem (dev: `podman/.env`; produção: vault).

```bash
# Dev local (depois de `make deploy`)
cp podman/.env.example podman/.env && $EDITOR podman/.env   # TELEGRAM_BOT_TOKEN / TELEGRAM_CHAT_ID
make up-telegram
```

Documentação completa (arquitetura, criação do bot no @BotFather, passos de
produção via Ansible/vault, segurança e troubleshooting):
**[docs/TELEGRAM_BRIDGE.md](docs/TELEGRAM_BRIDGE.md)**.

---

## 🤖 Bot da Rádio (RadioBot)

Bot próprio em Go (só biblioteca padrão, código em [`radiobot/`](radiobot)) que
fica no `#somdomato` e liga o chat à rádio: **anuncia a música que está
tocando**, manda **mensagens periódicas de ajuda/incentivo** e aceita
**buscas e pedidos** (`!tocando`, `!proxima`, `!buscar`, `!pedir`, `!ouvir`,
`!ajuda`…) usando as rotas públicas do site (`/api/now-playing`,
`/pedidos/buscar`, `/pedidos/solicitar`). Ops e owners do canal ajustam o bot
pelo chat com `!config` (frequência dos anúncios e dos avisos, mensagens,
pausa de pedidos, modo silêncio). Os ajustes valem na hora e são salvos em
`/var/lib/radiobot/state.json`. Também atende quem está no Telegram,
via ponte Matterbridge. Entra no Ergo como cliente IRC comum, por isso é
estritamente aditivo. Só é instalado em produção se `radiobot_password` (senha
da conta do bot no Ergo) existir no vault.

```bash
# Dev local (depois de `make deploy`) — pedidos são SIMULADOS (RADIOBOT_DRY_RUN=true)
make up-radiobot && make logs-radiobot
make test-radiobot

# Produção: ./scripts/vault.sh edit → radiobot_password: "<senha>" e rode o playbook
```

Comandos, administração pelo chat (`!config`), limites anti-abuso, variáveis,
passos de produção, segurança e troubleshooting:
**[docs/RADIOBOT.md](docs/RADIOBOT.md)**.

---

## 👤 Contas do site

O login de somdomato.com usa as contas do Ergo. O site confere e cadastra pela
API HTTP do Ergo e emite um token curto (JWT) com que o KiwiIRC e o Gamja
entram na conta sozinhos (SASL `IRCV3BEARER`). Os avatares também vêm do site,
e o KiwiIRC os atualiza na hora quando alguém troca (SSE `/avatar-eventos`).
Quem não entrou no site continua como visitante, e o chat não depende do site
estar no ar. The Lounge não aceita o token: lá o login é com apelido e senha.

| O quê | Onde |
|---|---|
| Liga a API e o login por token (produção) | `ansible/etc/ergo/conta.env.j2` → `/etc/ergo/conta.env`, lido pela unit do Ergo |
| Idem (dev) | `environment` do `ergo` em `podman/compose.yml` |
| Publica a API para o site, em `/ergo-api/` | `ansible/etc/nginx/sites.d/12-irc.somdomato.com.conf` |
| Login e avatares no KiwiIRC | `ansible/usr/share/kiwiirc/static/plugins/plugin-sdm.js` + `"conta"` no `client.json` |
| Login e avatares no Gamja | `lib/conta.js`, `components/avatar.js` + `"conta"` no `config.json` |

**Dev:** `make deploy` já liga tudo; rode o site com `make dev` no repositório
`somdomato`.

**Produção** (opcional, só liga com as duas chaves no vault):

1. Gere dois segredos com `openssl rand -hex 32` e grave com
   `./scripts/vault.sh edit`: `site_api_token` e `site_jwt_secret`.
2. Rode o playbook inteiro. **O Ergo reinicia** e o chat cai por alguns
   segundos.
3. No `.env` do repositório `somdomato`, preencha
   `ERGO_API_URL=https://irc.somdomato.com/ergo-api`, `ERGO_API_TOKEN` (igual a
   `site_api_token`) e `CHAT_JWT_SECRET` (igual a `site_jwt_secret`), e
   provisione o site.

**Segurança:** quem tiver `site_jwt_secret` entra em qualquer conta do chat, e
quem tiver `site_api_token` cria contas e testa senhas. Não use os valores de
dev. A API só escuta em loopback; o Nginx publica três endpoints, que exigem o
token.

---

## 📜 Gerenciar Histórico do Ergo (HistServ)

O Ergo guarda o histórico de mensagens por canal e por usuário. Em produção esse histórico fica **só em memória** (`history.persistent.enabled: false` em `ircd.yaml`), com até 2048 eventos por canal e 256 DMs por usuário, e não pode ser lido depois de 1 semana (`restrictions.expire-time: 1w`). O **HistServ** reexibe e apaga mensagens. O **ChanServ** e o `ircd.yaml` decidem se o histórico é gravado.

> ⚠️ O Ergo **não tem** o modo de canal `+H` (ele existe no InspIRCd e no UnrealIRCd) e **não tem** comando para apagar o histórico inteiro de um canal. `/msg HistServ FORGET #canal` não funciona: `FORGET` recebe uma **conta**, não um canal.

### Comandos do HistServ que exigem oper

`FORGET`, `EXPORT` e, com a configuração atual, `DELETE` exigem a permissão `history`. Só a classe `server-admin` tem essa permissão. Ser fundador ou op do canal **não basta**. Sem entrar como oper, o Ergo responde `Command restricted`.

```irc
/OPER admin <senha>
```

### Apagar mensagens já gravadas

```irc
# Apaga TODAS as mensagens enviadas por uma conta, em todos os canais (oper)
/msg HistServ FORGET <conta>

# Apaga uma única mensagem pelo msgid (tag "msgid" da mensagem) (oper)
/msg HistServ DELETE #canal <msgid>
```

> `DELETE` só fica liberado para o próprio autor e para os ops do canal se `history.retention.allow-individual-delete` for `true`. Hoje está `false`.

**Para zerar o histórico de todos os canais**, reinicie o Ergo. Como o histórico fica só em memória, ele se perde no restart (os usuários são desconectados e reconectam):

```bash
sudo systemctl restart somdomato-ergo
```

`systemctl reload` / `/quote REHASH` **não** apagam o histórico.

### Desativar histórico de um canal específico

Com o canal registrado, o fundador ou um oper ajusta pelo ChanServ:

```irc
/msg ChanServ SET #canal HISTORY off
```

| Valor | Efeito |
|---|---|
| `off` | Não grava histórico |
| `ephemeral` | Histórico limitado, só em memória |
| `on` | Histórico no banco persistente, se houver (aqui não há, então equivale a `ephemeral`) |
| `default` | Volta ao padrão do servidor |

Para ver o valor atual: `/msg ChanServ INFO #canal`.

### Desativar histórico para toda a rede

Edite a seção `history` de `ansible/usr/share/ergo/ircd.yaml` (em produção: `/usr/share/ergo/ircd.yaml`):

```yaml
history:
    enabled: false        # não grava nem serve histórico
```

Ou mantenha o recurso ligado com buffers menores (`channel-length`, `client-length`) ou validade menor (`restrictions.expire-time`). Depois recarregue a configuração sem derrubar o servidor:

```bash
sudo systemctl reload somdomato-ergo   # envia SIGHUP (ExecReload da unit)
# ou, como oper, via IRC:
/quote REHASH
```

Para ver os valores em uso:

```bash
sed -n '/^history:/,/^[a-z]/p' /usr/share/ergo/ircd.yaml
```

Para voltar ao padrão deste repositório, restaure a seção `history` a partir de `ansible/usr/share/ergo/ircd.yaml` (ou rode o playbook) e recarregue.

### Referência rápida do HistServ

| Comando | Efeito | Quem pode |
|---------|--------|-----------|
| `/msg HistServ PLAY #canal [qtd]` | Reexibe mensagens recentes como DMs do HistServ | Quem pode ler o canal |
| `/msg HistServ FORGET <conta>` | Apaga tudo o que a conta enviou | Oper (`history`) |
| `/msg HistServ DELETE #canal <msgid>` | Apaga uma mensagem | Oper (`history`) |
| `/msg HistServ EXPORT <conta>` | Exporta as mensagens da conta (só com histórico persistente) | Oper (`history`) |
| `/msg ChanServ SET #canal HISTORY off` | Para de gravar histórico no canal | Fundador do canal |
| `/msg HistServ HELP` | Lista os comandos | Todos |

---

## 📹 Conferência (Jitsi Meet self-hosted)

O KiwiIRC roda o plugin oficial [`kiwiirc/plugin-conference`](https://github.com/kiwiirc/plugin-conference),
que adiciona chamadas de áudio/vídeo direto nos canais e DMs (ícone de telefone
no header). Por trás dele, em vez do servidor público `meet.jit.si`, rodamos
nosso próprio Jitsi Meet — **instalação nativa, sem Docker** (a VPS de
produção é Oracle Linux 10 ARM e não roda Docker). Prosody, Jicofo, JVB e o
frontend web são instalados/compilados diretamente no host, replicando a
mesma lógica dos scripts `postinst` dos pacotes Debian oficiais (jicofo e
jitsi-videobridge são pacotes `arch: all` — apenas jar + scripts — e por isso
rodam em qualquer distro/arquitetura com JRE, incluindo ARM).

| O quê | Onde |
|---|---|
| Build do plugin do KiwiIRC (commit fixado) | Tasks "plugin de conferência" em `ansible/playbook.yml` (prod) / stage `conference-builder` em `podman/Containerfile.nginx` (dev) |
| Config do plugin no KiwiIRC | Chaves `plugins` / `conference` em `ansible/etc/kiwiirc/client.json` (prod) e `podman/kiwiirc.client.json` (dev) |
| Prosody (XMPP) | Pacote `prosody` via EPEL/CRB; vhost gerado de `ansible/etc/prosody/jitsi-meet.cfg.lua.j2` |
| Jicofo / JVB | Extraídos dos `.deb` oficiais (`download.jitsi.org/stable`) em `/usr/share/jicofo` e `/usr/share/jitsi-videobridge`; units em `ansible/etc/systemd/system/jicofo.service` e `jitsi-videobridge2.service` |
| Frontend web | Compilado do source de `jitsi/jitsi-meet` (commit fixado) em `/usr/share/jitsi-meet`, igual ao Gamja |
| Vhost Nginx (prod) | `ansible/etc/nginx/sites.d/16-meet.somdomato.com.conf` — serve os estáticos e faz proxy de `/http-bind` e `/xmpp-websocket` para o Prosody local |
| Stack opcional para dev local | `podman/jitsi/` (vendorizado do `docker-jitsi-meet`, só para quem quiser testar a feature localmente — não reflete como produção roda) |
| Domínio | `meet.somdomato.com` |

### Subir o Jitsi localmente (opcional)

Não sobe junto com o `podman compose up -d` padrão do ambiente de dev — é uma
stack separada (usa Podman só localmente, não em produção), só necessária se
for testar a feature de chamada:

```bash
cd podman/jitsi
cp .env.example .env
./gen-passwords.sh
podman compose up -d
```

Acesse `http://localhost:9083` para confirmar que o Jitsi local subiu antes de
testar o ícone de chamada no KiwiIRC (`http://localhost:9080`).

### Checklist de produção

Depois de `./scripts/ansible.sh`, faltam passos **manuais** (o playbook não
gerencia registros DNS, só o desafio DNS-01 do certbot):

1. Criar o registro DNS `meet.somdomato.com` no Cloudflare apontando para o IP da VPS.
2. Confirmar a porta `10000/udp` (mídia do JVB) liberada no firewall — já incluída
   na task `firewalld` do playbook, mas confira em provedores com firewall externo
   (ex.: Security Groups/Network Security Groups da Oracle Cloud) que também
   precisa ser liberada manualmente lá.
3. Java (`java-17-openjdk-headless`), Prosody (EPEL+CRB) e o build do frontend
   (Node ≥24, já instalado pelo playbook para o Gamja) são resolvidos
   automaticamente — mas por ser uma instalação não-oficialmente-suportada
   pelo projeto Jitsi fora do Debian/Ubuntu, espere precisar depurar/ajustar
   no primeiro `./scripts/ansible.sh` real.

Verificação:

```bash
sudo systemctl status prosody jicofo jitsi-videobridge2 nginx
curl -I https://meet.somdomato.com
sudo ss -tlnp | grep 5280              # prosody (BOSH/websocket, só localhost)
sudo ss -ulnp | grep 10000             # JVB (mídia, público)
sudo journalctl -u jicofo -u jitsi-videobridge2 -n 50
```

As senhas internas do Jitsi (XMPP) são geradas uma única vez pelo playbook e
persistidas em `ansible/.secrets/jitsi/` (fora do vault, nunca versionado —
veja `.gitignore`).

### Ajustar o tamanho da área de vídeo

A altura da área de vídeo (webcam) dentro do KiwiIRC é controlada pela chave
`conference.viewHeight` do `client.json` (`ansible/etc/kiwiirc/client.json`
em prod, `podman/kiwiirc.client.json` em dev) — é uma opção do próprio plugin
`plugin-conference`, não do Jitsi. Aceita porcentagem da altura da janela.
Estava em `"80%"` (área enorme); ajustado para o padrão do plugin, `"40%"`.
Depois de mudar, sincronizar com `./scripts/ansible.sh` (prod) ou rebuild do
container `nginx` (dev) para o novo `client.json` ir pro ar.

### Moderação (mutar/expulsar participantes)

Não existe um painel administrativo do lado do KiwiIRC/SDM para controlar quem
liga a webcam — quem controla isso é o próprio Jitsi Meet, dentro do iframe
embutido pelo `plugin-conference`:

- **Quem vira moderador**: como não há autenticação (`ENABLE_AUTH`) nem lobby
  (`ENABLE_LOBBY`) configurados, o Jicofo usa o comportamento padrão de
  `auto-owner` — a primeira pessoa a entrar na sala vira moderador
  automaticamente e ganha acesso ao painel de participantes.
- **Como silenciar/expulsar alguém**: como moderador, abra o painel de
  participantes (ícone de pessoas na barra do Jitsi) e use o menu de contexto
  (três pontinhos) ao lado do nome de cada participante — opções incluem
  "Disable camera" (desligar só a câmera dela) e "Kick out" (expulsar da
  chamada).
- **Kill switch: desligar a webcam de todo mundo de uma vez ("AV
  Moderation")**: o componente `av_moderation_component` já está habilitado
  no Prosody (`avmoderation.{{ domains.meet }}` em
  `ansible/etc/prosody/jitsi-meet.cfg.lua.j2`), então isso já funciona sem
  precisar mexer em mais nada no servidor. No painel de participantes, clique
  em **"More" (⋮)** no rodapé → **"Stop everyone's video"**. Aparece um
  prompt perguntando se as pessoas podem voltar a ligar a câmera sozinhas
  depois — escolha "não permitir" pra travar a **moderação de vídeo**: a
  partir daí ninguém liga a própria câmera sem antes mandar um pedido
  ("Ask to start video") que o moderador aprova ou recusa. Pra voltar ao
  normal, desative a moderação de vídeo pelo mesmo menu "More".
- **Isso não é um ban**: um "Kick out" derruba a pessoa só daquela sessão —
  como não há autenticação nem lobby controlando quem entra, ela pode voltar a
  entrar na sala imediatamente digitando o mesmo canal/link. Não há
  banimento persistente hoje.
- **Para ter controle administrativo de verdade** (ban real, ou restringir
  quem pode ligar a câmera) seria necessário habilitar autenticação (JWT ou
  interna) no Prosody para que só usuários logados virem moderadores, e/ou
  `ENABLE_LOBBY` para aprovar quem entra na sala — nenhum dos dois está
  configurado atualmente (ver nota de segurança abaixo).

### Nota de segurança

**Sem autenticação JWT por enquanto.** As salas de conferência são acessíveis
a qualquer pessoa que souber o nome do canal/DM (mesma ressalva do README
oficial do plugin) — o servidor é self-hosted, mas não há controle de quem
entra na chamada. JWT pode ser adicionado depois (exige módulo de auth no
Prosody + um endpoint para emitir tokens assinados).

---

## 🤝 Contribuindo

1. Fork o projeto
2. Crie uma branch para sua feature (`git checkout -b feature/AmazingFeature`)
3. Commit suas mudanças (`git commit -m 'Add some AmazingFeature'`)
4. Push para a branch (`git push origin feature/AmazingFeature`)
5. Abra um Pull Request

## 📄 Licença

Este projeto é mantido pela [Rádio Som do Mato](https://somdomato.com).

## 🔗 Links Úteis

- [Ergo IRC](https://ergo.chat/) - Servidor IRC moderno
- [KiwiIRC](https://kiwiirc.com/) - Cliente web IRC
- [WebIRC Gateway](https://github.com/kiwiirc/webircgateway) - Gateway WebSocket
- [Let's Encrypt](https://letsencrypt.org/) - Certificados SSL gratuitos
- [Cloudflare](https://www.cloudflare.com/) - DNS e CDN

---

**Nota**: Este setup foi otimizado para Oracle Linux 9, mas é compatível com Rocky Linux, Debian e Ubuntu. O playbook detecta automaticamente o sistema operacional e ajusta os comandos apropriadamente.
