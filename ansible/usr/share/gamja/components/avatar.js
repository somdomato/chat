import { html } from "../lib/index.js";
import { avatarURL } from "../lib/conta.js";

// Avatar do site (Som do Mato). O site devolve a inicial do apelido para quem
// não tem um, então não há caso de imagem quebrada a tratar.
export default function Avatar({ nick }) {
	let src = avatarURL(nick);
	if (!src) {
		return null;
	}
	return html`<img class="avatar" src=${src} alt="" width="20" height="20" loading="lazy"/>`;
}
