# Makefile — comandos de conveniência para o ambiente Podman
# Uso: make <target>   (execute na raiz do repositório)

COMPOSE = podman compose -f podman/compose.yml --env-file podman/.env
COMPOSE_TG = podman compose -f podman/compose.yml -f podman/compose.telegram.yml --env-file podman/.env
COMPOSE_BOT = podman compose -f podman/compose.yml -f podman/compose.radiobot.yml --env-file podman/.env

.PHONY: help deploy up down build build-ergo build-webircgateway build-thelounge build-nginx restart \
        logs logs-ergo logs-webircgateway logs-thelounge logs-nginx \
        ergo-shell webircgateway-shell thelounge-shell nginx-shell \
        ergo-restart webircgateway-restart thelounge-restart nginx-restart \
        deploy-matterbridge up-telegram down-telegram build-matterbridge logs-matterbridge \
        matterbridge-shell matterbridge-restart \
        up-radiobot down-radiobot build-radiobot logs-radiobot test-radiobot deploy-radiobot \
        ps deploy-kiwiirc deploy-gamja deploy-ergo

# ── Ajuda ────────────────────────────────────────────────────────────────────

help: ## Mostra esta ajuda
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
	  awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'

# ── Deploy local ─────────────────────────────────────────────────────────────
# Um único comando para subir o ambiente do zero (primeira vez) ou depois de
# atualizar o código — idempotente, pode rodar quantas vezes quiser. Ambiente
# local é sempre plaintext (sem TLS), então não há certificados a gerar.

deploy: ## Sobe (ou atualiza) o ambiente local inteiro: .env + build + up
	@echo "🚀 Deploy local..."
	@[ -f podman/.env ] || (cp podman/.env.example podman/.env && echo "  → podman/.env criado")
	@$(MAKE) build
	@$(MAKE) up
	@echo ""
	@echo "✅ Ambiente disponível:"
	@echo "   KiwiIRC:    http://localhost:9080"
	@echo "   Gamja:      http://localhost:9081"
	@echo "   The Lounge: http://localhost:9082"
	@echo "   IRC:        localhost:6667"

# ── Deploy VPS (Ansible) ─────────────────────────────────────────────────────
# Envia só os arquivos do KiwiIRC (temas/static + client.json) para a VPS via
# Ansible, sem rodar o playbook inteiro (sem baixar Ergo/KiwiIRC/certificados
# etc). Rápido para iterar em CSS/tema.

ANSIBLE_MACHINE   = ananke
ANSIBLE_DIR       = ansible
VAULT_PASS_FILE   = $(ANSIBLE_DIR)/.vault_pass

deploy-kiwiirc: ## Envia apenas os arquivos modificados do KiwiIRC (temas, config) para a VPS
	@[ -f $(VAULT_PASS_FILE) ] || (echo "❌ $(VAULT_PASS_FILE) não encontrado — veja ansible/README.md" && exit 1)
	@echo "🚀 Enviando arquivos do KiwiIRC para a VPS ($(ANSIBLE_MACHINE))..."
	PYTHONWARNINGS="ignore:DSA is deprecated" \
	ANSIBLE_CONFIG="$(ANSIBLE_DIR)/ansible.cfg" \
	ansible-playbook \
	    --vault-password-file="$(VAULT_PASS_FILE)" \
	    --inventory="$(ANSIBLE_MACHINE)," \
	    "$(ANSIBLE_DIR)/playbook.yml" \
	    --tags kiwiirc \
	    --diff

# Sincroniza o overlay do Gamja (ansible/usr/share/gamja/) com a VPS e, se
# algo mudou, roda npm install + build do Parcel (o nginx serve dist/) — sem
# rodar o playbook inteiro. Para forçar o rebuild mesmo sem mudanças:
#   make deploy-gamja ANSIBLE_EXTRA="-e refresh_apps=true"
deploy-gamja: ## Envia o Gamja (código/tema/config) para a VPS e recompila se mudou
	@[ -f $(VAULT_PASS_FILE) ] || (echo "❌ $(VAULT_PASS_FILE) não encontrado — veja ansible/README.md" && exit 1)
	@echo "🚀 Enviando o Gamja para a VPS ($(ANSIBLE_MACHINE))..."
	PYTHONWARNINGS="ignore:DSA is deprecated" \
	ANSIBLE_CONFIG="$(ANSIBLE_DIR)/ansible.cfg" \
	ansible-playbook \
	    --vault-password-file="$(VAULT_PASS_FILE)" \
	    --inventory="$(ANSIBLE_MACHINE)," \
	    "$(ANSIBLE_DIR)/playbook.yml" \
	    --tags gamja \
	    --diff $(ANSIBLE_EXTRA)

