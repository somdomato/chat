/*
 * Conexão automática ao #somdomato no The Lounge (modo público).
 *
 * Em modo público o The Lounge sempre abre a tela "Connect" com o
 * formulário de rede, mesmo com tudo pré-preenchido pelo config.js
 * (defaults.join = "#somdomato") — a versão 4.x não tem parâmetro de
 * auto-connect. Este script envia esse formulário sozinho quando ainda não
 * há nenhuma rede, e o The Lounge abre o canal assim que o JOIN termina.
 *
 * É servido pelo próprio The Lounge em /packages/thelounge-theme-somdomato/
 * (campo "files" do package.json) e injetado no index.html pelo nginx
 * (sub_filter em 15-lounge.somdomato.com.conf / podman/nginx.conf), já que
 * a CSP do The Lounge só permite scripts do mesmo domínio.
 */
(function () {
	"use strict";

	var THEME = "thelounge-theme-somdomato";
	var root = document.documentElement;

	// O The Lounge salva todas as configurações no localStorage ("settings")
	// quando o usuário muda qualquer opção, inclusive o tema da época. Quem
	// fez isso antes do tema existir ficaria preso ao "default" para sempre,
	// ignorando o padrão do servidor. Migra uma única vez (marcador abaixo),
	// para ainda respeitar quem escolher outro tema depois. O app já leu as
	// configurações quando este script roda, então recarrega a página uma
	// vez para ele partir do tema certo.
	try {
		var MIGRATED = "sdm-theme-migrated";
		if (!localStorage.getItem(MIGRATED)) {
			localStorage.setItem(MIGRATED, "1");
			var saved = JSON.parse(localStorage.getItem("settings") || "null");
			if (saved && saved.theme === "default") {
				saved.theme = THEME;
				localStorage.setItem("settings", JSON.stringify(saved));
				location.reload();
				return;
			}
		}
	} catch (e) {
		// localStorage indisponível (ex.: iframe com armazenamento bloqueado)
	}
	// Barra lateral (lista de canais) fechada por padrão. O The Lounge guarda
	// a escolha em "thelounge.state.sidebar" toda vez que o usuário abre ou
	// fecha a barra; só fechamos se ele nunca escolheu. O app já leu esse
	// valor quando este script roda, então fechamos pelo próprio botão
	// (button.lt), o que também grava "false" para as próximas visitas.
	var closeSidebar = false;
	try {
		closeSidebar = localStorage.getItem("thelounge.state.sidebar") === null;
	} catch (e) {
		closeSidebar = true;
	}
	// No celular (<= 768px, mobileViewportPixels do The Lounge) a barra já
	// começa fechada e vira gaveta; não mexemos para não fechá-la quando o
	// usuário abrir.
	if (window.innerWidth <= 768) {
		closeSidebar = false;
	}

	function maybeCloseSidebar() {
		if (!closeSidebar) {
			return;
		}
		var viewport = document.getElementById("viewport");
		if (!viewport || !viewport.classList.contains("menu-open")) {
			return;
		}
		var toggle = document.querySelector("#viewport button.lt");
		if (toggle) {
			closeSidebar = false;
			toggle.click();
		}
	}

	var submitted = typeof WeakSet === "function" ? new WeakSet() : null;
	var fallbackTimer = null;

	// Enquanto conecta, o tema esconde o formulário e mostra "Conectando…"
	// (classe .sdm-autoconnecting em theme.css). Se nada acontecer em 15s,
	// devolve o formulário para o usuário não ficar preso numa tela vazia.
	root.classList.add("sdm-autoconnecting");
	fallbackTimer = setTimeout(stop, 15000);

	function stop() {
		// Só fecha a barra na abertura; depois disso a escolha é do usuário.
		closeSidebar = false;
		root.classList.remove("sdm-autoconnecting");
		if (fallbackTimer) {
			clearTimeout(fallbackTimer);
			fallbackTimer = null;
		}
	}

	function hasNetwork() {
		return !!document.querySelector("#sidebar .network");
	}

	function tick() {
		maybeCloseSidebar();

		if (hasNetwork()) {
			stop();
			return;
		}

		var form = document.querySelector("#connect form");
		if (!form || (submitted && submitted.has(form))) {
			return;
		}

		var button = form.querySelector('button[type="submit"]');
		if (!button || button.disabled) {
			return;
		}

		if (submitted) {
			submitted.add(form);
		}
		button.click();
	}

	new MutationObserver(tick).observe(root, { childList: true, subtree: true });
	tick();
})();
