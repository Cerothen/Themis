package app

import (
	"fmt"
	"testing"
	"time"
)

func TestDNSFilter(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	deviceID, bearer := enroll(t, srv, admin)
	dev := client(t)
	url := srv.URL + "/api/v1"
	_, kid := do(t, admin, "POST", url+"/children", map[string]any{"name": "Ada", "grade": "3"}, nil)
	kidID := kid["id"].(string)

	code, got := do(t, admin, "PUT", url+"/domain-rules", map[string]any{
		"blocked": []string{"https://www.Casino.example/x", "*.ads.example", "bad domain", "ok.example"},
		"allowed": []string{"ok.example"},
	}, nil)
	if code != 200 || fmt.Sprint(got["blocked"]) != "[ads.example www.casino.example]" || fmt.Sprint(got["allowed"]) != "[ok.example]" {
		t.Fatalf("domain rules: %d %v", code, got)
	}
	do(t, admin, "PUT", url+"/children/"+kidID+"/domain-rules", map[string]any{"blocked": []string{"chat.example"}, "allowed": []string{}}, nil)
	if code, n := do(t, admin, "PUT", url+"/devices/"+deviceID+"/network", map[string]any{"dnsFilter": true, "lockdown": false}, nil); code != 200 || n["dnsFilter"] != true {
		t.Fatalf("network: %d %v", code, n)
	}

	_, b := do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	net := b["network"].(map[string]any)
	child := b["children"].([]any)[0].(map[string]any)
	if net["dns_filter"] != true || fmt.Sprint(b["blocked_domains"]) != "[ads.example www.casino.example]" || fmt.Sprint(child["blocked_domains"]) != "[chat.example]" {
		t.Fatalf("bundle: %v", b)
	}

	// WireGuard: needs a configuration, excludes the DNS filter, reaches the bundle only when on.
	nurl := url + "/devices/" + deviceID + "/network"
	if code, _ := do(t, admin, "PUT", nurl, map[string]any{"dnsFilter": false, "lockdown": false, "wireguard": true}, nil); code != 422 {
		t.Fatalf("wireguard without config: %d", code)
	}
	cfg := "[Interface]\nPrivateKey = cHJpdmF0ZQ==\nAddress = 10.9.0.2/32\n\n[Peer]\nPublicKey = cHVibGlj\nEndpoint = vpn.example:51820\nAllowedIPs = 0.0.0.0/0"
	if code, _ := do(t, admin, "PUT", nurl, map[string]any{"dnsFilter": true, "lockdown": false, "wireguard": true, "wireguardConfig": cfg}, nil); code != 422 {
		t.Fatalf("both VPNs: %d", code)
	}
	if code, _ := do(t, admin, "PUT", nurl, map[string]any{"dnsFilter": true, "lockdown": false, "wireguard": false, "wireguardConfig": cfg}, nil); code != 200 {
		t.Fatalf("store config: %d", code)
	}
	_, b = do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if _, has := b["network"].(map[string]any)["wireguard"]; has {
		t.Fatalf("tunnel sent while off: %v", b["network"])
	}
	// Turning it on later keeps the stored configuration.
	if code, n := do(t, admin, "PUT", nurl, map[string]any{"dnsFilter": false, "lockdown": true, "wireguard": true}, nil); code != 200 || n["wireguardConfig"] != cfg+"\n" {
		t.Fatalf("wireguard on: %d %v", code, n)
	}
	_, b = do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if b["network"].(map[string]any)["wireguard"] != cfg+"\n" {
		t.Fatalf("bundle tunnel: %v", b["network"])
	}
	do(t, admin, "PUT", nurl, map[string]any{"dnsFilter": true, "lockdown": false, "wireguard": false}, nil)

	day := time.Now().Format("2006-01-02")
	dns := []map[string]any{
		{"day": day, "child_id": kidID, "domain": "chat.example", "queries": 4, "blocked": 4},
		{"day": day, "child_id": kidID, "domain": "wiki.example", "queries": 9, "blocked": 0},
	}
	if code, r := do(t, dev, "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "dns": dns}, bearer); code != 200 {
		t.Fatalf("events: %d %v", code, r)
	}
	dns[1]["queries"] = 3 // a stale resend never lowers a total
	do(t, dev, "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "dns": dns}, bearer)

	_, rep := do(t, admin, "GET", url+"/reports/domains?days=7", nil, nil)
	items := rep["items"].([]any)
	first := items[0].(map[string]any)
	if len(items) != 2 || first["domain"] != "wiki.example" || first["queries"].(float64) != 9 {
		t.Fatalf("report: %v", rep)
	}
	_, rep = do(t, admin, "GET", url+"/reports/domains?blocked=true", nil, nil)
	if items := rep["items"].([]any); len(items) != 1 || items[0].(map[string]any)["domain"] != "chat.example" {
		t.Fatalf("blocked report: %v", rep)
	}

	// Lookups per app, and hidden patterns with wildcards.
	dns = []map[string]any{
		{"day": day, "child_id": kidID, "domain": "fonts.gstatic.com", "queries": 20, "blocked": 0, "app": "org.example.browser"},
		{"day": day, "child_id": kidID, "domain": "gstatic.com", "queries": 2, "blocked": 0, "app": "org.example.browser"},
		{"day": day, "child_id": kidID, "domain": "wiki.example", "queries": 5, "blocked": 0, "app": "org.example.browser"},
	}
	do(t, dev, "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "dns": dns}, bearer)
	_, rep = do(t, admin, "GET", url+"/reports/domains?q=wiki", nil, nil)
	if items := rep["items"].([]any); len(items) != 2 || items[0].(map[string]any)["app"] != "" || items[1].(map[string]any)["app"] != "org.example.browser" {
		t.Fatalf("per-app report: %v", rep)
	}
	code, h := do(t, admin, "PUT", url+"/reports/domains/hidden", map[string]any{"patterns": []string{" *.GStatic.com ", "*", "https://ads.example/x"}}, nil)
	if code != 200 || fmt.Sprint(h["patterns"]) != "[*.gstatic.com ads.example]" {
		t.Fatalf("hidden: %d %v", code, h)
	}
	_, rep = do(t, admin, "GET", url+"/reports/domains?q=gstatic", nil, nil)
	if items := rep["items"].([]any); len(items) != 0 {
		t.Fatalf("hidden report: %v", rep)
	}
	_, rep = do(t, admin, "GET", url+"/reports/domains?q=gstatic&all=true", nil, nil)
	if items := rep["items"].([]any); len(items) != 2 {
		t.Fatalf("show hidden: %v", rep)
	}
}
