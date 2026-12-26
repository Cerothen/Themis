package fake

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/Cerothen/themis/agents/windows/core"
)

// Obj is a JSON object.
type Obj = map[string]any

// Server is the real server with its sample family, run for a test, and a parent signed in to it.
type Server struct {
	URL  string
	Kids []string // ids: children of the sample family
	http *http.Client
	cmd  *exec.Cmd
	dir  string
}

// StartServer runs the server program with data of its own.
func StartServer(binary string) (*Server, error) {
	dir, err := os.MkdirTemp("", "themis-pc-")
	if err != nil {
		return nil, err
	}
	data := filepath.Join(dir, "data")
	if out, err := exec.Command(binary, "demo", "--data-dir", data).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr := l.Addr().String()
	_ = l.Close()
	jar, _ := cookiejar.New(nil)
	s := &Server{URL: "http://" + addr, http: &http.Client{Jar: jar, Timeout: time.Minute}, dir: dir}
	s.cmd = exec.Command(binary, "serve", "--data-dir", data)
	s.cmd.Env = append(os.Environ(), "THEMIS_LISTEN_ADDRESS="+addr, "THEMIS_LISTEN_TLS=proxy", "THEMIS_PUBLIC_URL="+s.URL)
	log, err := os.Create(filepath.Join(dir, "log"))
	if err != nil {
		return nil, err
	}
	s.cmd.Stdout, s.cmd.Stderr = log, log
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	for range 100 {
		if err = s.Call("POST", "/auth/login", Obj{"username": "demo", "password": "demo-demo-demo"}, nil); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err == nil {
		var kids any
		if err = s.Call("GET", "/children", nil, &kids); err == nil {
			for _, k := range Items(kids) {
				s.Kids = append(s.Kids, k["id"].(string))
			}
		}
	}
	if err != nil {
		b, _ := os.ReadFile(filepath.Join(dir, "log"))
		s.Close()
		return nil, fmt.Errorf("%w\n%s", err, b)
	}
	return s, nil
}

// Items are the entries of a list, paged or not.
func Items(v any) (out []Obj) {
	if m, ok := v.(Obj); ok {
		v = m["items"]
	}
	l, _ := v.([]any)
	for _, x := range l {
		out = append(out, x.(Obj))
	}
	return out
}

// Close stops the server and deletes its data.
func (s *Server) Close() {
	_ = s.cmd.Process.Signal(os.Interrupt)
	_ = s.cmd.Wait()
	_ = os.RemoveAll(s.dir)
}

// Call is a request of the parent's.
func (s *Server) Call(method, path string, in, out any) error {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(context.Background(), method, s.URL+"/api/v1"+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", s.URL)
	r, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, _ = io.ReadAll(r.Body)
	if r.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s %s", method, path, r.Status, b)
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// Edit changes something under an edit lock, as the web app does.
func (s *Server) Edit(kind, id, path string, in any) error {
	if err := s.Call("POST", "/locks", Obj{"kind": kind, "id": id}, nil); err != nil {
		return err
	}
	err := s.Call("PUT", path, in, nil)
	_ = s.Call("DELETE", "/locks/"+kind+"/"+id, nil, nil)
	return err
}

// Create makes something and returns its id.
func (s *Server) Create(path string, in any) (string, error) {
	var out Obj
	err := s.Call("POST", path, in, &out)
	id, _ := out["id"].(string)
	return id, err
}

// Policy gives a child one policy in place of what it had.
func (s *Server) Policy(child string, settings Obj, items ...Obj) error {
	if items == nil {
		items = []Obj{}
	}
	id, err := s.Create("/policies", Obj{"name": "Test " + time.Now().Format(time.RFC3339Nano), "kind": "child", "settings": settings, "items": items})
	if err != nil {
		return err
	}
	return s.Edit("child", child, "/children/"+child+"/policies", Obj{"policyIds": []string{id}})
}

// Window starts a temporary window for a child; end it with what comes back.
func (s *Server) Window(child, mode string, minutes int, more Obj) (func() error, error) {
	now := time.Now().UTC()
	in := Obj{"mode": mode, "limitMinutes": minutes, "earningAllowed": false, "allowBank": false, "startsAt": now.Add(-5 * time.Second).Format(time.RFC3339), "endsAt": now.Add(time.Hour).Format(time.RFC3339)}
	for k, v := range more {
		in[k] = v
	}
	id, err := s.Create("/children/"+child+"/temp-windows", in)
	return func() error { return s.Call("DELETE", "/children/"+child+"/temp-windows/"+id, nil, nil) }, err
}

// Ticket is what the web app puts into the program it hands out.
func (s *Server) Ticket() (*core.Settings, error) { return s.TicketFor("windows") }

// TicketFor is one for a device with another system.
func (s *Server) TicketFor(system string) (*core.Settings, error) {
	var t struct{ QR string }
	if err := s.Call("POST", "/enrollments", Obj{"os": system}, &t); err != nil {
		return nil, err
	}
	return core.ParseSettings([]byte(t.QR))
}

// Upload puts an installer on the server and returns its id.
func (s *Server) Upload(file, arguments string, content []byte) (string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	_ = w.WriteField("arguments", arguments)
	f, _ := w.CreateFormFile("file", file)
	_, _ = f.Write(content)
	_ = w.Close()
	req, err := http.NewRequestWithContext(context.Background(), "POST", s.URL+"/api/v1/app-files", &b)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", s.URL)
	r, err := s.http.Do(req)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	var out struct{ ID string }
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil || out.ID == "" {
		return "", fmt.Errorf("upload: %s %w", r.Status, err)
	}
	return out.ID, nil
}

// Command sends the computer one and waits for the answer.
func (s *Server) Command(device, kind string, payload Obj) (Obj, error) {
	if payload == nil {
		payload = Obj{}
	}
	id, err := s.Create("/devices/"+device+"/commands", Obj{"kind": kind, "payload": payload})
	if err != nil {
		return nil, err
	}
	for range 200 {
		var c Obj
		if err := s.Call("GET", "/devices/"+device+"/commands/"+id, nil, &c); err != nil {
			return nil, err
		}
		if st := c["status"]; st == "done" || st == "failed" {
			return c, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, fmt.Errorf("%s: no answer", kind)
}

// Log is what the server wrote.
func (s *Server) Log() string {
	b, _ := os.ReadFile(filepath.Join(s.dir, "log"))
	l := strings.Split(string(b), "\n")
	return strings.Join(l[max(0, len(l)-30):], "\n")
}

// Watch opens a live view of a device, which gets only what changes when tiles is set.
func (s *Server) Watch(ctx context.Context, device string, tiles bool) (*websocket.Conn, error) {
	path := "/api/v1/devices/" + device + "/live/ws"
	if tiles {
		path += "?tiles=1"
	}
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.URL, "http")+path,
		&websocket.DialOptions{HTTPClient: &http.Client{Jar: s.http.Jar}, HTTPHeader: http.Header{"Origin": {s.URL}}})
	if err == nil {
		ws.SetReadLimit(4 << 20)
	}
	return ws, err
}
