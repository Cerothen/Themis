package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"net/http"
	"testing"
)

// tablet is an enrolled device: its client carries the device's session.
type tablet struct {
	*client
	id, cert string
	key      *ecdsa.PrivateKey
}

// enrolTablet enrols a device the way the app does: ticket, CSR, signed challenge, first check-in.
func enrolTablet(t *testing.T, c *client, checkin ...any) *tablet {
	t.Helper()
	var ticket obj
	c.do("POST", "/api/v1/enrollments", obj{"os": "android"}, 201, &ticket)
	return enrolWith(t, c, ticket["token"], obj{"name": "Tablet"}, checkin...)
}

func enrolWith(t *testing.T, c *client, token any, info obj, checkin ...any) *tablet {
	t.Helper()
	var ident, ci obj
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	csr, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "tablet"}}, key)
	d := &tablet{client: &client{t: t, base: c.base, http: &http.Client{Transport: c.http.Transport}}, key: key}
	system := "android"
	if s, ok := info["os"].(string); ok {
		system = s
	}
	d.do("POST", "/api/device/v1/enroll", obj{"token": token, "csr": base64.StdEncoding.EncodeToString(csr),
		"info": with(info, "os", system, "model", "Tab", "sdk", 34, "agentVersion", "d26.12.210000")}, 200, &ident)
	d.id, d.cert = ident["deviceId"].(string), ident["certificate"].(string)
	d.token = d.session(200)
	d.do("POST", "/api/device/v1/checkin", with(obj{"controlTier": "device_owner", "timezone": "America/Toronto", "agentVersion": "d26.12.210000"}, checkin...), 200, &ci)
	return d
}

// session proves the key for a new session; want is the status of the last step.
func (d *tablet) session(want int) string {
	d.t.Helper()
	var s obj
	d.do("POST", "/api/device/v1/session", obj{"certificate": d.cert, "info": obj{"os": "android"}}, 200, &s)
	sum := sha256.Sum256([]byte(s["nonce"].(string)))
	sig, _ := ecdsa.SignASN1(rand.Reader, d.key, sum[:])
	d.do("POST", "/api/device/v1/session", obj{"certificate": d.cert, "nonce": s["nonce"], "signature": base64.StdEncoding.EncodeToString(sig), "info": obj{"os": "android"}}, want, &s)
	tok, _ := s["token"].(string)
	return tok
}

// assign makes one child the device's default.
func (d *tablet) assign(c *client, child string) {
	d.t.Helper()
	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": d.id}, 200, nil)
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", obj{"loginMode": "default_child", "defaultChildId": child, "childIds": []string{child}}, 200, nil)
}

// Offboarding and erasing end with the device's own answer: the server must accept it, revoke the
// certificate and forget the device. A refused answer would leave the device locked down for good.
func TestOffboardAndEraseForgetTheDevice(t *testing.T) {
	_, c := startWithAdmin(t)
	for _, kind := range []string{"offboard", "wipe"} {
		d := enrolTablet(t, c)
		var cmd obj
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{}}, 201, &cmd)
		d.do("POST", "/api/device/v1/commands/"+cmd["id"].(string)+"/result", obj{"ok": false, "result": obj{"error": "not now"}}, 204, nil)
		c.do("GET", "/api/v1/devices/"+d.id, nil, 200, nil)
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{}}, 201, &cmd)
		d.do("POST", "/api/device/v1/commands/"+cmd["id"].(string)+"/result", obj{"ok": true, "result": obj{}}, 204, nil)
		c.do("GET", "/api/v1/devices/"+d.id, nil, 404, nil)
	}
}

func newChild(c *client, name string) string {
	c.t.Helper()
	return createdID(c, "/api/v1/children", obj{"name": name, "grade": "3", "avatarKind": "symbol", "avatarSymbol": "star",
		"reducedMotion": false, "colorblindMode": false, "highContrast": false, "arcade": []obj{}})
}
