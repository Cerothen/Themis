// Preview shows the child's pages without Windows: the real agent on a pretended computer, with the
// real server and its sample family behind it. The page tests in ui/test run it too.
//
//	go run ./cmd/preview -server ../../dist/themis
//
// It prints where the pages are and an address that takes orders: POST /<order> with a JSON body.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Cerothen/themis/agents/windows/core"
	"github.com/Cerothen/themis/agents/windows/fake"
)

type order struct {
	Child    int        `json:"child"`
	Settings fake.Obj   `json:"settings"`
	Items    []fake.Obj `json:"items"`
	Mode     string     `json:"mode"`
	Minutes  int        `json:"minutes"`
	More     fake.Obj   `json:"more"`
	App      string     `json:"app"`
	Page     string     `json:"page"`
	Method   string     `json:"method"`
	Path     string     `json:"path"`
	Kind     string     `json:"kind"`
	Body     any        `json:"body"`
	Lang     string     `json:"lang"`
	Locked   bool       `json:"locked"`
	Account  string     `json:"account"`
}

func main() {
	binary := flag.String("server", "../../dist/themis", "the server program")
	setUp := flag.Bool("setup", true, "connect the computer to the server")
	verbose := flag.Bool("v", false, "show the agent's log")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *binary, *setUp, *verbose); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, binary string, setUp, verbose bool) error {
	core.Version, core.DNSAddr, core.DNSAddr6 = "w26.12.220900", "127.0.0.1:0", ""
	s, err := fake.StartServer(binary)
	if err != nil {
		return err
	}
	defer s.Close()
	dir, err := os.MkdirTemp("", "themis-preview-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	pc := fake.New()
	pc.Show(core.Self)
	var out io.Writer = io.Discard
	if verbose {
		out = os.Stderr
	}
	a := core.New(dir, pc, core.NewLog(out))
	if err := a.Pages(ctx); err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() { a.Run(ctx); close(ended) }()
	dev := ""
	if setUp {
		set, err := s.Ticket()
		if err != nil {
			return err
		}
		if err := a.Use(*set); err != nil {
			return err
		}
		for !a.Enrolled() {
			time.Sleep(50 * time.Millisecond)
		}
		var devs any
		if err := s.Call("GET", "/devices", nil, &devs); err != nil {
			return err
		}
		for _, d := range fake.Items(devs) {
			if d["name"] == "Family PC" {
				dev = d["id"].(string)
			}
		}
		if err := s.Edit("device", dev, "/devices/"+dev+"/assignment", fake.Obj{"loginMode": "default_child", "defaultChildId": s.Kids[0], "childIds": s.Kids[:2], "users": []fake.Obj{}}); err != nil {
			return err
		}
	}
	var end func() error
	do := func(name string, o order) (any, error) {
		switch name {
		case "policy":
			return nil, s.Policy(s.Kids[o.Child], o.Settings, o.Items...)
		case "window":
			if end != nil {
				if err := end(); err != nil {
					return nil, err
				}
				end = nil
			}
			if o.Mode == "" {
				return nil, nil
			}
			var err error
			end, err = s.Window(s.Kids[o.Child], o.Mode, o.Minutes, o.More)
			return nil, err
		case "show":
			pc.Show(o.App)
			return nil, nil
		case "seat":
			pc.Change(func(s *core.Seat) {
				s.Locked = o.Locked
				if o.Lang != "" {
					s.Lang = o.Lang
				}
				if o.Account != "" {
					s.Account = o.Account
				}
			})
			return nil, nil
		case "pass": // minutes on the computer's clock
			for range o.Minutes * 4 {
				pc.Pass(15 * time.Second)
				a.Tick()
			}
			return nil, nil
		case "blocked":
			a.Blocked(fake.Program(o.App, o.App))
			return nil, nil
		case "url":
			return a.URL(1, o.Page), nil
		case "command":
			return s.Command(dev, o.Kind, o.More)
		case "server": // any request of a parent's
			var out any
			err := s.Call(o.Method, o.Path, o.Body, &out)
			return out, err
		case "edit":
			return nil, s.Edit(o.Kind, o.Path, o.Method, o.Body)
		case "plan":
			p := pc.Plan()
			return fake.Obj{"cover": p.Cover, "playing": p.Playing}, nil
		case "events":
			return pc.Events, nil
		}
		return nil, fmt.Errorf("no such order: %s", name)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{name}", func(w http.ResponseWriter, r *http.Request) {
		var o order
		_ = json.NewDecoder(r.Body).Decode(&o)
		v, err := do(r.PathValue("name"), o)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(v)
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	control := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = control.Serve(l) }()
	_ = json.NewEncoder(os.Stdout).Encode(fake.Obj{"url": a.URL(1, "home"), "control": "http://" + l.Addr().String(), "server": s.URL, "device": dev, "kids": s.Kids})
	<-ctx.Done()
	_ = control.Close()
	<-ended
	return nil
}
