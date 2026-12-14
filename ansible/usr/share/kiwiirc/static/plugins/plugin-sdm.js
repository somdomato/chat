// Plugin KiwiIRC da Rádio Som do Mato.
//
// 1) Esconde entradas/saídas e trocas de nick do canal que chegam pelo histórico do Ergo.
//    Ao entrar, o KiwiIRC pede CHATHISTORY; como ele não negocia
//    draft/event-playback, o Ergo converte JOIN/PART/QUIT/NICK em PRIVMSGs do
//    "HistServ" ("x joined the channel", "x quit (...)", "x changed nick to y"). Esses não são
//    eventos de join reais, então "show_joinparts"/"show_nick_changes: false" não os pegam.
// 2) Traduz o separador de data da lista de mensagens ("Sun Dec 13 2026"),
//    que o KiwiIRC monta com Date#toDateString() fixo em inglês.
kiwi.plugin('sdm', function (kiwi) {
    var HIST_TRAFFIC = /^\S+ (joined the channel|left the channel|quit|changed nick to)(\s|$)/;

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
});
