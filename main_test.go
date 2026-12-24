package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNotify(t *testing.T) {
	t.Setenv("ALERT_TOKEN", "unit")
	s := &Store{file: filepath.Join(t.TempDir(), "events.json")}
	a := Alert{Fingerprint: "1", StartsAt: time.Now(), Labels: map[string]string{"alertname": "A", "service": "api"}, Status: "firing"}
	post := func(token string) int {
		b, _ := json.Marshal(map[string]any{"alerts": []Alert{a}})
		r := httptest.NewRequest("POST", "http://localhost:17890/webhooks/alertmanager", strings.NewReader(string(b)))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, r)
		return w.Code
	}
	if post("bad") != 401 {
		t.Fatal("auth")
	}
	for i := 0; i < 10; i++ {
		if post("unit") != 204 {
			t.Fatal("post")
		}
	}
	if len(s.rows) != 1 {
		t.Fatal("duplicate")
	}
	a.Status = "resolved"
	post("unit")
	a.Status = "firing"
	post("unit")
	if s.rows[0].Status != "pending" {
		t.Fatal("late firing")
	}
	a.StartsAt = a.StartsAt.Add(time.Minute)
	post("unit")
	var stored []Incident
	b, _ := os.ReadFile(s.file)
	if json.Unmarshal(b, &stored) != nil || len(stored) != 2 {
		t.Fatal("persist")
	}
}
func TestChat(t *testing.T) {
	t.Setenv("AI_MODEL", "stub")
	t.Setenv("AI_KEY", "")
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		answer := "runtime_info"
		if n == 2 {
			answer = "ok"
		}
		send(w, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	t.Setenv("AI_URL", srv.URL)
	p := diagnose(context.Background(), Question{Text: "test"}, nil)
	srv.Close()
	if p.Tool != "runtime_info" || p.Answer != "ok" || len(p.Facts) == 0 {
		t.Fatal(p)
	}
	p = diagnose(context.Background(), Question{Text: "告警"}, nil)
	if !strings.Contains(p.Mode, "本地规则") {
		t.Fatal(p)
	}
}
