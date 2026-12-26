package api

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const prefix = "/api/device/v1"

// Link is what the computer keeps about its server.
type Link struct {
	URL      string   `json:"url"`
	CA       string   `json:"ca"`      // SHA-256 of the server's certificate authority
	TLS      string   `json:"tls"`     // SHA-256 of the server's own TLS authority, when it isn't publicly trusted
	AnyCert  bool     `json:"anyCert"` // accept any TLS certificate; signed answers still prove the server
	DeviceID string   `json:"deviceId"`
	Key      []byte   `json:"key"` // EC private key; the file it is in only opens for Windows itself
	Cert     string   `json:"cert"`
	Chain    []string `json:"chain"`
	// ContactAt is the server's time at the last verified answer, in seconds.
	ContactAt int64 `json:"contactAt"`
}

var (
	// ErrRevoked means that a parent removed this computer: it must let go.
	ErrRevoked = errors.New("this computer was removed from the server")
	// ErrPending and ErrRejected mean that the server doesn't accept the computer for now.
	ErrPending  = errors.New("reconnect_pending")
	ErrRejected = errors.New("cert_rejected")
)

// Refused is an answer the server signed that says no.
type Refused struct {
	Code   int
	Detail string
	Body   []byte
}

func (e *Refused) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Code, e.Detail) }

// IsCode reports whether err is a refusal with this status.
func IsCode(err error, code int) bool {
	var r *Refused
	return errors.As(err, &r) && r.Code == code
}

type Client struct {
	Info func() Info
	// Save keeps a changed link. Contact tells the time of every verified answer.
	Save    func(Link)
	Contact func(server time.Time)

	mu       sync.Mutex // guards what follows
	link     Link
	http     *http.Client
	identity *x509.Certificate
	auth     sync.Mutex // one sign-in at a time
	token    string
	expires  time.Time
	shake    Handshake
	cooldown cooldown

	socket       *websocket.Conn  // the open one, which also takes live pictures
	answers      chan FrameAnswer // to live pictures sent over it
	takesTiles   bool             // what the last signed answer said
	picturesOver time.Time        // until when they may go there
}

const (
	// signedEvery is how often a live picture goes as a request, because only that answer is signed.
	signedEvery = 10 * time.Second
	// socketBytes is below the 1 MiB that the server takes in one message.
	socketBytes = 1_000_000
)

// New makes a client. save and contact may be nil.
func New(l Link, info func() Info, save func(Link), contact func(time.Time)) *Client {
	c := &Client{Info: info, Save: save, Contact: contact}
	c.Use(l)
	return c
}

// Use changes the server address, a pin or a trust setting.
func (c *Client) Use(l Link) {
	pin := Fingerprint(l.TLS)
	conf := &tls.Config{}
	if l.AnyCert || pin != "" {
		// Who the server is, is proven by its signed answers; this decides only which TLS
		// certificate may carry them.
		conf.InsecureSkipVerify = true
		conf.VerifyConnection = func(cs tls.ConnectionState) error {
			if l.AnyCert || pinned(cs.PeerCertificates, pin) {
				return nil
			}
			pool := x509.NewCertPool()
			for _, x := range cs.PeerCertificates[1:] {
				pool.AddCert(x)
			}
			_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{DNSName: cs.ServerName, Intermediates: pool})
			return err
		}
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = conf
	c.mu.Lock()
	defer c.mu.Unlock()
	c.link, c.http, c.identity = l, &http.Client{Transport: t}, nil
	c.token = ""
	c.cooldown.reset()
}

// pinned: each certificate up to the pinned one must be signed by the next, or anyone could append it.
func pinned(chain []*x509.Certificate, pin string) bool {
	for i, x := range chain {
		if SHA256(x.Raw) == pin {
			return true
		}
		if i+1 == len(chain) || !signedBy(x, chain[i+1]) {
			return false
		}
	}
	return false
}

func (c *Client) Link() Link {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.link
}

func (c *Client) keep(change func(*Link)) {
	c.mu.Lock()
	change(&c.link)
	l := c.link
	c.mu.Unlock()
	if c.Save != nil {
		c.Save(l)
	}
}

