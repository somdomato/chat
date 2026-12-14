# 🤖 RadioBot — bot IRC da Rádio Som do Mato

Bot que fica no `#somdomato` e faz a ponte **chat ↔ rádio**:

- 🎶 **Anuncia a música que está tocando** sempre que ela muda (stream "geral").
- 💡 **Mensagens periódicas** de ajuda e incentivo (só quando o canal teve conversa
  desde a última, para não falar sozinho em canal vazio).
- 🔎 **Busca e pedidos** de música direto do IRC, usando a mesma API do site.
- 📱 Funciona também para quem está no **Telegram**: as mensagens que chegam pela
  ponte Matterbridge (`[Telegram] <nick> !pedir …`) são "desembrulhadas", e a
  resposta volta para o grupo pela mesma ponte.

Código próprio em Go, **só biblioteca padrão** (sem dependências externas), em
[`radiobot/`](../radiobot). Como o Matterbridge, entra no Ergo como **cliente IRC
comum**: não exige nenhuma mudança no `ircd.yaml`, no Nginx nem no firewall.

## Comandos

| Comando | Aliases | O que faz |
|---|---|---|
| `!ajuda` | `!help`, `!comandos` | Lista os comandos |
| `!tocando [gênero]` | `!np`, `!agora`, `!musica` | Música no ar agora (+ link da página da música) |
| `!proxima` | `!next`, `!fila` | Próxima música da fila |
| `!buscar <termo>` | `!busca`, `!procurar` | Busca no acervo; mostra até 5 resultados como `[nº] Título — Artista` |
| `!pedir <nº>` | `!pedido`, `!request` | Pede a música com aquele nº (o da busca) |
| `!pedir <termo>` | | Busca; se houver **exatamente um** resultado, já pede; senão lista as opções |
| `!ouvir [gênero]` | `!radio`, `!stream`, `!link` | Link do site e do stream (`…/<gênero>.mp3`) |
| `!generos` | | Lista as rádios: `geral`, `gaucha`, `modao`, `arrocha`, `romantico` |
| `!site` | | Links do site, página de pedidos e chat |

Gêneros aceitam acento e maiúsculas (`!tocando Modão`). Pedidos sempre entram na
fila da rádio **geral** (regra do site). Os comandos funcionam no canal (a resposta
vem prefixada com o nick) e em mensagem privada ao bot.

### Limites anti-abuso

| Limite | Valor | Por quê |
|---|---|---|
| Anti-flood por usuário | 1 comando a cada 3s (excesso é ignorado em silêncio) | Evita o bot virar "eco" de spam |
| Cooldown de pedido | `RADIOBOT_REQUEST_COOLDOWN` (padrão 3 min) por nick, contado só a partir de pedidos **aceitos** | Ninguém monopoliza a fila |
| Teto global | 8 pedidos/min (somando todos os usuários) | O site limita `POST /pedidos/solicitar` a **10/min por IP**, e todos os pedidos do IRC saem do IP do bot |
| Regras do site | Repetição de música/artista etc. | A recusa do site é repassada ao usuário como `❌ <mensagem do site>` |

## Como funciona (integração com o site)

O bot usa apenas rotas **públicas** do site (`somdomato/somdomato`,
`api/internal/httpserver/public.go`), as mesmas que o navegador usa:

| Rota | Uso no bot | Formato |
|---|---|---|
| `GET /api/now-playing?genre=X` | Anúncio (poll a cada `RADIOBOT_POLL_INTERVAL`), `!tocando`, `!proxima` | JSON |
| `GET /pedidos/buscar?q=X` | `!buscar`, `!pedir <termo>` | Fragmento HTML (HTMX) |
| `POST /pedidos/solicitar` | `!pedir` | Fragmento HTML (HTMX) |

- **CSRF:** o site usa *double-submit cookie* (`sdm_csrf` = campo `csrf_token`).
  O bot gera um valor aleatório e manda nos dois. Não há segredo compartilhado
  nem mudança no site.
- **HTML:** busca e pedido devolvem fragmentos HTMX. O parser
  (`radiobot/radio.go`) é tolerante de propósito: lê só `id="song-N"` e o texto
  dos dois primeiros `<p>` (título/artista), e a cor do `<li>` de feedback
  (`text-brand-*` = aceito, `text-red-*` = recusado). **Se os templates
  `SearchResultRow`/`RequestFeedback` do site mudarem de estrutura, rode
  `make test-radiobot`**: os testes usam uma resposta real capturada do site.
  O caminho mais robusto no futuro é o site ganhar rotas JSON
  (`/api/search`, `/api/requests`); aí só `radio.go` muda.
- **Primeira leitura do "tocando agora"** após iniciar/reconectar só memoriza a
  música (não anuncia), para não repetir anúncio a cada restart.

### Conta IRC (SASL) e auto-registro

Produção usa `nick-reservation: strict` + `force-nick-equals-account: true`, então
o bot precisa de **conta** para garantir o nick. Com `RADIOBOT_PASSWORD` definido:

