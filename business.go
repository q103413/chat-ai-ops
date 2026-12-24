package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Business struct {
	ID, Name, Env, Owner string
	Goal                 float64
	Services             []Service
}
type Service struct {
	ID, Name, Kind, Expect, Path, Channel                         string
	Targets, Depends                                              []string
	Interval, Timeout, Failures, Recoveries, Code, Slow, CertDays int
	Paused                                                        bool
}
type Resource struct {
	Kind, Target, State string
	Good                bool
}

func discover(v Inventory) []Resource {
	list := []Resource{}
	for _, line := range v.Sections["deployments"] {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] == "NAMESPACE" {
			continue
		}
		parts := strings.Split(f[2], "/")
		if len(parts) != 2 {
			continue
		}
		list = append(list, Resource{"K8S", f[0] + "/" + f[1], "就绪 " + f[2], parts[0] == parts[1] && parts[0] != "0"})
	}
	for _, line := range v.Sections["containers"] {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		list = append(list, Resource{"DOCKER", f[0], strings.Join(f[2:], " "), f[2] == "Up" && !strings.Contains(line, "unhealthy") && !strings.Contains(line, "Paused") && !strings.Contains(line, "starting")})
	}
	return list
}
func demoBusiness() Business {
	b := Business{"im-lab", "IM 即时通讯", "vmware-lab", "ops", 99.9, nil}
	add := func(id, name, kind, target, expect string, deps ...string) {
		b.Services = append(b.Services, Service{ID: id, Name: name, Kind: kind, Targets: strings.Split(target, ","), Depends: deps, Interval: 30, Timeout: 6, Failures: 3, Recoveries: 3, Code: 200, CertDays: 14, Expect: expect, Channel: "local"})
	}
	add("auth", "登录认证", "LOGIN", "im-lab", "")
	add("mail", "离线信箱", "HTTP", "https://192.168.15.33:19443/healthz", "mailbox:ok")
	add("gate", "长连接网关", "WS", gatewayURL, "", "auth")
	add("online", "单聊消息投递", "IM", "im-lab", "", "auth", "gate", "mail")
	add("offline", "离线消息补发", "OFFLINE", "im-lab", "", "auth", "gate", "mail")
	add("tls", "服务证书", "TLS", "192.168.15.31:19443,192.168.15.32:19443,192.168.15.33:19443", "")
	add("port", "网关端口", "TCP", "192.168.15.32:19443", "")
	return b
}
func (b *Business) validate() error {
	b.Name = strings.TrimSpace(b.Name)
	b.Env = strings.TrimSpace(b.Env)
	if b.Name == "" || b.Env == "" || b.Goal <= 0 || b.Goal > 100 || len(b.Services) > 64 || len(b.Name) > 150 {
		return errors.New("请填写业务名称、环境和有效 SLA 目标，最多 64 项服务")
	}
	names := map[string]bool{}
	ids := map[string][]string{}
	for i := range b.Services {
		c := &b.Services[i]
		c.Name = strings.TrimSpace(c.Name)
		if c.ID == "" {
			c.ID = uuid.NewString()
		}
		if _, ok := ids[c.ID]; ok || len(c.ID) > 64 || strings.ContainsAny(c.ID, "/ :") {
			return errors.New("服务 ID 不合法")
		}
		if c.Name == "" || names[c.Name] || len(c.Targets) == 0 || len(c.Targets) > 16 {
			return errors.New("服务名称不可为空或重复，每项需有 1–16 个实例")
		}
		names[c.Name] = true
		ids[c.ID] = c.Depends
		if c.Interval < 10 || c.Interval > 86400 || c.Timeout < 1 || c.Timeout > 30 || c.Timeout >= c.Interval || c.Failures < 1 || c.Failures > 20 || c.Recoveries < 1 || c.Recoveries > 20 || c.Slow < 0 || c.CertDays < 0 || c.CertDays > 365 || c.Kind == "HTTP" && (c.Code < 100 || c.Code > 599) {
			return errors.New("请检查间隔、超时、响应码和告警阈值。超时须短于间隔")
		}
		if c.Channel != "local" && c.Channel != "webhook" {
			return errors.New("无效渠道")
		}
		if c.Channel == "webhook" && !strings.HasPrefix(os.Getenv("MONITOR_WEBHOOK"), "https://") {
			return errors.New("未设置 MONITOR_WEBHOOK")
		}
		seen := map[string]bool{}
		for _, t := range c.Targets {
			if seen[t] || strings.TrimSpace(t) != t || len(t) > 1024 {
				return errors.New("实例重复或格式无效")
			}
			seen[t] = true
			if e := allowed(c.Kind, t); e != nil {
				return e
			}
		}
	}
	mark := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		deps, ok := ids[id]
		if !ok || mark[id] == 1 {
			return false
		}
		if mark[id] == 2 {
			return true
		}
		mark[id] = 1
		for _, k := range deps {
			if !visit(k) {
				return false
			}
		}
		mark[id] = 2
		return true
	}
	for id := range ids {
		if !visit(id) {
			return errors.New("服务依赖缺失或形成循环，请先调整上下游关系")
		}
	}
	return nil
}

