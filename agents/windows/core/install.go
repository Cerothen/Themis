package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
)

// Install is an app that a parent wants on this device.
type Install struct {
	Source string // file, winget, chocolatey, unigetui, appstore
	ID     string
	Name   string
	// Path is the downloaded installer of the source "file", with what makes it ask no questions.
	Path, Arguments string
	Seat            Seat
	// Note is what to tell whoever uses the device, where a person has to press Install.
	Note string
}

// Manager is a package manager on the device.
type Manager struct {
	ID        string `json:"id"`
	Installed bool   `json:"installed"`
	Error     string `json:"error,omitempty"`
}

// Package is software that a package manager knows.
type Package struct {
	Manager   string `json:"manager"` // "manual" for a program that no package manager knows
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	Available string `json:"available,omitempty"`
	// Apps are its ids in the device's list of apps.
	Apps []string `json:"apps,omitempty"`
}

// Packages is what is installed, each program once, with the package manager it came from.
type Packages struct {
	Managers []Manager `json:"managers"`
	Packages []Package `json:"packages"`
}

// Installer is the part of a Platform that adds and updates software.
type Installer interface {
	Install(Install) (string, error)
	Packages() (Packages, error)
	FindPackages(manager, query string) ([]Package, error)
	UpdatePackage(manager, id string, s Seat) (string, error)
	UninstallPackage(manager, id string, s Seat) (string, error)
	AddManager(manager string) (string, error)
}

// Shell is a command line on the device.
type Shell interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
	// Line reports that it takes whole lines and doesn't show what is typed.
	Line() bool
}

var installing = make(chan struct{}, 1)

// software runs the commands about installing. Only one changes something at a time, because
// Windows Installer refuses two at once.
func (a *Agent) software(ctx context.Context, c api.Command, p payload, seat Seat) (map[string]any, error) {
	text := func(s string, err error) (map[string]any, error) { return said(s), err }
	switch c.Kind {
	case "package_list":
		l, err := a.os.Packages()
		return map[string]any{"managers": l.Managers, "packages": l.Packages}, err
	case "package_search":
		l, err := a.os.FindPackages(p.Manager, p.Query)
		return map[string]any{"packages": l}, err
	}
	select {
	case installing <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	a.mu.Lock()
	a.adding = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.adding = false
		a.mu.Unlock()
		<-installing
		poke(a.due) // the server learns about the new list of apps
	}()
	switch c.Kind {
	case "package_update":
		return text(a.os.UpdatePackage(p.Manager, p.ID, seat))
	case "package_uninstall":
		return text(a.os.UninstallPackage(p.Manager, p.ID, seat))
	case "install_manager":
		return text(a.os.AddManager(p.Manager))
	}
	in := Install{Source: p.Source, ID: p.ID, Name: p.Name, Seat: seat, Note: a.pages.text(seat.Lang, "store_text")}
	if in.Name == "" {
		in.Name = in.ID
	}
	if p.Source == "file" {
		if p.File == nil {
			return nil, errors.New("the file is missing")
		}
		dir, err := os.MkdirTemp(a.path(""), "install-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		in.Path, in.Arguments = filepath.Join(dir, filepath.Base(p.File.FileName)), p.File.Arguments
		if err := a.fetchInstaller(ctx, p.File, in.Path); err != nil {
			return nil, err
		}
	}
	a.log.Info("installing", "source", in.Source, "id", in.ID)
	return text(a.os.Install(in))
}

func (a *Agent) fetchInstaller(ctx context.Context, want *api.AppFile, to string) error {
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	sum := sha256.New()
	err = a.Client.AppFile(ctx, want.ID, io.MultiWriter(f, sum))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && hex.EncodeToString(sum.Sum(nil)) != want.SHA256 {
		err = errors.New("the file was damaged on the way")
	}
	return err
}

// terminal runs a shell for a parent until either side ends it. prompt says who and where, before the folder.
func (a *Agent) terminal(id, prompt string) error {
	if id == "" {
		return errors.New("terminalId is missing")
	}
	ctx, stop := context.WithCancel(context.Background())
	in, err := a.Client.TerminalInput(ctx, id, 0, 0, 0)
	if err != nil {
		stop()
		return err
	}
	if in.Ended {
		stop()
		return errors.New("the terminal was closed before it opened")
	}
	sh, err := a.os.Shell(in.Cols, in.Rows, prompt)
	if err != nil {
		_, _ = a.Client.TerminalOutput(ctx, id, api.TerminalOutput{Ended: true, Why: err.Error()})
		stop()
		return err
	}
	a.mu.Lock()
	a.shells++
	first := a.shells == 1
	a.mu.Unlock()
	if first {
		a.tell("terminal_title", "terminal_text")
	}
	a.log.Info("a terminal was opened")
	_, _ = a.Client.TerminalOutput(ctx, id, api.TerminalOutput{Line: sh.Line()})
	go a.showShell(ctx, stop, id, sh)
	go func() {
		defer func() {
			stop()
			_ = sh.Close()
			a.mu.Lock()
			a.shells--
			a.mu.Unlock()
			a.log.Info("the terminal was closed")
			a.pages.changed()
		}()
		failed := 0
		for {
			if sh.Line() { // without a console Ctrl+C can't reach a program, and the shell would take it for text
				in.Data = bytes.ReplaceAll(in.Data, []byte{3}, nil)
			}
			if len(in.Data) > 0 {
				if _, err := sh.Write(in.Data); err != nil {
					return
				}
			}
			cols, rows, at := in.Cols, in.Rows, in.Next
			next, err := a.Client.TerminalInput(ctx, id, at, cols, rows)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				if failed++; failed > 5 || api.IsCode(err, 404) {
					return
				}
				in.Data = nil
				time.Sleep(time.Duration(failed) * time.Second)
				continue
			}
			failed = 0
			if in = next; in.Ended {
				return
			}
			if in.Cols != cols || in.Rows != rows {
				_ = sh.Resize(in.Cols, in.Rows)
			}
		}
	}()
	return nil
}

// showShell sends what the shell prints. What comes while a request is on its way goes together in the next one.
func (a *Agent) showShell(ctx context.Context, stop func(), id string, sh Shell) {
	defer stop()
	parts := make(chan []byte, 64)
	go func() {
		defer close(parts)
		for {
			b := make([]byte, 32<<10)
			n, err := sh.Read(b)
			if n > 0 {
				select {
				case parts <- b[:n]:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	for open := true; open; {
		var b []byte
		select {
		case <-ctx.Done():
			return
		case b, open = <-parts:
		}
	more:
		for open && len(b) < 512<<10 {
			select {
			case x, ok := <-parts:
				b, open = append(b, x...), ok
			case <-time.After(15 * time.Millisecond):
				break more
			}
		}
		out := api.TerminalOutput{Data: b, Line: sh.Line(), Ended: !open}
		var keep bool
		var err error
		for try := range 5 {
			if keep, err = a.Client.TerminalOutput(ctx, id, out); err == nil || ctx.Err() != nil || api.IsCode(err, 404) {
				break
			}
			time.Sleep(time.Duration(try+1) * time.Second)
		}
		if err != nil || !keep {
			if err != nil {
				a.log.Debug("terminal", "err", fmt.Sprint(err))
			}
			return
		}
	}
}
