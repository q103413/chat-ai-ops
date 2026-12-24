package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIMRules(t *testing.T) {
	dir := t.TempDir()
	a, e := openWorkspace(filepath.Join(dir, "checks.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	s := &Store{file: filepath.Join(dir, "incidents.json"), app: a}
	b := demoBusiness()
	c := b.Services[0]
	stamp := time.Now().Add(-10 * time.Second).UnixMilli()
	for i, state := range []string{"fail", "unknown", "fail", "fail", "fail", "fail", "ok", "ok", "ok"} {
		s.record(b, c, Check{At: stamp + int64(i)*1000, State: state, Detail: state})
		if i < 4 && len(s.rows) != 0 {
			t.Fatal("false alarm")
		}
		if i >= 4 && i < 8 && (len(s.rows) != 1 || s.rows[0].Status != "firing") {
			t.Fatal("firing state")
		}
	}
	if len(s.rows) != 1 || s.rows[0].Status != "pending" || len(s.rows[0].Evidence) != 2 {
		t.Fatal(s.rows)
	}
	x := a.stats(sid(b, c), 30, 24)
	if x.Total != 9 || x.Passed != 3 || x.Missing != 1 {
		t.Fatal(x)
	}
}
func TestMonitorAPI(t *testing.T) {
	t.Chdir(t.TempDir())
	if e := os.Mkdir("data", 0700); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"data":{"ready":true}}`)) }))
	defer server.Close()
	c := Service{ID: "one", Name: "api", Kind: "HTTP", Targets: []string{server.URL}, Code: 200, Path: "data.ready", Expect: "true", Timeout: 2, Failures: 1, Recoveries: 1, Interval: 60, Channel: "local"}
	b := Business{Name: "example", Env: "lab", Goal: 99.9, Services: []Service{c}}
	if b.validate() == nil {
		t.Fatal("unapproved target")
	}
	if e := os.WriteFile("data/monitor-hosts.txt", []byte(strings.TrimPrefix(server.URL, "http://")), 0600); e != nil {
		t.Fatal(e)
	}
	if e := b.validate(); e != nil {
		t.Fatal(e)
	}
	a := &workspace{}
	if _, e := a.probe(context.Background(), c, server.URL); e != nil {
		t.Fatal(e)
	}
	c.Expect = "false"
	if _, e := a.probe(context.Background(), c, server.URL); e == nil {
		t.Fatal("missed assertion")
	}
	b.Services[0].Depends = []string{"one"}
	if b.validate() == nil {
		t.Fatal("cycle")
	}
}
func TestDiscovery(t *testing.T) {
	inv := Inventory{Sections: map[string][]string{"containers": {"demo app Up 10 seconds"}, "deployments": {"default chat 0/2 2 0 1m"}}}
	l := discover(inv)
	if len(l) != 2 || l[0].Good || !l[1].Good {
		t.Fatal(l)
	}
}
