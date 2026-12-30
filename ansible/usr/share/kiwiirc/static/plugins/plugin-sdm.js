// Plugin KiwiIRC da Rádio Som do Mato.
//
// 1) Esconde entradas/saídas e trocas de nick do canal que chegam pelo histórico do Ergo.
//    Ao entrar, o KiwiIRC pede CHATHISTORY; como ele não negocia
//    draft/event-playback, o Ergo converte JOIN/PART/QUIT/NICK em PRIVMSGs do
//    "HistServ" ("x joined the channel", "x quit (...)", "x changed nick to y"). Esses não são
//    eventos de join reais, então "show_joinparts"/"show_nick_changes: false" não os pegam.
// 2) Traduz o separador de data da lista de mensagens ("Sun Dec 13 2026"),
//    que o KiwiIRC monta com Date#toDateString() fixo em inglês.
// 3) Entra com a conta do site e mostra os avatares.
kiwi.plugin('sdm', function (kiwi) {
    var HIST_TRAFFIC = /^\S+ (?:\[account: \S+\] )?(joined the channel|left the channel|quit|changed nick to)(\s|$)/;

    kiwi.on('irc.message', function (event, network, ircEvent) {
        if (event && event.nick === 'HistServ' && HIST_TRAFFIC.test(event.message || '')) {
            ircEvent.handled = true;
        }
    });

    // A página do KiwiIRC roda isolada (só o cliente), então o override é seguro.
    Date.prototype.toDateString = function () {
        return this.toLocaleDateString('pt-BR', {
            weekday: 'short', day: 'numeric', month: 'short', year: 'numeric',
        });
    };

    // 3) Conta do site: quem entrou em somdomato.com entra no chat com a mesma
    //    conta, e os avatares vêm de lá. Ligado por "conta": { "url": … } no
    //    client.json.
    var site = ((kiwi.state.setting('conta') || {}).url || '').replace(/\/+$/, '');
    if (!site) {
        return;
    }

    // Devolve { account, token }, ou null para visitantes (e se o site não
    // responder: o chat nunca depende dele).
    function fetchLogin() {
        return fetch(site + '/conta/chat-token', {
            credentials: 'include',
            signal: AbortSignal.timeout(5000),
        }).then(function (resp) {
            return resp.status === 200 ? resp.json() : null;
        }).catch(function () {
            return null;
        });
    }

    // Informa ao site o apelido em uso, para o painel de acessos.
    function reportNick(nick) {
        if (!nick) return;
        fetch(site + '/track/nick', {
            method: 'POST',
            credentials: 'include',
            body: new URLSearchParams({ nick: nick }),
            signal: AbortSignal.timeout(5000),
        }).catch(function () { /* o chat nunca depende do site */ });
    }
    kiwi.on('irc.registered', function (event) {
        reportNick(event.nick);
    });
    kiwi.on('irc.nick', function (event, network) {
        // Conforme a ordem dos eventos, network.nick ainda é o antigo ou já é o novo.
        if (event.nick === network.nick || event.new_nick === network.nick) {
            reportNick(event.new_nick);
        }
    });

    // Conta usada na última conexão: o KiwiIRC guarda o apelido, e depois de
    // sair do site ele tentaria entrar com um apelido que exige senha.
    var LAST = 'sdm-conta';
    function lastAccount(value) {
        try {
            if (value === undefined) return localStorage.getItem(LAST);
            if (value) localStorage.setItem(LAST, value);
            else localStorage.removeItem(LAST);
        } catch (e) { /* armazenamento bloqueado */ }
        return null;
    }

    function setNick(network, options, nick) {
        network.connection.nick = nick;
        network.ircClient.user.nick = nick;
        options.nick = nick;
        options.username = nick;
    }

    // "network.connecting" é síncrono, e o token depende do site: por isso a
    // espera entra no connect() da conexão, chamado logo em seguida. O token
    // dura poucos minutos, então é pedido a cada conexão.
    kiwi.on('network.connecting', function (event) {
        var network = event.network;
        var connection = network.ircClient.connection;
        if (connection.sdmConta) {
            return;
        }
        connection.sdmConta = true;
        var connect = connection.connect;
        connection.connect = function () {
            var args = arguments;
            var options = args[0] || connection.options;
            fetchLogin().then(function (login) {
                var last = lastAccount();
                if (login) {
                    setNick(network, options, login.account);
                    // O irc-framework manda "account\0account\0password"; no
                    // IRCV3BEARER os campos são authzid (ignorado), tipo e token.
                    options.sasl_mechanism = 'IRCV3BEARER';
                    options.sasl_disconnect_on_fail = false;
                    options.account = { account: 'jwt', password: login.token };
                    lastAccount(login.account);
                } else {
                    delete options.sasl_mechanism;
                    if (last && network.connection.nick === last) {
                        setNick(network, options, '{sdm_' + Math.floor(Math.random() * 100000) + '}');
                    }
                    lastAccount('');
                }
                connect.apply(connection, args);
            });
        };
    });

    // A imagem só é buscada de novo se a URL mudar: cada troca avisada pelo
    // site muda a versão na URL. O objeto é reativo, então o KiwiIRC redesenha
    // sozinho. "all" vale para todos (avatar padrão trocado, conexão retomada).
    var versions = kiwi.Vue.observable({ all: 0, nicks: {} });
    function avatarURL(nick) {
        var version = Math.max(versions.all, versions.nicks[nick] || 0);
        return site + '/avatar/' + encodeURIComponent(nick) + (version ? '?v=' + version : '');
    }

    var missed = false;
    function watchAvatars() {
        var events = new EventSource(site + '/avatar-eventos');
        events.addEventListener('open', function () {
            // Trocas feitas enquanto a conexão esteve fora não são reenviadas.
            if (missed) versions.all = Date.now();
            missed = false;
        });
        events.addEventListener('avatar', function (event) {
            var nick = JSON.parse(event.data).nick;
            if (nick) kiwi.Vue.set(versions.nicks, nick, Date.now());
            else versions.all = Date.now();
        });
        events.addEventListener('error', function () {
            missed = true;
            // Com resposta de erro (site reiniciando) o navegador desiste.
            if (events.readyState === EventSource.CLOSED) {
                setTimeout(watchAvatars, 15000 + Math.random() * 15000);
            }
        });
    }

    // O site devolve a inicial do apelido para quem não tem avatar.
    var avatar = kiwi.require('components/Avatar');
    var methods = avatar && (avatar.m || (avatar.options && avatar.options.m));
    if (methods) {
        methods.hasAvatar = function (props) {
            return !!this.nick(props);
        };
        methods.avatarStyle = function (props) {
            return { 'background-image': 'url("' + avatarURL(this.nick(props)) + '")' };
        };
        watchAvatars();
    }
});