// Handshake is what the server said last about the two versions.
func (c *Client) Handshake() Handshake {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.shake
}

func (c *Client) note(h Handshake) {
	c.mu.Lock()
	c.shake = h
	c.mu.Unlock()
}

func random() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type hashing struct {
	w io.Writer
	h hash.Hash
}

func (h hashing) Write(p []byte) (int, error) { h.h.Write(p); return h.w.Write(p) }

// exchange is one request with its signed answer checked. A success goes to sink when there is one;
// the caller must throw that away on an error.
func (c *Client) exchange(ctx context.Context, method, path string, body []byte, kind, bearer string, sink io.Writer) (int, []byte, error) {
	c.mu.Lock()
	l, client := c.link, c.http
	c.mu.Unlock()
	if l.URL == "" {
		return 0, nil, errors.New("not set up")
	}
	limit := 45 * time.Second
	if sink != nil {
		limit = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(l.URL, "/")+prefix+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	nonce := random()
	req.Header.Set("X-Request-Nonce", nonce)
	if kind != "" && body != nil {
		req.Header.Set("Content-Type", kind)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	sent := time.Now()
	if !c.cooldown.allows(sent) {
		return 0, nil, errors.New("the server could not be reached; the next try waits")
	}
	res, err := client.Do(req)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			c.cooldown.failed(time.Now())
		}
		return 0, nil, err
	}
	defer res.Body.Close()
	// Only a signed answer is the server's; another comes from what stands in front of it.
	switch {
	case res.Header.Get("X-Themis-Signature") != "":
		c.cooldown.answered(sent)
	case res.StatusCode == http.StatusTooEarly || res.StatusCode == http.StatusTooManyRequests:
		wait, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		c.cooldown.slower(time.Now(), time.Duration(wait)*time.Second)
		return 0, nil, fmt.Errorf("asked to slow down (HTTP %d)", res.StatusCode)
	default:
		c.cooldown.failed(time.Now())
	}
	sum := sha256.New()
	var buf bytes.Buffer
	var to io.Writer = &buf
	if sink != nil && res.StatusCode < 300 {
		to = sink
	}
	if _, err := io.Copy(hashing{to, sum}, res.Body); err != nil {
		return 0, nil, err
	}
	sig, at := res.Header.Get("X-Themis-Signature"), res.Header.Get("X-Themis-Time")
	if sig == "" {
		// A reverse proxy answers for a stopped server; that is no answer, not a wrong one.
		if res.StatusCode >= 500 {
			return 0, nil, fmt.Errorf("the server can't be reached (HTTP %d)", res.StatusCode)
		}
		return 0, nil, untrusted("it is not signed")
	}
	// Behind a proxy with a path of its own, the server only sees and signs what follows it.
	signed := req.URL.Path[strings.Index(req.URL.Path, prefix):]
	if err := c.verify(ctx, client, l, method, signed, hex.EncodeToString(sum.Sum(nil)), nonce, at, sig); err != nil {
		return 0, nil, err
	}
	if t, err := strconv.ParseInt(at, 10, 64); err == nil {
		c.mu.Lock()
		c.link.ContactAt = t
		c.mu.Unlock()
		if c.Contact != nil {
			c.Contact(time.Unix(t, 0))
		}
	}
	return res.StatusCode, buf.Bytes(), nil
}

// verify needs no clock: the nonce makes an answer fresh.
func (c *Client) verify(ctx context.Context, client *http.Client, l Link, method, path, sum, nonce, at, sig string) error {
	c.mu.Lock()
	known := c.identity
	c.mu.Unlock()
	if known == nil {
		known, _ = Identity(decode(l.Chain), l.CA)
	}
	if known != nil && Check(known, method, path, sum, nonce, at, sig) == nil {
		c.mu.Lock()
		c.identity = known
		c.mu.Unlock()
		return nil
	}
	// The server's certificate was renewed, or its authority replaced: ask for the new chain.
	chain, err := chainOf(ctx, client, l.URL)
	if err != nil {
		return err
	}
	ders := decode(chain)
	fresh, err := Identity(ders, l.CA)
	if err != nil {
		return err
	}
	if err := Check(fresh, method, path, sum, nonce, at, sig); err != nil {
		return err
	}
	c.mu.Lock()
	c.identity = fresh
	c.mu.Unlock()
	c.keep(func(l *Link) {
		l.Chain = chain
		// After a change of authority, follow the old one's signature over to the new one.
		if len(ders) > 1 {
			if ca, err := x509.ParseCertificate(ders[1]); err == nil && signedBy(fresh, ca) {
				l.CA = SHA256(ca.Raw)
			}
		}
	})
	return nil
}