# Envia só o ircd.yaml, recarrega o Ergo (sem derrubar o chat) e fecha a porta
# 8067 no firewall — sem rodar o playbook inteiro.
deploy-ergo: ## Envia a configuração do Ergo (ircd.yaml) para a VPS e recarrega
	@[ -f $(VAULT_PASS_FILE) ] || (echo "❌ $(VAULT_PASS_FILE) não encontrado — veja ansible/README.md" && exit 1)
	@echo "🚀 Enviando a configuração do Ergo para a VPS ($(ANSIBLE_MACHINE))..."
	PYTHONWARNINGS="ignore:DSA is deprecated" \
	ANSIBLE_CONFIG="$(ANSIBLE_DIR)/ansible.cfg" \
	ansible-playbook \
	    --vault-password-file="$(VAULT_PASS_FILE)" \
	    --inventory="$(ANSIBLE_MACHINE)," \
	    "$(ANSIBLE_DIR)/playbook.yml" \
	    --tags ergo \
	    --diff $(ANSIBLE_EXTRA)

# Compila o RadioBot na VPS (só se o fonte em radiobot/ mudou), atualiza
# config/mensagens/unit e reinicia o bot — sem rodar o playbook inteiro.
# Requer radiobot_password no vault; sem ela as tasks são puladas. Roda os
# testes antes para não subir código quebrado.
deploy-radiobot: test-radiobot ## Envia/atualiza apenas o bot da rádio (radiobot) na VPS
	@[ -f $(VAULT_PASS_FILE) ] || (echo "❌ $(VAULT_PASS_FILE) não encontrado — veja ansible/README.md" && exit 1)
	@echo "🚀 Enviando o RadioBot para a VPS ($(ANSIBLE_MACHINE))..."
	PYTHONWARNINGS="ignore:DSA is deprecated" \
	ANSIBLE_CONFIG="$(ANSIBLE_DIR)/ansible.cfg" \
	ansible-playbook \
	    --vault-password-file="$(VAULT_PASS_FILE)" \
	    --inventory="$(ANSIBLE_MACHINE)," \
	    "$(ANSIBLE_DIR)/playbook.yml" \
	    --tags radiobot \
	    --diff

# Compila/instala o Matterbridge (só se o binário ainda não existir),
# atualiza config/unit, garante a conta do nick da ponte ("Matuto") no Ergo
# (se matterbridge_irc_password estiver no vault) e reinicia a ponte se algo
# mudou — sem rodar o playbook inteiro. Requer telegram_bot_token e
# telegram_chat_id no vault; sem eles as tasks são puladas. Assume o Ergo já
# no ar na VPS (a task que sobe o Ergo não tem esta tag).
deploy-matterbridge: ## Envia/atualiza apenas a ponte IRC <-> Telegram (Matterbridge) na VPS
	@[ -f $(VAULT_PASS_FILE) ] || (echo "❌ $(VAULT_PASS_FILE) não encontrado — veja ansible/README.md" && exit 1)
	@echo "🚀 Enviando a ponte Telegram (Matterbridge) para a VPS ($(ANSIBLE_MACHINE))..."
	PYTHONWARNINGS="ignore:DSA is deprecated" \
	ANSIBLE_CONFIG="$(ANSIBLE_DIR)/ansible.cfg" \
	ansible-playbook \
	    --vault-password-file="$(VAULT_PASS_FILE)" \
	    --inventory="$(ANSIBLE_MACHINE)," \
	    "$(ANSIBLE_DIR)/playbook.yml" \
	    --tags matterbridge \
	    --diff $(ANSIBLE_EXTRA)

# ── Ciclo de vida ────────────────────────────────────────────────────────────

up: ## Sobe todos os serviços em background
	$(COMPOSE) up -d

down: ## Para e remove todos os containers
	$(COMPOSE) down

build: ## Reconstrói todas as imagens
	$(COMPOSE) build

build-ergo: ## Reconstrói apenas a imagem do Ergo (servidor IRC) e reinicia o container
	$(COMPOSE) build ergo
	$(COMPOSE) up -d --no-deps ergo

