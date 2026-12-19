package server

import (
	"encoding/json"
	"testing"
)

func TestISPAndExpiryForViewers(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"junior","role":"viewer","password":"`+userPW+`"}`)
	ju := o.browser()
	ju.want(200, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`"}`)

	// The admin adds a branch with an ISP link and a renewal date.
	w := ad.want(200, "GET", "/api/state", "")
	var v struct{ Config map[string]any }
	json.Unmarshal(w.Body.Bytes(), &v)
	c := v.Config
	c["devices"] = []any{map[string]any{"id": "br", "name": "Branch", "addr": "192.0.2.7", "ping": true, "tcp": []int{}, "pos": map[string]any{"main": []float64{0, 0}},
		"wans":  []any{map[string]any{"id": "w1", "name": "WAN1", "addr": "198.51.100.7"}},
		"dates": []any{map[string]any{"id": "d1", "what": "Support", "on": "2027-03-31"}}}}
	body, _ := json.Marshal(c)
	ad.want(200, "PUT", "/api/config", string(body))

	w = ju.want(200, "GET", "/api/isp", "")
	var links []struct{ Dev, Wan, Name, State string }
	json.Unmarshal(w.Body.Bytes(), &links)
	if len(links) != 1 || links[0].Name != "WAN1" || links[0].State != "unknown" {
		t.Fatalf("links: %s", w.Body)
	}
	ju.want(200, "GET", "/api/isp/points?dev=br&wan=w1&range=7d", "")
	ju.want(404, "GET", "/api/isp/points?dev=br&wan=nope", "")
	ju.want(200, "POST", "/api/isp/check", `{"dev":"br"}`)
	w = ju.want(200, "GET", "/api/expiry", "")
	var ex struct {
		Items []struct{ Dev, Kind, What string }
	}
	json.Unmarshal(w.Body.Bytes(), &ex)
	if len(ex.Items) != 1 || ex.Items[0].Kind != "date" || ex.Items[0].What != "Support" {
		t.Errorf("expiry: %s", w.Body)
	}
	ju.want(200, "POST", "/api/expiry/check", `{}`)
	// Viewers can't change the links: they are part of the map.
	ju.want(403, "PUT", "/api/config", string(body))
}