func chainOf(ctx context.Context, client *http.Client, base string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+prefix+"/server-identity", nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var chain []string
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&chain); err != nil {
		return nil, untrusted("there is no Themis server at this address")
	}
	return chain, nil
}

func decode(chain []string) [][]byte {
	var out [][]byte
	for _, s := range chain {
		b, _ := base64.StdEncoding.DecodeString(s)
		out = append(out, b)
	}
	return out
}

func refused(code int, body []byte) error {
	var p struct{ Detail string }
	if json.Unmarshal(body, &p) != nil || p.Detail == "" {
		p.Detail = string(body[:min(len(body), 300)])
	}
	return &Refused{code, p.Detail, body}
}

// call is one signed-in request.
func (c *Client) call(ctx context.Context, method, path string, body []byte, kind string, sink io.Writer) ([]byte, error) {
	for again := false; ; again = true {
		tok, err := c.bearer(ctx)
		if err != nil {
			return nil, err
		}
		code, answer, err := c.exchange(ctx, method, path, body, kind, tok, sink)
		if err != nil {
			return nil, err
		}
		if code == http.StatusUnauthorized && !again {
			c.auth.Lock()
			if c.token == tok {
				c.token = ""
			}
			c.auth.Unlock()
			continue
		}
		if code > 299 {
			return nil, refused(code, answer)
		}
		return answer, nil
	}
}

func (c *Client) json(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = b
	}
	answer, err := c.call(ctx, method, path, body, "application/json", nil)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(answer, out)
}

// --- Setting up and signing in ---------------------------------------------------------------

type identity struct {
	DeviceID    string   `json:"deviceId"`
	Certificate string   `json:"certificate"`
	CA          string   `json:"ca"`
	ServerChain []string `json:"serverChain"`
}

func (c *Client) take(id identity, key []byte) {
	ca, _ := base64.StdEncoding.DecodeString(id.CA)
	c.mu.Lock()
	c.identity = nil
	c.mu.Unlock()
	c.keep(func(l *Link) {
		l.DeviceID, l.Cert, l.Chain, l.CA, l.Key = id.DeviceID, id.Certificate, id.ServerChain, SHA256(ca), key
	})
}

func request(key *ecdsa.PrivateKey) (string, error) {
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "device"}}, key)
	return base64.StdEncoding.EncodeToString(der), err
}

// Enroll sets this computer up with a one-time ticket. With a fingerprint of the server's authority
// in the link the server must prove itself; without one the first answer is trusted.
func (c *Client) Enroll(ctx context.Context, ticket string) error {
	l := c.Link()
	if l.CA == "" {
		c.mu.Lock()
		client := c.http
		c.mu.Unlock()
		chain, err := chainOf(ctx, client, l.URL)
		if err != nil {
			return err
		}
		if len(chain) < 2 {
			return untrusted("it sent no authority")
		}
		c.mu.Lock()
		c.link.CA = SHA256(decode(chain)[1])
		c.mu.Unlock()
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	csr, err := request(key)
	if err != nil {
		return err
	}
	raw, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{"token": ticket, "csr": csr, "info": c.Info()})
	code, answer, err := c.exchange(ctx, http.MethodPost, "/enroll", body, "application/json", "", nil)
	if err != nil {
		return err
	}
	if code > 299 {
		return refused(code, answer)
	}
	var id identity
	if err := json.Unmarshal(answer, &id); err != nil {
		return err
	}
	c.take(id, raw)
	return nil
}

type session struct {
	Nonce     string     `json:"nonce"`
	Token     string     `json:"token"`
	ExpiresAt *time.Time `json:"expiresAt"`
	RenewCert bool       `json:"renewCert"`
	Handshake Handshake  `json:"handshake"`
}

