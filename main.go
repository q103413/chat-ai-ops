package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Incident struct {
	Closed                                                 time.Time
	Resolution                                             string
	ID, Key, Service, Env, Name, Severity, Status, Summary string
	Start                                                  time.Time
	End                                                    time.Time
	Demo                                                   bool
	Evidence                                               []string
}
type Alert struct {
	fact                string
	sample              *Sample
	Status, Fingerprint string
	Labels, Annotations map[string]string
	StartsAt, EndsAt    time.Time
}
type Store struct {
	sync.Mutex
	app  *workspace
	file string
	rows []Incident
}

func (s *Store) apply(batch []Alert, demo bool) error {
	s.Lock()
	defer s.Unlock()
	rows := append([]Incident{}, s.rows...)
	for _, a := range batch {
		l := a.Labels
		if a.Fingerprint == "" || a.StartsAt.IsZero() || l["alertname"] == "" || (a.Status != "firing" && a.Status != "resolved") {
			return errors.New("invalid alert")
		}
		key := fmt.Sprintf("%t/%s/%d", demo, a.Fingerprint, a.StartsAt.UnixNano())
		i := 0
		for i < len(rows) && rows[i].Key != key {
			i++
		}
		if i == len(rows) {
			service := l["service"]
			if service == "" {
				service = l["job"]
			}
			if service == "" {
				service = "unknown"
			}
			row := Incident{ID: fmt.Sprintf("INC-%04d", i+1), Key: key, Service: service, Env: l["environment"], Name: l["alertname"], Severity: l["severity"], Summary: a.Annotations["summary"], Status: "firing", Start: a.StartsAt, Demo: demo}
			if demo {
				row.Evidence = []string{"E1 · 近 2 分钟 620 次请求，5xx 比例 12.4%", "E2 · 连接池占用 30/30，获取连接等待 P95 为 1.8 秒", "E3 · SQL 执行 P95 为 24 ms，基线 22 ms", "E4 · 应用连接持有 P95 从 80 ms 升至 2.1 秒"}
			}
			if a.fact != "" {
				row.Evidence = []string{a.fact}
			}
			if a.sample != nil {
				row.Evidence = []string{a.sample.fact()}
			}
			rows = append(rows, row)
		}
		if a.Status == "resolved" && rows[i].Status == "firing" {
			rows[i].Status = "pending"
			if a.fact != "" {
				rows[i].Evidence = append(append([]string{}, rows[i].Evidence...), a.fact)
			}
			if a.sample != nil {
				rows[i].Evidence = append(append([]string{}, rows[i].Evidence...), "恢复检查 · 连续三轮正常 · "+a.sample.fact())
			}
			rows[i].End = a.EndsAt
			if rows[i].End.IsZero() {
				rows[i].End = time.Now()
			}
		}
	}
	return s.commit(rows)
}
func (s *Store) commit(rows []Incident) error {
	b, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if err = os.WriteFile(s.file+".tmp", b, 0600); err != nil {
		return err
	}
	if err = os.Rename(s.file+".tmp", s.file); err != nil {
		return err
	}
	s.rows = rows
	return nil
}
func (s *Store) list() []Incident {
	s.Lock()
	defer s.Unlock()
	out := []Incident{}
	for i := len(s.rows) - 1; i >= 0; i-- {
		out = append(out, s.rows[i])
	}
	return out
}
func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func (s *Store) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/incidents/{id}/close", s.closeIncident)
	if s.app != nil {
		s.app.routes(m, s)
	}
	m.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		var samples []Sample
		ai := configured()
		if s.app != nil {
			samples = s.app.lab.snapshot()
			var n int
			s.app.db.QueryRow("SELECT count(*) FROM models").Scan(&n)
			ai = ai || n > 0
		}
		send(w, map[string]any{"lab": samples, "rows": s.list(), "ai": ai, "envModel": configured(), "webhook": os.Getenv("ALERT_TOKEN") != ""})
	})
	m.HandleFunc("POST /api/demo", func(w http.ResponseWriter, r *http.Request) {
		a := Alert{Fingerprint: "pool", Status: "firing", StartsAt: time.Now().UTC(), Labels: map[string]string{"service": "video-api", "environment": "lab", "severity": "critical", "alertname": "HighErrorRate"}, Annotations: map[string]string{"summary": "视频接口错误率升高"}}
		for _, x := range s.list() {
			if x.Demo && x.Status == "firing" {
				a.StartsAt = x.Start
				a.Status = "resolved"
				break
			}
		}
		if err := s.apply([]Alert{a}, true); err != nil {
			http.Error(w, "保存失败", 500)
			return
		}
		send(w, s.list())
	})
	m.HandleFunc("POST /webhooks/alertmanager", func(w http.ResponseWriter, r *http.Request) {
		t := os.Getenv("ALERT_TOKEN")
		if t == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+t)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		var b struct{ Alerts []Alert }
		if json.NewDecoder(r.Body).Decode(&b) != nil || len(b.Alerts) == 0 {
			http.Error(w, "bad request", 400)
			return
		}
		if err := s.apply(b.Alerts, false); err != nil {
			if err.Error() == "invalid alert" {
				http.Error(w, "invalid alert", 400)
			} else {
				http.Error(w, "storage error", 500)
			}
			return
		}
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /api/chat", func(w http.ResponseWriter, r *http.Request) {
		var q Question
		if json.NewDecoder(r.Body).Decode(&q) != nil || strings.TrimSpace(q.Text) == "" || len(q.Text) > 6000 {
			http.Error(w, "invalid message", 400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		send(w, diagnose(ctx, q, s.list()))
	})
	m.Handle("GET /", http.FileServer(http.Dir("dist")))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:17890" && r.Host != "localhost:17890" {
			http.Error(w, "invalid host", 403)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "invalid origin", 403)
			return
		}
		if r.Method == "POST" && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "JSON required", 415)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}
func main() {
	if err := os.MkdirAll("data", 0700); err != nil {
		log.Fatal(err)
	}
	a, err := openWorkspace("data/forrest.db")
	if err != nil {
		log.Fatal(err)
	}
	s := &Store{app: a, file: "data/incidents.json"}
	if b, e := os.ReadFile(s.file); e == nil {
		if e = json.Unmarshal(b, &s.rows); e != nil {
			log.Fatal(e)
		}
	} else if !os.IsNotExist(e) {
		log.Fatal(e)
	}
	go s.startBusiness()
	go s.monitor()
	go a.jobs()
	if err := bindChildren(); err == nil {
		go modelTunnel("model-tunnel", "127.0.0.1:17891:127.0.0.1:18081", "ops@192.168.15.31")
		go modelTunnel("grafana-tunnel", "127.0.0.1:17892:127.0.0.1:3000", "ops@192.168.15.32")
	} else {
		log.Printf("local model tunnel disabled: %v", err)
	}
	log.Print("Forrest http://127.0.0.1:17890")
	log.Fatal((&http.Server{Addr: "127.0.0.1:17890", Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 160 * time.Second}).ListenAndServe())
}
