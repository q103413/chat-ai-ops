package main

import (
	"context"
	"database/sql"

	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Inventory struct {
	At       time.Time
	Sections map[string][]string
	Errors   []string
}
type Runbook struct {
	ID          int
	Title, Body string
}
type Operations struct {
	sync.RWMutex
	running bool
	last    Inventory
}

func (o *Operations) get() Inventory { o.RLock(); defer o.RUnlock(); return o.last }
func (a *workspace) observe() {
	o := &a.ops
	o.Lock()
	if o.running {
		o.Unlock()
		return
	}
	o.running = true
	o.Unlock()
	defer func() { o.Lock(); o.running = false; o.Unlock() }()
	home, _ := os.UserHomeDir()
	keys := filepath.Join(home, ".ssh", "forrest-lab")
	data := Inventory{At: time.Now(), Sections: map[string][]string{}}
	var wg sync.WaitGroup
	var outputs [3][]byte
	for ix := range outputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
			defer cancel()
			name := fmt.Sprintf("forrest-%02d", ix+1)
			cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe"), "-F", "NUL", "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile="+filepath.Join(keys, "known_hosts"), "-i", filepath.Join(keys, "report-"+name), fmt.Sprintf("ops@192.168.15.%d", 31+ix), "inspect")
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			if b, e := cmd.Output(); e == nil {
				outputs[ix] = b
			}
		}()
	}
	wg.Wait()
	for i, b := range outputs {
		name := fmt.Sprintf("forrest-%02d", i+1)
		if len(b) == 0 {
			data.Errors = append(data.Errors, name+" 读取失败")
			continue
		}
		section := ""
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "== ") {
				section = strings.TrimSpace(line[3:])
				if section == "network" {
					section = name
				}
				continue
			}
			if line != "" && section != "" && len(data.Sections[section]) < 150 {
				data.Sections[section] = append(data.Sections[section], clip(line, 600))
			}
		}
	}
	o.Lock()
	o.last = data
	o.Unlock()
	summary := fmt.Sprintf("成功 %d/3 · 节点 %d · 容器 %d · 监控目标 %d", 3-len(data.Errors), max(0, len(data.Sections["nodes"])-1), len(data.Sections["containers"]), len(data.Sections["targets"]))
	a.db.Exec("INSERT INTO jobs VALUES(?,?)", data.At.UnixMilli(), summary)
	a.db.Exec("DELETE FROM jobs WHERE ts NOT IN (SELECT ts FROM jobs ORDER BY ts DESC LIMIT 200)")
}
func (a *workspace) jobs() {
	if _, err := os.Stat("data/lab.enabled"); err != nil {
		return
	}
	for {
		var seconds int
		if a.db.QueryRow("SELECT seconds FROM schedule").Scan(&seconds) == nil && seconds > 0 && time.Since(a.ops.get().At) >= time.Duration(seconds)*time.Second {
			a.observe()
		}
		time.Sleep(5 * time.Second)
	}
}
func (a *workspace) books(query string) []Runbook {
	var out []Runbook
	rows, e := a.db.Query("SELECT id,title,body FROM books ORDER BY id DESC")
	if e != nil {
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var b Runbook
		if rows.Scan(&b.ID, &b.Title, &b.Body) == nil && strings.Contains(strings.ToLower(b.Title+" "+b.Body), strings.ToLower(query)) {
			out = append(out, b)
		}
	}
	return out
}
func (a *workspace) platform(m *http.ServeMux) {
	m.HandleFunc("POST /api/control", a.control)
	m.HandleFunc("GET /api/ops", func(w http.ResponseWriter, r *http.Request) {
		var seconds int
		a.db.QueryRow("SELECT seconds FROM schedule").Scan(&seconds)
		jobs, e := readMany(a.db, "SELECT ts,summary FROM jobs ORDER BY ts DESC LIMIT 20", func(r *sql.Rows, s *[]any) error {
			var ts int64
			var info string
			e := r.Scan(&ts, &info)
			*s = []any{ts, info}
			return e
		})
		respond(w, map[string]any{"inventory": a.ops.get(), "books": a.books(""), "jobs": jobs, "seconds": seconds}, e)
	})
	m.HandleFunc("POST /api/ops", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Action, Title, Body string
			ID, Seconds         int
		}
		if !decode(w, r, &q) {
			return
		}
		var e error
		switch q.Action {
		case "run":
			if _, err := os.Stat("data/lab.enabled"); err != nil {
				http.Error(w, "未启用实验环境", 400)
				return
			}
			a.observe()
		case "schedule":
			if q.Seconds != 0 && q.Seconds != 60 && q.Seconds != 300 && q.Seconds != 900 {
				http.Error(w, "无效间隔", 400)
				return
			}
			_, e = a.db.Exec("UPDATE schedule SET seconds=?", q.Seconds)
		case "save":
			if strings.TrimSpace(q.Title) == "" || strings.TrimSpace(q.Body) == "" || len(q.Body) > 18000 || len(q.Title) > 200 {
				http.Error(w, "请检查标题与正文", 400)
				return
			}
			if q.ID > 0 {
				_, e = a.db.Exec("UPDATE books SET title=?,body=? WHERE id=?", q.Title, q.Body, q.ID)
			} else {
				_, e = a.db.Exec("INSERT INTO books(title,body) VALUES(?,?)", q.Title, q.Body)
			}
		case "delete":
			_, e = a.db.Exec("DELETE FROM books WHERE id=?", q.ID)
		default:
			http.Error(w, "未知动作", 400)
			return
		}
		respond(w, true, e)
	})
}
func (a *workspace) reference(t string) Report {
	p := Report{Mode: "本地规则", Tool: "knowledge"}
	query := strings.TrimSpace(strings.TrimPrefix(t, "知识库"))
	books := a.books(query)
	p.Answer = fmt.Sprintf("匹配 %d 篇本地手册。", len(books))
	for i, b := range books {
		if i >= 3 {
			break
		}
		p.Facts = append(p.Facts, fmt.Sprintf("[KB-%d] %s · %s", b.ID, b.Title, clip(b.Body, 400)))
	}
	return p
}
func (a *workspace) infra() Report {
	v := a.ops.get()
	p := Report{Mode: "本地规则", Tool: "infrastructure"}
	if v.At.IsZero() {
		p.Answer = "暂无巡检快照。"
		return p
	}
	p.Answer = "快照时间 " + v.At.Format(time.DateTime) + "，只读采集。" + strings.Join(v.Errors, "；")
	for _, k := range []string{"nodes", "pods", "containers", "resources", "targets"} {
		for _, line := range v.Sections[k] {
			p.Facts = append(p.Facts, k+" · "+line)
		}
	}
	return p
}