func (c *Client) session(ctx context.Context, key *ecdsa.PrivateKey, nonce string) (int, []byte, error) {
	in := map[string]any{"certificate": c.Link().Cert, "info": c.Info()}
	if nonce != "" {
		sum := sha256.Sum256([]byte(nonce))
		sig, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
		if err != nil {
			return 0, nil, err
		}
		in["nonce"], in["signature"] = nonce, base64.StdEncoding.EncodeToString(sig)
	}
	body, _ := json.Marshal(in)
	return c.exchange(ctx, http.MethodPost, "/session", body, "application/json", "", nil)
}

func (c *Client) bearer(ctx context.Context) (string, error) {
	c.auth.Lock()
	defer c.auth.Unlock()
	if c.token != "" && time.Now().Before(c.expires.Add(-time.Minute)) {
		return c.token, nil
	}
	l := c.Link()
	if l.Cert == "" {
		return "", errors.New("not set up")
	}
	key, err := x509.ParseECPrivateKey(l.Key)
	if err != nil {
		return "", err
	}
	code, answer, err := c.session(ctx, key, "")
	if err == nil && code == http.StatusConflict {
		// The server lost this computer (restored from an old backup): prove the key and ask back in.
		code, answer, err = c.session(ctx, key, strconv.FormatInt(c.Link().ContactAt, 10))
	}
	if err != nil {
		return "", err
	}
	switch {
	case code == http.StatusForbidden:
		return "", ErrRevoked
	case code == http.StatusConflict:
		return "", ErrPending
	case code == http.StatusUnauthorized:
		return "", ErrRejected
	case code > 299:
		return "", refused(code, answer)
	}
	var s session
	if err := json.Unmarshal(answer, &s); err != nil {
		return "", err
	}
	code, answer, err = c.session(ctx, key, s.Nonce)
	if err != nil {
		return "", err
	}
	if code == http.StatusForbidden {
		return "", ErrRevoked
	}
	if code > 299 {
		return "", refused(code, answer)
	}
	s = session{}
	if err := json.Unmarshal(answer, &s); err != nil {
		return "", err
	}
	c.token, c.expires = s.Token, time.Now().Add(5*time.Minute)
	if s.ExpiresAt != nil {
		c.expires = *s.ExpiresAt
	}
	c.note(s.Handshake)
	if s.RenewCert {
		_ = c.renew(ctx, key, l.Cert) // tried again at the next sign-in
	}
	return c.token, nil
}

func (c *Client) renew(ctx context.Context, key *ecdsa.PrivateKey, cert string) error {
	csr, err := request(key)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]string{"certificate": cert, "csr": csr})
	code, answer, err := c.exchange(ctx, http.MethodPost, "/cert/renew", body, "application/json", c.token, nil)
	if err != nil {
		return err
	}
	if code > 299 {
		return refused(code, answer)
	}
	var id identity
	if err := json.Unmarshal(answer, &id); err != nil {
		return err
	}
	c.take(id, c.Link().Key)
	return nil
}

// Try signs in with another address for the same server and keeps it if that works.
func (c *Client) Try(ctx context.Context, address string) error {
	old := c.Link()
	next := old
	next.URL = address
	c.Use(next)
	_, err := c.bearer(ctx)
	// "Waiting for approval" came from the right server, so its address is kept.
	if err != nil && !errors.Is(err, ErrPending) && !errors.Is(err, ErrRejected) {
		c.Use(old)
		return err
	}
	c.keep(func(*Link) {})
	return err
}

// --- The device API ---------------------------------------------------------------------------

func (c *Client) Checkin(ctx context.Context, s Status) (CheckinResult, error) {
	var r CheckinResult
	err := c.json(ctx, http.MethodPost, "/checkin", s, &r)
	if err == nil {
		c.note(r.Handshake)
	}
	return r, err
}

// Bundle is the rules as the server sent them, for the rules package to read.
func (c *Client) Bundle(ctx context.Context) ([]byte, error) {
	return c.call(ctx, http.MethodGet, "/bundle", nil, "", nil)
}

func (c *Client) List(ctx context.Context, hash string, w io.Writer) error {
	_, err := c.call(ctx, http.MethodGet, "/lists/"+url.PathEscape(hash), nil, "", w)
	return err
}

