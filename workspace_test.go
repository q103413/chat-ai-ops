package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkspace(t *testing.T) {
	db := filepath.Join(t.TempDir(), "app.db")
	a, e := openWorkspace(db)
	if e != nil {
		t.Fatal(e)
	}
	s := &Store{app: a}
	route := s.routes()
	do := func(method, path, b string, status int) string {
		r := httptest.NewRequest(method, "http://localhost:17890/api/"+path, strings.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		route.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	var m Model
	json.Unmarshal([]byte(do("POST", "models", `{"Name":"example","Model":"test","Endpoint":"https://example.com/chat","Key":"local-test-secret"}`, 200)), &m)
	if strings.Contains(do("GET", "models", "", 200), "local-test-secret") {
		t.Fatal("secret leak")
	}
	do("POST", "models", `{"ID":"`+m.ID+`","Name":"changed","Model":"test","Endpoint":"https://other.example/chat"}`, 409)
	do("POST", "models", `{"Name":"unsafe","Model":"test","Endpoint":"http://127.0.0.1:50@other.example/chat"}`, 400)
	asset := `{"Name":"node","Host":"::1","Port":22,"Env":"test","Status":"在用"}`
	do("POST", "assets", asset, 200)
	do("POST", "assets", strings.Replace(asset, "node", "other", 1), 409)
	do("POST", "assets", strings.Replace(asset, "::1", "999.999.999.999", 1), 400)
	var v Session
	json.Unmarshal([]byte(do("POST", "sessions", `{"Title":"first","Memory":"stay local"}`, 200)), &v)
	do("POST", "stream", `{"Session":"`+v.ID+`","Text":"资产 node"}`, 200)
	a.db.Close()
	a, e = openWorkspace(db)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	s.app = a
	route = s.routes()
	_, k, e := a.model(m.ID)
	if e != nil || k != "local-test-secret" {
		t.Fatal("credential lost")
	}
	if !strings.Contains(do("GET", "sessions/"+v.ID, "", 200), "list_assets") {
		t.Fatal("read history")
	}
	do("DELETE", "sessions/"+v.ID, "", 200)
	if rows, e := a.turns(v.ID, 6); e != nil || len(rows) != 0 {
		t.Fatal("history deletion")
	}
}
func TestMonitor(t *testing.T) {
	s := &Store{file: filepath.Join(t.TempDir(), "incidents.json")}
	c := map[string]int{}
	x := Sample{Name: "forrest-01", Checked: time.Now()}
	for i := 0; i < 5; i++ {
		s.check(c, x, "ProbeFailed", true, "missing")
	}
	if len(s.rows) != 1 || s.rows[0].Status != "firing" {
		t.Fatal("alert")
	}
	for i := 0; i < 3; i++ {
		s.check(c, x, "ProbeFailed", false, "missing")
	}
	if len(s.rows) != 1 || s.rows[0].Status != "pending" {
		t.Fatal("resolution")
	}
}
func TestBrokenStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
	}))
	defer srv.Close()
	var content string
	err := complete(context.Background(), Model{Endpoint: srv.URL}, "", nil, func(b string) error { content += b; return nil })
	if err == nil || content != "partial" {
		t.Fatal("truncated stream accepted")
	}
}

func TestPlanAllowlist(t *testing.T) {
	a := &workspace{}
	list := a.collect(Report{Tool: "chat"}, Question{}, nil, []string{"write", "lab_health", "lab_health", "list_incidents", "runtime_info", "inspect_incident"})
	if len(list) != 3 || list[0].Tool != "lab_health" || list[1].Tool != "list_incidents" || list[2].Tool != "runtime_info" {
		t.Fatal(list)
	}
	m := prompt(Session{}, nil, Question{Text: "hello"}, Report{Tool: "list_assets", Facts: []string{"private-address"}}, list[0])
	if strings.Contains(m[1].Content, "private-address") {
		t.Fatal("asset leak")
	}
}