func (a *workspace) control(w http.ResponseWriter, r *http.Request) {
	if _, e := os.Stat("data/lab.enabled"); e != nil || r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-Forrest-Confirm") != "demo-only" {
		http.Error(w, "只允许本机工作台确认操作", 403)
		return
	}
	var q struct{ Action string }
	if !decode(w, r, &q) {
		return
	}
	i := 3
	switch q.Action {
	case "demo-restart":
		i = 2
	case "scale-1", "scale-2", "scale-3":
	default:
		http.Error(w, "不支持该操作", 400)
		return
	}
	if _, busy := a.busy.LoadOrStore("lab-control", true); busy {
		http.Error(w, "上次操作未结束", 409)
		return
	}
	defer a.busy.Delete("lab-control")
	home, _ := os.UserHomeDir()
	keys := filepath.Join(home, ".ssh", "forrest-lab")
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe"), "-F", "NUL", "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile="+filepath.Join(keys, "known_hosts"), "-i", filepath.Join(keys, fmt.Sprintf("control-forrest-%02d", i)), fmt.Sprintf("ops@192.168.15.%d", 30+i), q.Action)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	ts := time.Now().UnixMilli()
	if _, e := a.db.Exec("INSERT INTO jobs VALUES(?,?)", ts, "请求 "+q.Action); e != nil {
		respond(w, nil, e)
		return
	}
	result := "提交成功"
	if e := cmd.Run(); e != nil {
		result = "失败或结果未知"
	}
	_, err := a.db.Exec("UPDATE jobs SET summary=? WHERE ts=?", q.Action+" · "+result, ts)
	go a.observe()
	respond(w, result, err)
}