func (c *Client) Shared(ctx context.Context) (Shared, error) {
	var s Shared
	return s, c.json(ctx, http.MethodGet, "/shared", nil, &s)
}

func (c *Client) PutLedger(ctx context.Context, entries any) error {
	return c.json(ctx, http.MethodPost, "/ledger", map[string]any{"entries": entries}, nil)
}

func (c *Client) PutEvents(ctx context.Context, events []Event) (rejected int, err error) {
	var r struct{ Rejected int }
	return r.Rejected, c.json(ctx, http.MethodPost, "/events", map[string]any{"events": events}, &r)
}

func (c *Client) PutNow(ctx context.Context, n Now) error {
	return c.json(ctx, http.MethodPut, "/now", n, nil)
}

func (c *Client) PutTemp(ctx context.Context, window any) error {
	return c.json(ctx, http.MethodPut, "/temp-windows", window, nil)
}

func (c *Client) EndTemp(ctx context.Context, id string) error {
	return c.json(ctx, http.MethodDelete, "/temp-windows/"+url.PathEscape(id), nil, nil)
}

func (c *Client) PutCredential(ctx context.Context, child, kind, hash string) error {
	return c.json(ctx, http.MethodPut, "/children/"+url.PathEscape(child)+"/credential", map[string]string{"kind": kind, "hash": hash}, nil)
}

// CheckSecret asks whether a child's sign-in, or the device PIN with no child, is right by what the server knows now.
func (c *Client) CheckSecret(ctx context.Context, child, secret string) (bool, error) {
	var out struct {
		OK bool `json:"ok"`
	}
	err := c.json(ctx, http.MethodPost, "/sign-in/check", map[string]string{"childId": child, "secret": secret}, &out)
	return out.OK && err == nil, err
}

func (c *Client) GamePreview(ctx context.Context, id string) ([]byte, error) {
	return c.call(ctx, http.MethodGet, "/custom-games/"+url.PathEscape(id)+"/preview", nil, "", nil)
}

func (c *Client) Avatar(ctx context.Context, child string) ([]byte, error) {
	return c.call(ctx, http.MethodGet, "/children/"+url.PathEscape(child)+"/avatar", nil, "", nil)
}

// Logo is the server's own logo.
func (c *Client) Logo(ctx context.Context) ([]byte, error) {
	return c.call(ctx, http.MethodGet, "/logo", nil, "", nil)
}

// BrandPicture is the server's own "wordmark" or "background".
func (c *Client) BrandPicture(ctx context.Context, kind string) ([]byte, error) {
	return c.call(ctx, http.MethodGet, "/branding/"+kind, nil, "", nil)
}

// PutApps sends the list of apps and returns those whose icon the server still needs.
func (c *Client) PutApps(ctx context.Context, apps []InstalledApp) ([]string, error) {
	var r struct{ MissingIcons []string }
	return r.MissingIcons, c.json(ctx, http.MethodPut, "/apps", map[string]any{"apps": apps}, &r)
}

func (c *Client) PutIcon(ctx context.Context, id string, png []byte) error {
	_, err := c.call(ctx, http.MethodPut, "/apps/"+url.PathEscape(id)+"/icon", png, "image/png", nil)
	return err
}

func (c *Client) Commands(ctx context.Context) ([]Command, error) {
	var out []Command
	return out, c.json(ctx, http.MethodGet, "/commands", nil, &out)
}

func (c *Client) CommandResult(ctx context.Context, id string, ok bool, result any) error {
	return c.json(ctx, http.MethodPost, "/commands/"+url.PathEscape(id)+"/result", map[string]any{"ok": ok, "result": result}, nil)
}

func (c *Client) Screenshot(ctx context.Context, command string, jpeg []byte) (string, error) {
	var r struct{ ID string }
	answer, err := c.call(ctx, http.MethodPost, "/screenshots?command="+url.QueryEscape(command), jpeg, "image/jpeg", nil)
	if err == nil {
		err = json.Unmarshal(answer, &r)
	}
	return r.ID, err
}