1. O bot tenta SASL PLAIN com `nick`/`senha`.
2. Se a conta **não existe** (primeiro boot), conecta sem conta e manda
   `NickServ REGISTER <senha>` (o Ergo daqui não exige e-mail). Daí em diante
   o SASL funciona direto.
3. Após conectar, marca-se como bot (`MODE <nick> +B`, IRCv3 bot-mode): Gamja e
   The Lounge mostram o selo de bot.

> ⚠️ Antes do primeiro deploy, confira que ninguém já registrou o nick:
> `/msg NickServ INFO Locutor`. Se já existir conta de outra pessoa, o SASL
> falha, o registro também, e o bot entra como `Locutor_` (funciona, mas sem
> nick fixo). Nesse caso troque `radiobot_nick` ou recupere a conta.

Reconexão: backoff exponencial de 10s a 5min (o mínimo de 10s respeita o
`login-throttling` do Ergo se a senha estiver errada).

## Variáveis de configuração

Todas opcionais, com padrão:

| Variável | Padrão | Descrição |
|---|---|---|
| `RADIOBOT_IRC_SERVER` | `127.0.0.1:6667` | `host:porta` do Ergo |
| `RADIOBOT_IRC_TLS` | `false` | Use `true` (porta 6697) se o bot rodar fora da VPS |
| `RADIOBOT_IRC_TLS_INSECURE` | `false` | Aceita certificado inválido (só dev) |
| `RADIOBOT_NICK` | `Locutor` | Nick **e** nome da conta |
| `RADIOBOT_PASSWORD` | *(vazio)* | Senha da conta (SASL). Vazio = sem conta |
| `RADIOBOT_CHANNEL` | `#somdomato` | Canal |
| `RADIOBOT_API_URL` | `https://somdomato.com` | Site/API da rádio |
| `RADIOBOT_STREAM_URL` | `https://radio.somdomato.com` | Base dos streams Icecast |
| `RADIOBOT_ANNOUNCE` | `true` | Anuncia cada música nova |
| `RADIOBOT_POLL_INTERVAL` | `15s` | Intervalo do poll de `/api/now-playing` (mín. 5s) |
| `RADIOBOT_TIPS_INTERVAL` | `20m` | Intervalo das mensagens periódicas (`0` desliga) |
| `RADIOBOT_TIPS_ONLY_IF_ACTIVE` | `true` | Só manda dica se alguém falou desde a última |
| `RADIOBOT_TIPS_FILE` | *(embutido)* | Arquivo de mensagens (padrão: `radiobot/mensagens.txt` compilado no binário) |
| `RADIOBOT_REQUEST_COOLDOWN` | `3m` | Intervalo mínimo entre pedidos aceitos do mesmo nick |
| `RADIOBOT_BRIDGE_NICKS` | `Matuto` | Nicks de pontes (separados por vírgula) cujo texto `<nick> msg` é desembrulhado |
| `RADIOBOT_DRY_RUN` | `false` (**`true` no compose de dev**) | Simula pedidos sem chamar `POST /pedidos/solicitar` |

### Mensagens periódicas

Arquivo [`radiobot/mensagens.txt`](../radiobot/mensagens.txt): uma mensagem por
linha (`#` e linhas vazias são ignoradas), embaralhadas sem repetir até passar por
todas. Placeholders: `{site}`, `{stream}`, `{canal}`, `{nick}`. Em produção o
arquivo é copiado para `/etc/radiobot/mensagens.txt`, então editar o arquivo no
repo e rodar o playbook basta: o bot reinicia sozinho (via handler) e não precisa
recompilar.

## Arquivos

| O quê | Onde |
|---|---|
| Código do bot (IRC, API da rádio, comandos) + testes | `radiobot/*.go` |
| Mensagens periódicas | `radiobot/mensagens.txt` |
| Imagem de dev (compila do fonte) | `podman/Containerfile.radiobot` |
| Stack opcional de dev (overlay) | `podman/compose.radiobot.yml` |
| Segredo local de dev | `RADIOBOT_PASSWORD` em `podman/.env` (gitignored; modelo em `podman/.env.example`) |
| Config de produção (template) | `ansible/etc/radiobot/radiobot.env.j2` → `/etc/radiobot/radiobot.env` |
| Unit systemd | `ansible/etc/systemd/system/somdomato-radiobot.service` |
| Tasks `# ===== RADIOBOT` + handler "Reiniciar RadioBot" | `ansible/playbook.yml` |
| Variáveis (`radiobot_*`, `app_dirs.radiobot`) | `ansible/group_vars/all.yml` |

## Dev local (Podman)

```bash
make deploy                 # stack principal (se ainda não estiver no ar)
make up-radiobot            # compila e sobe o bot (pedidos SIMULADOS)
make logs-radiobot
make test-radiobot          # go vet + go test -race (não precisa de container)
make down-radiobot
```

