package app

import (
	"fmt"
	"testing"
)

// TestEveryoneSettings covers settings for everyone and the child or device overrides.
func TestEveryoneSettings(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	devID, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada", "grade": "3"}, nil)
	kidID := kid["id"].(string)
	v1 := srv.URL + "/api/v1"

	// Earning: a child without settings follows everyone's.
	everyone := map[string]any{"minutesPerCorrect": 2, "maxMinutesPerBlock": 40, "skipsPerWindow": 2, "skipWindowMinutes": 60,
		"minSecondsPerQuestion": 3, "bankable": true, "questionTypes": []map[string]any{{"type": "arithmetic", "weight": 1}}}
	if code, e := do(t, admin, "PUT", v1+"/everyone/earning", everyone, nil); code != 200 || e["maxMinutesPerBlock"].(float64) != 40 {
		t.Fatalf("everyone earning: %d %v", code, e)
	}
	if _, e := do(t, admin, "GET", v1+"/children/"+kidID+"/earning", nil, nil); e["inherited"] != true || e["maxMinutesPerBlock"].(float64) != 40 {
		t.Fatalf("inherited earning: %v", e)
	}
	own := map[string]any{"minutesPerCorrect": 1, "maxMinutesPerBlock": 10, "skipsPerWindow": 2, "skipWindowMinutes": 60,
		"minSecondsPerQuestion": 3, "bankable": false, "questionTypes": []map[string]any{{"type": "fractions", "weight": 1}}}
	if _, e := do(t, admin, "PUT", v1+"/children/"+kidID+"/earning", own, nil); e["inherited"] == true || e["maxMinutesPerBlock"].(float64) != 10 {
		t.Fatalf("own earning: %v", e)
	}
	if _, e := do(t, admin, "DELETE", v1+"/children/"+kidID+"/earning", nil, nil); e["inherited"] != true || e["maxMinutesPerBlock"].(float64) != 40 {
		t.Fatalf("cleared earning: %v", e)
	}

	// App limits: everyone's apply, a child's own limit on the same app replaces it.
	do(t, admin, "PUT", v1+"/everyone/app-limits", map[string]any{"items": []map[string]any{{"package": "com.video", "minutes": 60}, {"package": "com.game", "minutes": 30}}}, nil)
	do(t, admin, "PUT", v1+"/children/"+kidID+"/app-limits", map[string]any{"items": []map[string]any{{"package": "com.video", "minutes": 15}}}, nil)
	dev := client(t)
	_, b := do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	ada := b["children"].([]any)[0].(map[string]any)
	if fmt.Sprint(ada["app_limits"]) != "[map[minutes:15 package:com.video] map[minutes:30 package:com.game]]" {
		t.Fatalf("effective limits: %v", ada["app_limits"])
	}
	if e := ada["earning"].(map[string]any); e["max_minutes_per_block"].(float64) != 40 {
		t.Fatalf("bundle earning: %v", e)
	}

	// Network: a device without its own settings follows everyone's.
	nurl := v1 + "/devices/" + devID + "/network"
	do(t, admin, "PUT", v1+"/everyone/network", map[string]any{"dnsFilter": true, "lockdown": false}, nil)
	if _, n := do(t, admin, "GET", nurl, nil, nil); n["dnsFilter"] != true || n["inherited"] != true {
		t.Fatalf("inherited network: %v", n)
	}
	do(t, admin, "PUT", nurl, map[string]any{"dnsFilter": false, "lockdown": false}, nil)
	if _, n := do(t, admin, "GET", nurl, nil, nil); n["dnsFilter"] != false || n["inherited"] == true {
		t.Fatalf("own network: %v", n)
	}
	if _, n := do(t, admin, "DELETE", nurl, nil, nil); n["dnsFilter"] != true || n["inherited"] != true {
		t.Fatalf("cleared network: %v", n)
	}
	_, b = do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if b["network"].(map[string]any)["dns_filter"] != true {
		t.Fatalf("bundle network: %v", b["network"])
	}
}