build-webircgateway: ## Reconstrói apenas a imagem do webircgateway (KiwiIRC/Gamja) e reinicia o container
	$(COMPOSE) build webircgateway
	$(COMPOSE) up -d --no-deps webircgateway

build-thelounge: ## Reconstrói apenas a imagem do The Lounge e reinicia o container
	$(COMPOSE) build thelounge
	$(COMPOSE) up -d --no-deps thelounge

build-nginx: ## Reconstrói apenas a imagem do Nginx e reinicia o container
	$(COMPOSE) build nginx
	$(COMPOSE) up -d --no-deps nginx

restart: ## Reinicia todos os serviços
	$(COMPOSE) restart

ps: ## Lista containers em execução
	$(COMPOSE) ps

# ── Ponte IRC <-> Telegram (Matterbridge, opcional) ──────────────────────────
# Não sobe junto com `make up` — precisa de podman/.env com TELEGRAM_BOT_TOKEN
# e TELEGRAM_CHAT_ID preenchidos (veja podman/.env.example).

up-telegram: ## Sobe a ponte Telegram (requer a stack principal já rodando)
	$(COMPOSE_TG) up -d --build matterbridge

down-telegram: ## Para e remove o container da ponte Telegram
	$(COMPOSE_TG) rm -sf matterbridge

build-matterbridge: ## Reconstrói apenas a imagem do Matterbridge
	$(COMPOSE_TG) build matterbridge
	$(COMPOSE_TG) up -d --no-deps matterbridge

logs-matterbridge: ## Logs do container matterbridge
	$(COMPOSE_TG) logs -f matterbridge

matterbridge-shell: ## Shell no container matterbridge
	$(COMPOSE_TG) exec matterbridge sh

matterbridge-restart: ## Reinicia apenas o container matterbridge
	$(COMPOSE_TG) restart matterbridge

# ── RadioBot (bot IRC da rádio, opcional) ────────────────────────────────────
# Não sobe junto com `make up`. Em dev os pedidos são simulados
# (RADIOBOT_DRY_RUN=true) — veja docs/RADIOBOT.md.

up-radiobot: ## Sobe o bot da rádio no #somdomato (requer a stack principal já rodando)
	@[ -f podman/.env ] || (cp podman/.env.example podman/.env && echo "  → podman/.env criado")
	$(COMPOSE_BOT) up -d --build radiobot

down-radiobot: ## Para e remove o container do bot da rádio
	$(COMPOSE_BOT) rm -sf radiobot

build-radiobot: ## Reconstrói a imagem do bot da rádio e reinicia o container
	$(COMPOSE_BOT) build radiobot
	$(COMPOSE_BOT) up -d --no-deps radiobot

logs-radiobot: ## Logs do container radiobot
	$(COMPOSE_BOT) logs -f radiobot

test-radiobot: ## Roda os testes Go do bot da rádio (go vet + go test)
	cd radiobot && go vet ./... && go test -race ./...

# ── Logs ─────────────────────────────────────────────────────────────────────

logs: ## Logs de todos os serviços (segue)
	$(COMPOSE) logs -f

logs-ergo: ## Logs do container ergo (servidor IRC)
	$(COMPOSE) logs -f ergo

logs-webircgateway: ## Logs do container webircgateway (KiwiIRC/Gamja)
	$(COMPOSE) logs -f webircgateway

logs-thelounge: ## Logs do container thelounge
	$(COMPOSE) logs -f thelounge

logs-nginx: ## Logs do container nginx
	$(COMPOSE) logs -f nginx

# ── Shells ────────────────────────────────────────────────────────────────────

ergo-shell: ## Shell no container ergo
	$(COMPOSE) exec ergo sh

webircgateway-shell: ## Shell no container webircgateway
	$(COMPOSE) exec webircgateway sh

thelounge-shell: ## Shell no container thelounge
	$(COMPOSE) exec thelounge sh

nginx-shell: ## Shell no container nginx
	$(COMPOSE) exec nginx sh

# ── Restart individual ────────────────────────────────────────────────────────

ergo-restart: ## Reinicia apenas o container ergo
	$(COMPOSE) restart ergo

webircgateway-restart: ## Reinicia apenas o container webircgateway
	$(COMPOSE) restart webircgateway

thelounge-restart: ## Reinicia apenas o container thelounge
	$(COMPOSE) restart thelounge

nginx-restart: ## Reinicia apenas o container nginx
	$(COMPOSE) restart nginx