Em dev, o bot lê o **site real** (tocando agora e busca são só leitura), mas
`RADIOBOT_DRY_RUN=true` impede que um `!pedir` feito no ambiente local enfileire
música na rádio de produção. Para testar o pedido de verdade, aponte
`RADIOBOT_API_URL` para uma instância local do site **e** defina
`RADIOBOT_DRY_RUN=false` em `podman/.env`.

`RADIOBOT_PASSWORD` em `podman/.env` é opcional em dev (o Ergo de dev não força
conta).

## Produção (Ansible)

1. Defina a senha da conta do bot no vault (o bot cria a conta sozinho no
   primeiro boot):

   ```bash
   ./scripts/vault.sh edit
   ```

   ```yaml
   radiobot_password: "<senha-longa-aleatória>"   # ex.: openssl rand -base64 24
   ```

2. (Opcional) Ajuste `radiobot_*` em `ansible/group_vars/all.yml` (nick, intervalos,
   cooldown).
3. Rode o playbook (`./scripts/ansible.sh`). Sem `radiobot_password` no vault, o
   bloco inteiro é ignorado. Com ela, o playbook:
   - cria o usuário de sistema `radiobot` (sem home/shell);
   - copia `radiobot/` para `/opt/radiobot/src` e compila com o Go já instalado
     pelo playbook (`GOTOOLCHAIN=local`, sem baixar nada). Só recompila se o
     fonte mudou, se o binário não existe ou com `-e refresh_apps=true`;
   - gera `/etc/radiobot/radiobot.env` (0640 `root:radiobot`) e copia as
     mensagens;
   - instala/habilita `somdomato-radiobot.service`.

Para enviar/atualizar **só o bot**, sem rodar o playbook inteiro:

```bash
make deploy-radiobot   # go vet + testes → ansible-playbook --tags radiobot
```

Ele recompila na VPS apenas se algo em `radiobot/` mudou, atualiza
`radiobot.env`/`mensagens.txt`/unit e reinicia o serviço. A primeira instalação
também funciona por ele (cria usuário, diretórios, unit). O pré-requisito é o
Go já instalado na VPS, o que o playbook completo faz (é usado pelo soju).

Na VPS:

```bash
sudo systemctl status somdomato-radiobot
sudo journalctl -u somdomato-radiobot -f
```

O bot conecta em `127.0.0.1:6667` (loopback), como o Matterbridge. Não abre porta
nova. Para chamar o site (`somdomato.com`, outra VPS) usa HTTPS de saída.

## Segurança

- A única credencial é a **senha da conta IRC do bot**: fica no vault e, na VPS,
  só em `/etc/radiobot/radiobot.env` (0640, legível só por root e pelo grupo
  `radiobot`). Nunca vai para o repositório.
- O bot **não tem nenhum privilégio no site**: usa só rotas públicas, exatamente
  como um visitante. Pedidos passam pelas mesmas regras (repetição, limites).
- Títulos/artistas vindos da API passam por `sanitize()` (remove `\r`/`\n`) antes
  de ir para o IRC: um título malicioso não consegue injetar comandos IRC.
- A unit roda com `ProtectSystem=strict`, `NoNewPrivileges`, `PrivateTmp`,
  `PrivateDevices`, `MemoryDenyWriteExecute` etc. O bot não grava nada em disco.
- **Limitação do site (fora deste repo):** o rate limit do site (`clientIP` em
  `api/internal/httpserver/ratelimit.go`) confia no header `X-Forwarded-For`
  enviado pelo cliente. O bot **não** manipula esse header, mas qualquer
  cliente poderia, burlando o limite de 10 pedidos/min. Vale corrigir no site
  (confiar no XFF só quando a conexão vier do proxy reverso).

## Troubleshooting

| Sintoma | Causa provável / solução |
|---|---|
| Log `SASL falhou` em **todo** boot e `NickServ: Account already exists` | O nick já é conta de outra pessoa (ou a senha no vault mudou). Veja `/msg NickServ INFO Locutor`; troque `radiobot_nick` ou redefina a senha da conta como oper (`/NS SAREGISTER`/`/NS PASSWD`). |
| Bot entra como `Locutor_` | Mesmo caso acima, ou outra instância do bot conectada (ex.: dev apontando para produção). |
| Respostas duplicadas | Duas instâncias logadas na mesma conta (o Ergo permite multiclient). Pare uma delas. |
| `!buscar` sempre "Não achei" mesmo com músicas no site | A estrutura do HTML de `/pedidos/buscar` mudou. Rode `make test-radiobot` e ajuste `parseSearchHTML` em `radiobot/radio.go`. |
| `O site está recebendo muitos pedidos agora` | HTTP 429 do site (10/min por IP). Normal em pico. |
| Nenhum anúncio de música | `RADIOBOT_ANNOUNCE=false`, ou a API não responde (o log mostra `falha consultando now-playing`, uma vez por sequência de falhas). |
| Nenhuma dica periódica | Por design, só sai dica se alguém falou no canal desde a última (`RADIOBOT_TIPS_ONLY_IF_ACTIVE`). |
