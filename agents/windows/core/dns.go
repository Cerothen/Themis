package core

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/miekg/dns"

	"github.com/Cerothen/themis/agents/windows/rules"
)

// DNSAddr is where the filter listens. The platform points every network adapter to it.
var DNSAddr = "127.0.0.1:53"

// DNSAddr6 is the same for IPv6, unless it is empty. A computer may do without it.
var DNSAddr6 = "[::1]:53"

// filterDNS answers the computer's DNS questions: blocked names get an empty answer, the rest goes
// to the servers of the network it is in. It always runs, so pointing the adapters to it and away
// again never leaves the computer without an answer.
func (a *Agent) filterDNS(ctx context.Context) {
	h := dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
		r := a.answer(q, w.RemoteAddr().Network())
		if r != nil {
			_ = w.WriteMsg(r)
		}
	})
	listen := func(network, addr string) {
		for ctx.Err() == nil {
			s := &dns.Server{Addr: addr, Net: network, Handler: h, NotifyStartedFunc: func() {
				if addr == DNSAddr {
					a.mu.Lock()
					a.dnsErr = nil
					a.mu.Unlock()
				}
			}}
			stop := context.AfterFunc(ctx, func() { _ = s.Shutdown() })
			err := s.ListenAndServe()
			stop()
			if ctx.Err() == nil {
				if addr == DNSAddr {
					a.mu.Lock()
					a.dnsErr = err
					a.mu.Unlock()
				}
				a.log.Warn("the DNS filter can't listen", "net", network, "addr", addr, "err", err)
				select {
				case <-ctx.Done():
				case <-time.After(time.Minute):
				}
			}
		}
	}
	for _, network := range []string{"udp", "tcp"} {
		go listen(network, DNSAddr)
		if DNSAddr6 != "" {
			go listen(network, DNSAddr6)
		}
	}
	<-ctx.Done()
}

// FilterError is why the DNS filter doesn't run, or nil once it does.
func (a *Agent) FilterError() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dnsErr
}

func (a *Agent) answer(q *dns.Msg, network string) *dns.Msg {
	if len(q.Question) != 1 {
		r := new(dns.Msg)
		return r.SetRcode(q, dns.RcodeFormatError)
	}
	name := strings.ToLower(strings.TrimSuffix(q.Question[0].Name, "."))
	kind := q.Question[0].Qtype
	block, safe := a.judge(name, kind)
	if block {
		r := new(dns.Msg)
		r.SetReply(q)
		r.RecursionAvailable = true
		switch hdr := (dns.RR_Header{Name: q.Question[0].Name, Rrtype: kind, Class: dns.ClassINET, Ttl: 30}); kind {
		case dns.TypeA:
			r.Answer = []dns.RR{&dns.A{Hdr: hdr, A: net.IPv4zero}}
		case dns.TypeAAAA:
			r.Answer = []dns.RR{&dns.AAAA{Hdr: hdr, AAAA: net.IPv6unspecified}}
		}
		return r
	}
	ask := q
	if safe != "" && (kind == dns.TypeA || kind == dns.TypeAAAA) {
		ask = q.Copy()
		ask.Question[0].Name = dns.Fqdn(safe)
	}
	r := a.forward(ask, network)
	if r == nil {
		r = new(dns.Msg)
		return r.SetRcode(q, dns.RcodeServerFailure)
	}
	if ask != q {
		alias := &dns.CNAME{Hdr: dns.RR_Header{Name: q.Question[0].Name, Rrtype: dns.TypeCNAME, Class: dns.ClassINET, Ttl: 60}, Target: dns.Fqdn(safe)}
		r.Question, r.Answer = q.Question, append([]dns.RR{alias}, r.Answer...)
	}
	r.Id = q.Id
	return r
}

// judge decides about one name, and notes it for the web report.
func (a *Agent) judge(name string, kind uint16) (block bool, safe string) {
	a.mu.Lock()
	p := a.policy()
	server := hostOf(a.s.Link.URL)
	if p == nil || p.Paused || a.lockout() == "released" || !a.seat.Active() || p.Rules.Text("web.network_mode", "off") != "dns_filter" || !strings.Contains(name, ".") || name == server {
		a.mu.Unlock()
		return false, ""
	}
	f := a.filter
	if f == nil || a.filterFor != p.Rules {
		c := p.Rules
		a.mu.Unlock()
		f = rules.NewDomainFilter(c, a.list) // reads files, so without the lock
		a.mu.Lock()
		a.filter, a.filterFor = f, c
	}
	defer a.mu.Unlock()
	// Firefox asks this name whether it may look up names by itself.
	if name == "use-application-dns.net" {
		return true, ""
	}
	block = f.Blocks(name)
	if !block {
		safe = rules.SafeName(name, p.Rules.Flag("web.safe_search", false), p.Rules.Text("web.youtube", "off"))
	}
	if p.Child != nil && p.Rules.Flag("web.history", true) && (kind == dns.TypeA || kind == dns.TypeAAAA) && !strings.HasSuffix(name, ".arpa") {
		k := a.Now().In(a.zone()).Format(time.DateOnly) + "|" + p.Child.ID + "|" + name
		n := a.s.DNS[k]
		// Every name is asked for twice, once per address family.
		if kind == dns.TypeA {
			n.Queries++
			if block {
				n.Blocked++
			}
		}
		if n.Queries > 0 {
			a.s.DNS[k], a.dirty = n, true
		}
	}
	return block, safe
}

func hostOf(url string) string {
	_, rest, _ := strings.Cut(url, "://")
	rest, _, _ = strings.Cut(rest, "/")
	if h, _, err := net.SplitHostPort(rest); err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(rest)
}

func (a *Agent) forward(q *dns.Msg, network string) *dns.Msg {
	for _, s := range a.os.Upstreams() {
		if !strings.Contains(s, "]:") && strings.Count(s, ":") != 1 {
			s = net.JoinHostPort(s, "53")
		}
		c := &dns.Client{Net: network, Timeout: 3 * time.Second}
		r, _, err := c.Exchange(q, s)
		if err == nil && r.Truncated && network == "udp" {
			// The program that asked sees "truncated" and asks again over TCP.
			return r
		}
		if err == nil && r.Rcode != dns.RcodeServerFailure && r.Rcode != dns.RcodeRefused {
			return r
		}
	}
	return nil
}
