// Conta do site (Som do Mato): quem entrou em somdomato.com entra no chat com a
// mesma conta, e os avatares vêm de lá. A URL do site fica em config.json
// ("conta": { "url": … }); sem ela, nada disto é usado.

let siteURL = null;

export function setup(config) {
	siteURL = config && typeof config.url === "string" ? config.url.replace(/\/+$/, "") : null;
}

/**
 * Pede ao site um token de login. Devolve { account, token }, ou null para
 * visitantes (e se o site não responder: o chat nunca depende dele).
 */
export async function fetchLogin() {
	if (!siteURL) {
		return null;
	}
	try {
		let resp = await fetch(siteURL + "/conta/chat-token", {
			credentials: "include",
			signal: AbortSignal.timeout(5000),
		});
		return resp.status === 200 ? await resp.json() : null;
	} catch (err) {
		console.warn("Conta do site indisponível:", err);
		return null;
	}
}

/**
 * Informa ao site o apelido em uso, para o painel de acessos. Falhas são
 * ignoradas: o chat nunca depende do site.
 */
export function reportNick(nick) {
	if (!siteURL || !nick) {
		return;
	}
	fetch(siteURL + "/track/nick", {
		method: "POST",
		credentials: "include",
		body: new URLSearchParams({ nick }),
		signal: AbortSignal.timeout(5000),
	}).catch(() => {});
}

export function avatarURL(nick) {
	return siteURL ? siteURL + "/avatar/" + encodeURIComponent(nick) : null;
}
