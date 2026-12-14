package main

import (
	"strings"
	"sync"
)

// Roster acompanha quem está no canal e com quais modos de prefixo
// (~ owner, & admin, @ op, % halfop, + voice), para o bot saber quem pode
// usar os comandos de administração. É alimentado pela sessão IRC (NAMES,
// JOIN, PART, KICK, QUIT, NICK, MODE) e consultado pelo Bot — por isso o
// mutex: as duas pontas rodam em goroutines diferentes.
//
// Não confiamos em nada que venha no texto da mensagem: o status de op é o
// que o próprio servidor anunciou para aquele nick. No Ergo, op/owner só se
// ganha por ChanServ (AMODE/fundador) ou por outro op, ou seja, por quem tem
// conta e permissão no canal.
type Roster struct {
	mu       sync.Mutex
	members  map[string]string // nick em minúsculas → letras de modo (ex.: "qo")
	modes    string            // letras de prefixo em ordem de poder, ex.: "qaohv"
	prefixes string            // símbolos correspondentes, ex.: "~&@%+"
	chanA    string            // CHANMODES tipo A (listas: sempre têm parâmetro)
	chanB    string            // tipo B (sempre têm parâmetro)
	chanC    string            // tipo C (parâmetro só ao ligar)
	inNames  bool              // recebendo um RPL_NAMREPLY em andamento
}

func NewRoster() *Roster {
	r := &Roster{members: map[string]string{}}
	r.SetPrefix("(qaohv)~&@%+") // padrão do Ergo, até o 005 chegar
	r.SetChanModes("beI,k,fl,")
	return r
}

// SetPrefix lê o valor do ISUPPORT PREFIX, ex.: "(qaohv)~&@%+".
func (r *Roster) SetPrefix(v string) {
	if !strings.HasPrefix(v, "(") {
		return
	}
	modes, syms, ok := strings.Cut(v[1:], ")")
	if !ok || len(modes) != len(syms) {
		return
	}
	r.mu.Lock()
	r.modes, r.prefixes = modes, syms
	r.mu.Unlock()
}

// SetChanModes lê o valor do ISUPPORT CHANMODES, ex.: "Ibe,k,fl,CEMRUimnstu".
func (r *Roster) SetChanModes(v string) {
	parts := strings.Split(v, ",")
	for len(parts) < 4 {
		parts = append(parts, "")
	}
	r.mu.Lock()
	r.chanA, r.chanB, r.chanC = parts[0], parts[1], parts[2]
	r.mu.Unlock()
}

// Reset esvazia a lista (o bot entrou de novo no canal ou caiu).
func (r *Roster) Reset() {
	r.mu.Lock()
	r.members = map[string]string{}
	r.inNames = false
	r.mu.Unlock()
}

// Names processa a lista de um RPL_NAMREPLY (353). Uma lista nova (o
// primeiro 353 depois de um 366) substitui a anterior.
func (r *Roster) Names(list string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.inNames {
		r.members = map[string]string{}
		r.inNames = true
	}
	for _, tok := range strings.Fields(list) {
		var modes []byte
		for tok != "" {
			i := strings.IndexByte(r.prefixes, tok[0])
			if i < 0 {
				break
			}
			modes = append(modes, r.modes[i])
			tok = tok[1:]
		}
		if n, _, _ := strings.Cut(tok, "!"); n != "" { // userhost-in-names
			r.members[strings.ToLower(n)] = string(modes)
		}
	}
}

// EndNames trata o RPL_ENDOFNAMES (366).
func (r *Roster) EndNames() {
	r.mu.Lock()
	r.inNames = false
	r.mu.Unlock()
}

func (r *Roster) Join(nick string) {
	r.mu.Lock()
	if _, ok := r.members[strings.ToLower(nick)]; !ok {
		r.members[strings.ToLower(nick)] = ""
	}
	r.mu.Unlock()
}

func (r *Roster) Part(nick string) {
	r.mu.Lock()
	delete(r.members, strings.ToLower(nick))
	r.mu.Unlock()
}

func (r *Roster) Rename(old, nw string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.members[strings.ToLower(old)]
	if !ok {
		return
	}
	delete(r.members, strings.ToLower(old))
	r.members[strings.ToLower(nw)] = m
}

// Mode aplica um MODE de canal: params[0] é a string de modos ("+o-v") e o
// resto são os argumentos, consumidos na ordem conforme o tipo de cada modo.
func (r *Roster) Mode(params []string) {
	if len(params) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	args := params[1:]
	next := func() string {
		if len(args) == 0 {
			return ""
		}
		a := args[0]
		args = args[1:]
		return a
	}
	adding := true
	for _, c := range params[0] {
		switch {
		case c == '+':
			adding = true
		case c == '-':
			adding = false
		case strings.ContainsRune(r.modes, c):
			nick := strings.ToLower(next())
			cur, ok := r.members[nick]
			if !ok {
				continue
			}
			cur = strings.ReplaceAll(cur, string(c), "")
			if adding {
				cur += string(c)
			}
			r.members[nick] = cur
		case strings.ContainsRune(r.chanA, c), strings.ContainsRune(r.chanB, c):
			next()
		case strings.ContainsRune(r.chanC, c):
			if adding {
				next()
			}
		}
	}
}

// IsOp diz se o nick está no canal com op ou acima (op, admin, owner —
// qualquer prefixo igual ou mais forte que "o" na ordem do PREFIX).
func (r *Roster) IsOp(nick string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.members[strings.ToLower(nick)]
	if !ok {
		return false
	}
	limit := strings.IndexByte(r.modes, 'o')
	if limit < 0 {
		return false
	}
	for _, c := range m {
		if i := strings.IndexRune(r.modes, c); i >= 0 && i <= limit {
			return true
		}
	}
	return false
}
