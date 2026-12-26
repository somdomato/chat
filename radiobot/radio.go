package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Cliente da API pública do site da rádio (repo somdomato/somdomato, api/
// internal/httpserver/public.go). Usa só as rotas que o próprio site usa:
//
//	GET  /api/now-playing?genre=X  → JSON {now, next}
//	GET  /pedidos/buscar?q=X       → fragmento HTML (<li id="song-N">…)
//	POST /pedidos/solicitar        → fragmento HTML (RequestFeedback)
//
// Busca e pedido devolvem HTML (são fragmentos HTMX), então o parsing abaixo
// é deliberadamente tolerante: procura só o id "song-N" e o texto dos <p>,
// ignorando classes e estrutura. Se o site ganhar rotas JSON equivalentes,
// troque aqui — o resto do bot só conhece a interface Radio.

type Song struct {
	ID      int64
	Title   string
	Artist  string
	SongURL string // caminho relativo no site, ex.: /artistas/x/250
}

func (s Song) String() string {
	if s.Artist == "" {
		return s.Title
	}
	return s.Title + " — " + s.Artist
}

type NowPlaying struct {
	Now  Song
	Next *Song
	// RequestedBy é quem pediu a música logado no site ("" se não se sabe).
	RequestedBy string
	// Requested: a música no ar veio de um pedido, mesmo que anônimo.
	Requested bool
}

type RequestResult struct {
	OK      bool
	Message string
}

// ErrRateLimited: o site limita POST /pedidos/solicitar a 10/min por IP, e
// todos os pedidos do IRC saem do mesmo IP (o do bot).
var ErrRateLimited = errors.New("limite de pedidos do site atingido")

type Radio interface {
	NowPlaying(ctx context.Context, genre string) (NowPlaying, error)
	Search(ctx context.Context, query string) ([]Song, error)
	Request(ctx context.Context, songID int64) (RequestResult, error)
}

type radioClient struct {
	base string
	http *http.Client
}

func newRadioClient(base string) *radioClient {
	return &radioClient{base: base, http: &http.Client{Timeout: 15 * time.Second}}
}

const userAgent = "SomDoMato-RadioBot/1.0 (+https://chat.somdomato.com)"

// get faz um GET com retentativa curta: um deploy do site derruba a API por
// ~1s e o nginx responde 502 nesse intervalo (visto em 14/dez/2026). Só GET —
// POST /pedidos/solicitar não é idempotente e nunca é repetido.
func (c *radioClient) get(ctx context.Context, u string) ([]byte, int, error) {
	delays := []time.Duration{0, 1 * time.Second, 3 * time.Second}
	var (
		body   []byte
		status int
		err    error
	)
	for _, d := range delays {
		if d > 0 {
			select {
			case <-ctx.Done():
				return nil, 0, ctx.Err()
			case <-time.After(d):
			}
		}
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if rerr != nil {
			return nil, 0, rerr
		}
		body, status, err = c.do(req)
		if ctx.Err() != nil || !retryable(status, err) {
			break
		}
	}
	return body, status, err
}

func retryable(status int, err error) bool {
	if err != nil {
		return true
	}
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

func (c *radioClient) do(req *http.Request) ([]byte, int, error) {
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return body, resp.StatusCode, err
}

func (c *radioClient) NowPlaying(ctx context.Context, genre string) (NowPlaying, error) {
	u := c.base + "/api/now-playing"
	if genre != "" {
		u += "?genre=" + url.QueryEscape(genre)
	}
	body, status, err := c.get(ctx, u)
	if err != nil {
		return NowPlaying{}, err
	}
	if status != http.StatusOK {
		return NowPlaying{}, fmt.Errorf("now-playing: HTTP %d", status)
	}
	var raw struct {
		Now struct {
			ID          int64  `json:"id"`
			Title       string `json:"title"`
			Artist      string `json:"artist"`
			SongURL     string `json:"songUrl"`
			RequestedBy string `json:"requestedBy"`
			Requested   bool   `json:"requested"`
		} `json:"now"`
		Next *struct {
			Title  string `json:"title"`
			Artist string `json:"artist"`
		} `json:"next"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return NowPlaying{}, fmt.Errorf("now-playing: JSON inválido: %w", err)
	}
	np := NowPlaying{Now: Song{ID: raw.Now.ID, Title: raw.Now.Title, Artist: raw.Now.Artist, SongURL: raw.Now.SongURL}, RequestedBy: raw.Now.RequestedBy, Requested: raw.Now.Requested}
	if raw.Next != nil && raw.Next.Title != "" {
		np.Next = &Song{Title: raw.Next.Title, Artist: raw.Next.Artist}
	}
	return np, nil
}

func (c *radioClient) Search(ctx context.Context, query string) ([]Song, error) {
	u := c.base + "/pedidos/buscar?q=" + url.QueryEscape(query)
	body, status, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("busca: HTTP %d", status)
	}
	return parseSearchHTML(string(body)), nil
}

func (c *radioClient) Request(ctx context.Context, songID int64) (RequestResult, error) {
	// CSRF do site é "double-submit cookie": basta o mesmo valor aleatório
	// no cookie sdm_csrf e no campo csrf_token (ver requireCSRF no site).
	token := randomHex(32)
	form := url.Values{"song_id": {strconv.FormatInt(songID, 10)}, "csrf_token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/pedidos/solicitar", strings.NewReader(form.Encode()))
	if err != nil {
		return RequestResult{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "sdm_csrf", Value: token})

	body, status, err := c.do(req)
	if err != nil {
		return RequestResult{}, err
	}
	switch status {
	case http.StatusOK:
		return parseRequestHTML(string(body)), nil
	case http.StatusTooManyRequests:
		return RequestResult{}, ErrRateLimited
	case http.StatusBadRequest:
		return RequestResult{OK: false, Message: "Música inválida."}, nil
	default:
		return RequestResult{}, fmt.Errorf("pedido: HTTP %d", status)
	}
}

var (
	reSongID    = regexp.MustCompile(`id="song-(\d+)"`)
	reParagraph = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	reLi        = regexp.MustCompile(`(?s)<li([^>]*)>(.*?)</li>`)
	reTag       = regexp.MustCompile(`<[^>]*>`)
)

func textOf(fragment string) string {
	return strings.Join(strings.Fields(html.UnescapeString(reTag.ReplaceAllString(fragment, ""))), " ")
}

// parseSearchHTML lê os <li id="song-N"> de SearchResultRow: o primeiro <p>
// é o título e o segundo o artista. "Nenhuma música encontrada" (sem
// song-N) resulta em lista vazia.
func parseSearchHTML(body string) []Song {
	var songs []Song
	for _, chunk := range strings.Split(body, "<li")[1:] {
		idm := reSongID.FindStringSubmatch(chunk)
		if idm == nil {
			continue
		}
		id, err := strconv.ParseInt(idm[1], 10, 64)
		if err != nil {
			continue
		}
		ps := reParagraph.FindAllStringSubmatch(chunk, 2)
		if len(ps) == 0 {
			continue
		}
		s := Song{ID: id, Title: textOf(ps[0][1])}
		if len(ps) > 1 {
			s.Artist = textOf(ps[1][1])
		}
		songs = append(songs, s)
	}
	return songs
}

// parseRequestHTML lê RequestFeedback: <li class="… text-brand-300">msg</li>
// em sucesso, "text-red-400" em recusa (repetição, erro…).
func parseRequestHTML(body string) RequestResult {
	m := reLi.FindStringSubmatch(body)
	if m == nil {
		msg := textOf(body)
		return RequestResult{OK: strings.Contains(strings.ToLower(msg), "adicionado"), Message: msg}
	}
	attrs, msg := m[1], textOf(m[2])
	ok := !strings.Contains(attrs, "red") && (strings.Contains(attrs, "brand") || strings.Contains(strings.ToLower(msg), "adicionado"))
	return RequestResult{OK: ok, Message: msg}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
