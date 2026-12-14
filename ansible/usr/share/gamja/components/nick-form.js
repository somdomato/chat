import { html, Component } from "../lib/index.js";

// Diálogos de troca de apelido (Som do Mato).
//
// NickForm: pede o novo apelido. NickPasswordForm: aberto quando o apelido é
// registrado (no Ergo daqui, nick = conta, com nick-reservation strict) —
// pede a senha da conta e faz login via SASL PLAIN na conexão já aberta.

export class NickForm extends Component {
	state = {
		nick: "",
	};

	constructor(props) {
		super(props);

		this.handleInput = this.handleInput.bind(this);
		this.handleSubmit = this.handleSubmit.bind(this);

		if (props.nick) {
			this.state.nick = props.nick;
		}
	}

	handleInput(event) {
		this.setState({ [event.target.name]: event.target.value });
	}

	handleSubmit(event) {
		event.preventDefault();
		this.props.onSubmit(this.state.nick.trim());
	}

	render() {
		let note = null;
		if (this.props.account) {
			note = html`
				<p class="nick-dialog-note">
					Você está autenticado na conta <strong>${this.props.account}</strong>,
					então seu apelido é sempre o nome da conta. Para usar outro, saia
					(Configurações → Desconectar) e entre de novo sem a conta.
				</p>
			`;
		}
		let error = null;
		if (this.props.error) {
			error = html`<p class="error-text" role="alert">${this.props.error}</p>`;
		}

		return html`
			<form onInput=${this.handleInput} onSubmit=${this.handleSubmit}>
				${note}
				<label>
					Novo apelido:<br/>
					<input
						type="text"
						name="nick"
						value=${this.state.nick}
						maxlength=${this.props.maxLength || 32}
						autocomplete="nickname"
						autocapitalize="off"
						spellcheck="false"
						required
						autofocus
					/>
				</label>
				<br/>
				${error}
				<br/>
				<button disabled=${this.props.loading}>
					${this.props.loading ? "Trocando…" : "Trocar"}
				</button>
			</form>
		`;
	}
}

export class NickPasswordForm extends Component {
	state = {
		password: "",
	};

	constructor(props) {
		super(props);

		this.handleInput = this.handleInput.bind(this);
		this.handleSubmit = this.handleSubmit.bind(this);
		this.handleBack = this.handleBack.bind(this);
	}

	handleInput(event) {
		this.setState({ [event.target.name]: event.target.value });
	}

	handleSubmit(event) {
		event.preventDefault();
		this.props.onSubmit(this.state.password);
	}

	handleBack(event) {
		event.preventDefault();
		this.props.onBack();
	}

	render() {
		let error = null;
		if (this.props.error) {
			error = html`<p class="error-text" role="alert">${this.props.error}</p>`;
		}
		let inUse = null;
		if (this.props.inUse) {
			inUse = html`
				<p class="nick-dialog-note">
					Este apelido está conectado agora. Se a conta é sua (por exemplo,
					aberta em outro aparelho), entrar com a senha junta esta aba à
					mesma conta.
				</p>
			`;
		}

		return html`
			<form onInput=${this.handleInput} onSubmit=${this.handleSubmit}>
				<p>
					O apelido <strong>${this.props.nick}</strong> é registrado.
					Se ele é seu, digite a senha da conta para usá-lo.
				</p>
				${inUse}
				<input type="text" name="username" value=${this.props.nick} autocomplete="username" hidden readonly/>
				<label>
					Senha:<br/>
					<input
						type="password"
						name="password"
						value=${this.state.password}
						autocomplete="current-password"
						required
						autofocus
					/>
				</label>
				<br/>
				${error}
				<br/>
				<button disabled=${this.props.loading}>
					${this.props.loading ? "Entrando…" : "Entrar"}
				</button>
				${" "}
				<button type="button" class="nick-dialog-back" onClick=${this.handleBack} disabled=${this.props.loading}>
					Escolher outro apelido
				</button>
			</form>
		`;
	}
}