// FrameAnswer is what the server says to a picture of a live view.
type FrameAnswer struct {
	KeepSharing bool // false when nobody watches any more
	Tiles       bool // it takes only what changed (package tiles)
	Whole       bool // the next has to be a whole picture
}

// PutFrame sends one picture of a live view as JPEG, or what changed in it.
func (c *Client) PutFrame(ctx context.Context, b []byte) (FrameAnswer, error) {
	c.mu.Lock()
	ws, answers, takesTiles := c.socket, c.answers, c.takesTiles
	over := ws != nil && len(b) < socketBytes && time.Now().Before(c.picturesOver)
	c.mu.Unlock()
	if over {
		select {
		case <-answers: // one that came too late for the last picture
		default:
		}
		if ws.Write(ctx, websocket.MessageBinary, b) == nil {
			select {
			case r := <-answers:
				r.Tiles = takesTiles
				return r, nil
			case <-time.After(5 * time.Second):
			case <-ctx.Done():
				return FrameAnswer{}, ctx.Err()
			}
		}
	}
	var r struct {
		FrameAnswer
		Socket bool
	}
	kind := "image/jpeg"
	if !bytes.HasPrefix(b, []byte{0xff, 0xd8}) {
		kind = "application/octet-stream"
	}
	answer, err := c.call(ctx, http.MethodPost, "/live/frame", b, kind, nil)
	if err == nil {
		err = json.Unmarshal(answer, &r)
	}
	c.mu.Lock()
	c.takesTiles = r.Tiles
	if err != nil || !r.Socket {
		c.picturesOver = time.Time{}
	}
	if r.Socket {
		c.picturesOver = time.Now().Add(signedEvery)
	}
	c.mu.Unlock()
	return r.FrameAnswer, err
}

// PutSound sends sound of a live view: one channel of 16-bit samples, rate a second. None says that
// sound is on, but nothing plays. It goes over the open socket or not at all, and has no answer:
// whether anybody watches is known from the pictures.
func (c *Client) PutSound(ctx context.Context, rate uint32, samples []byte) error {
	c.mu.Lock()
	ws := c.socket
	// While the signed answer to a picture is under way, sound goes on for a moment.
	over := ws != nil && time.Now().Before(c.picturesOver.Add(signedEvery))
	c.mu.Unlock()
	if !over {
		return nil
	}
	return ws.Write(ctx, websocket.MessageBinary, append(binary.LittleEndian.AppendUint32([]byte("SND1"), rate), samples...))
}

func (c *Client) EndFrames(ctx context.Context) error {
	return c.json(ctx, http.MethodDelete, "/live/frame", nil, nil)
}

// PutLogs sends lines of the debug log; false means that nobody reads them any more.
func (c *Client) PutLogs(ctx context.Context, restart bool, lines []string) (bool, error) {
	var r struct{ KeepSending bool }
	return r.KeepSending, c.json(ctx, http.MethodPost, "/logs", map[string]any{"restart": restart, "lines": lines}, &r)
}

// PutChunk sends part of a file and returns where to go on, also after an interruption.
func (c *Client) PutChunk(ctx context.Context, id string, offset, total int64, part []byte) (int64, error) {
	answer, err := c.call(ctx, http.MethodPut, fmt.Sprintf("/transfers/%s?offset=%d&total=%d", url.PathEscape(id), offset, total), part, "application/octet-stream", nil)
	var no *Refused
	if errors.As(err, &no) && no.Code == http.StatusConflict {
		var p struct {
			Errors []struct{ Value json.Number }
		}
		if json.Unmarshal(no.Body, &p) == nil && len(p.Errors) > 0 {
			return p.Errors[0].Value.Int64()
		}
	}
	if err != nil {
		return 0, err
	}
	var r struct{ Received int64 }
	return r.Received, json.Unmarshal(answer, &r)
}

func (c *Client) GetChunk(ctx context.Context, id string, offset int64) ([]byte, error) {
	return c.call(ctx, http.MethodGet, fmt.Sprintf("/transfers/%s?offset=%d", url.PathEscape(id), offset), nil, "", nil)
}

// Latest is the release the server offers, or nil when it has none.
func (c *Client) Latest(ctx context.Context) (*Release, error) {
	var r Release
	err := c.json(ctx, http.MethodGet, "/app/latest", nil, &r)
	if IsCode(err, http.StatusNotFound) {
		return nil, nil
	}
	return &r, err
}