type Check struct {
	At            int64
	State, Detail string
	MS            int64
	Instances     []Instance
}
type Instance struct {
	Target, State, Detail string
	MS                    int64
}
type Summary struct {
	Last                   Check
	Total, Passed, Missing int
	History                []Check
}

var errUnknown = errors.New("资源快照缺失或过期")

func (a *workspace) businesses() ([]Business, error) {
	return readMany(a.db, "SELECT config FROM business ORDER BY name", func(r *sql.Rows, b *Business) error {
		var raw string
		if e := r.Scan(&raw); e != nil {
			return e
		}
		return json.Unmarshal([]byte(raw), b)
	})
}
func (a *workspace) stats(id string, interval, hours int) Summary {
	var x Summary
	a.db.QueryRow("SELECT count(*),coalesce(sum(status='ok'),0),coalesce(sum(status='unknown'),0) FROM checks WHERE sid=? AND ts>=?", id, time.Now().Add(-time.Duration(hours)*time.Hour).UnixMilli()).Scan(&x.Total, &x.Passed, &x.Missing)
	x.History, _ = readMany(a.db, "SELECT info FROM checks WHERE sid=? ORDER BY ts DESC LIMIT 20", func(r *sql.Rows, c *Check) error {
		var raw string
		if e := r.Scan(&raw); e != nil {
			return e
		}
		return json.Unmarshal([]byte(raw), c)
	}, id)
	if len(x.History) > 0 {
		x.Last = x.History[0]
	}
	if x.Last.At == 0 || time.Since(time.UnixMilli(x.Last.At)) > time.Duration(interval*2+10)*time.Second {
		x.Last.State = "unknown"
		x.Last.Detail = "暂无有效采样"
	}
	return x
}
func (a *workspace) measure(c Service) Check {
	x := Check{At: time.Now().UnixMilli(), State: "ok", Detail: "全部实例通过", Instances: make([]Instance, len(c.Targets))}
	var wg sync.WaitGroup
	for j, t := range c.Targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(c.Timeout)*time.Second)
			defer cancel()
			start := time.Now()
			msg, e := a.probe(ctx, c, t)
			elapsed := time.Since(start).Milliseconds()
			v := Instance{t, "ok", msg, elapsed}
			if e != nil {
				v.State = "fail"
				v.Detail = clip(e.Error(), 160)
				if errors.Is(e, errUnknown) {
					v.State = "unknown"
				}
			} else if c.Slow > 0 && elapsed > int64(c.Slow) {
				v.State = "fail"
				v.Detail = "超过延迟阈值"
			}
			x.Instances[j] = v
		}()
	}
	wg.Wait()
	for _, v := range x.Instances {
		x.MS = max(x.MS, v.MS)
		if v.State == "fail" || x.State == "ok" {
			x.State = v.State
			x.Detail = v.Detail
		}
	}
	return x
}
func sid(b Business, c Service) string { return b.ID + "/" + c.ID }
func (s *Store) record(b Business, c Service, x Check) {
	a := s.app
	id := sid(b, c)
	raw, _ := json.Marshal(x)
	if _, e := a.db.Exec("INSERT OR IGNORE INTO checks VALUES(?,?,?,?)", id, x.At, x.State, string(raw)); e != nil {
		return
	}
	if x.State == "unknown" {
		return
	}
	n := c.Failures
	if x.State == "ok" {
		n = c.Recoveries
	}
	var count int
	a.db.QueryRow("SELECT count(*) FROM (SELECT status,ts FROM checks WHERE sid=? ORDER BY ts DESC LIMIT ?) WHERE status=? AND ts>=?", id, n, x.State, x.At-int64(n*(c.Interval+5))*1000).Scan(&count)
	if count < n {
		return
	}
	key := "biz:" + strings.ReplaceAll(id, "/", ":")
	var active time.Time
	for _, r := range s.list() {
		if strings.HasPrefix(r.Key, "false/"+key+"/") && r.Status == "firing" {
			active = r.Start
			break
		}
	}
	if (x.State == "fail") != active.IsZero() {
		return
	}
	status := "firing"
	at := time.UnixMilli(x.At)
	if x.State == "ok" {
		status = "resolved"
		at = active
	}
	evidence := fmt.Sprintf("%s · 连续 %d 轮 · %s · %d ms", time.UnixMilli(x.At).Format(time.DateTime), n, x.Detail, x.MS)
	alert := Alert{Fingerprint: key, StartsAt: at, Status: status, Labels: map[string]string{"service": b.Name + " / " + c.Name, "environment": b.Env, "alertname": "ServiceCheckFailed", "severity": "critical"}, Annotations: map[string]string{"summary": evidence}, fact: evidence}
	if e := s.apply([]Alert{alert}, false); e != nil {
		return
	}
	if c.Channel == "webhook" {
		go a.notify(b, c, status)
	}
}
func (a *workspace) notify(b Business, c Service, status string) {
	u := os.Getenv("MONITOR_WEBHOOK")
	if !strings.HasPrefix(u, "https://") {
		return
	}
	data, _ := json.Marshal(map[string]string{"business": b.Name, "service": c.Name, "environment": b.Env, "status": status})
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Post(u, "application/json", bytes.NewReader(data))
	outcome := "失败"
	if e == nil {
		res.Body.Close()
		if res.StatusCode/100 == 2 {
			outcome = "成功"
		}
	}
	a.db.Exec("INSERT OR IGNORE INTO jobs VALUES(?,?)", time.Now().UnixMilli(), "Webhook "+c.Name+" "+status+" "+outcome)
}
func (s *Store) runBusiness(b Business, force bool) bool {
	a := s.app
	if _, used := a.busy.LoadOrStore("business:"+b.ID, true); used {
		return false
	}
	defer a.busy.Delete("business:" + b.ID)
	var current string
	if a.db.QueryRow("SELECT config FROM business WHERE id=?", b.ID).Scan(&current) != nil {
		return false
	}
	b = Business{}
	if json.Unmarshal([]byte(current), &b) != nil {
		return false
	}
	var wg sync.WaitGroup
	limit := make(chan bool, 6)
	for _, c := range b.Services {
		if c.Paused {
			continue
		}
		if !force {
			var last int64
			a.db.QueryRow("SELECT coalesce(max(ts),0) FROM checks WHERE sid=?", sid(b, c)).Scan(&last)
			if time.Now().UnixMilli()-last < int64(c.Interval)*1000 {
				continue
			}
		}
		wg.Add(1)
		limit <- true
		go func() { defer wg.Done(); defer func() { <-limit }(); s.record(b, c, a.measure(c)) }()
	}
	wg.Wait()
	return true
}
func (s *Store) startBusiness() {
	a := s.app
	if _, e := os.Stat("data/im-roots.pem"); e == nil {
		b := demoBusiness()
		raw, _ := json.Marshal(b)
		a.db.Exec("INSERT OR IGNORE INTO business SELECT ?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM flags WHERE name='im')", b.ID, b.Name, b.Env, string(raw))
		a.db.Exec("INSERT OR IGNORE INTO flags VALUES('im')")
	}
	for i := 0; ; i++ {
		if i%720 == 0 {
			a.db.Exec("DELETE FROM checks WHERE ts<?", time.Now().Add(-30*24*time.Hour).UnixMilli())
		}
		list, _ := a.businesses()
		for _, b := range list {
			go s.runBusiness(b, false)
		}
		time.Sleep(5 * time.Second)
	}
}