func (c *Client) Package(ctx context.Context, w io.Writer) error {
	_, err := c.call(ctx, http.MethodGet, "/app/package", nil, "", w)
	return err
}

// AppFile downloads an installer; its checksum is the caller's to check.
func (c *Client) AppFile(ctx context.Context, id string, w io.Writer) error {
	_, err := c.call(ctx, http.MethodGet, "/app-files/"+url.PathEscape(id), nil, "", w)
	return err
}

func (c *Client) TerminalInput(ctx context.Context, id string, after int64, cols, rows int) (in TerminalInput, err error) {
	err = c.json(ctx, http.MethodGet, fmt.Sprintf("/terminals/%s/input?after=%d&cols=%d&rows=%d", url.PathEscape(id), after, cols, rows), nil, &in)
	return in, err
}

// TerminalOutput reports whether the parent is still there.
func (c *Client) TerminalOutput(ctx context.Context, id string, o TerminalOutput) (bool, error) {
	var r struct {
		KeepOpen bool `json:"keepOpen"`
	}
	err := c.json(ctx, http.MethodPost, "/terminals/"+url.PathEscape(id)+"/output", o, &r)
	return r.KeepOpen, err
}

func (c *Client) Game(ctx context.Context, id, version string) ([]byte, error) {
	return c.call(ctx, http.MethodGet, "/custom-games/"+url.PathEscape(id)+"/versions/"+url.PathEscape(version)+"/package", nil, "", nil)
}

// PutSessions sends played rounds, and the ids of rounds sent now or before that were revoked.
func (c *Client) PutSessions(ctx context.Context, s []Session, revoked []string) error {
	in := map[string]any{"sessions": s}
	if len(revoked) > 0 {
		in["revoked"] = revoked
	}
	return c.json(ctx, http.MethodPost, "/custom-games/sessions", in, nil)
}

// GameStates is a child's saved progress in all games. A server from before 2026-12-25 can't tell it.
func (c *Client) GameStates(ctx context.Context, child string) ([]SavedGame, error) {
	var s []SavedGame
	err := c.json(ctx, http.MethodGet, "/custom-games/states?childId="+url.QueryEscape(child), nil, &s)
	if IsCode(err, http.StatusNotFound) {
		return nil, nil
	}
	return s, err
}

func (c *Client) PutGameState(ctx context.Context, game, child string, s GameState) error {
	return c.json(ctx, http.MethodPut, statePath(game, child), s, nil)
}

func statePath(game, child string) string {
	return "/custom-games/" + url.PathEscape(game) + "/state?childId=" + url.QueryEscape(child)
}

// Socket stays open and reports what the server says. Its messages only tell that something
// changed; what changed is fetched with signed answers.
func (c *Client) Socket(ctx context.Context, on func(kind string, data json.RawMessage)) error {
	tok, err := c.bearer(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	l, client := c.link, c.http
	c.mu.Unlock()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(strings.TrimRight(l.URL, "/"), "http")+prefix+"/ws",
		&websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Authorization": {"Bearer " + tok}}})
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	answers := make(chan FrameAnswer, 1)
	c.mu.Lock()
	c.socket, c.answers = ws, answers
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.socket == ws {
			c.socket = nil
		}
		c.mu.Unlock()
	}()
	on("open", nil)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { // a connection that died without a word is noticed within half a minute
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(20 * time.Second):
			}
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			cancel()
			if err != nil {
				_ = ws.CloseNow()
				return
			}
		}
	}()
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			return err
		}
		var m struct {
			Type string          `json:"type"`
			ID   string          `json:"id"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if m.Type == "ping" {
			pong, _ := json.Marshal(map[string]string{"type": "pong", "id": m.ID})
			if err := ws.Write(ctx, websocket.MessageText, pong); err != nil {
				return err
			}
			continue
		}
		if m.Type == "live_ack" {
			var r FrameAnswer
			_ = json.Unmarshal(m.Data, &r)
			select {
			case answers <- r:
			default:
			}
			continue
		}
		on(m.Type, m.Data)
	}
}
