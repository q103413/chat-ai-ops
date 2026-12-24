package main

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"os"
	"strings"
	"time"
)

func (a *workspace) businessRoutes(m *http.ServeMux, s *Store) {
	m.HandleFunc("GET /api/business", func(w http.ResponseWriter, r *http.Request) {
		list, e := a.businesses()
		if e != nil {
			respond(w, nil, e)
			return
		}
		hours := 24
		switch r.URL.Query().Get("range") {
		case "7":
			hours = 168
		case "30":
			hours = 720
		}
		stats := map[string]Summary{}
		for _, b := range list {
			for _, c := range b.Services {
				stats[sid(b, c)] = a.stats(sid(b, c), c.Interval, hours)
			}
		}
		inv := a.ops.get()
		send(w, map[string]any{"list": list, "stats": stats, "discovered": discover(inv), "at": inv.At, "webhook": strings.HasPrefix(os.Getenv("MONITOR_WEBHOOK"), "https://")})
	})
	m.HandleFunc("POST /api/business", func(w http.ResponseWriter, r *http.Request) {
		var b Business
		if !decode(w, r, &b) {
			return
		}
		if e := b.validate(); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		create := b.ID == ""
		if create {
			b.ID = uuid.NewString()
		}
		if _, used := a.busy.LoadOrStore("business:"+b.ID, true); used {
			http.Error(w, "正在巡检，请稍后保存", 409)
			return
		}
		defer a.busy.Delete("business:" + b.ID)
		if !create {
			for _, x := range s.list() {
				if x.Status != "closed" && strings.HasPrefix(x.Key, "false/biz:"+b.ID+":") {
					found := false
					for _, c := range b.Services {
						if strings.HasPrefix(x.Key, "false/biz:"+b.ID+":"+c.ID+"/") && !c.Paused {
							found = true
						}
					}
					if !found {
						http.Error(w, "请先恢复并关闭该服务的事件", 409)
						return
					}
				}
			}
		}
		raw, _ := json.Marshal(b)
		q := "UPDATE business SET name=?,env=?,config=? WHERE id=?"
		if create {
			q = "INSERT INTO business(name,env,config,id) VALUES(?,?,?,?)"
		}
		res, e := a.db.Exec(q, b.Name, b.Env, string(raw), b.ID)
		changed(w, res, e, b.ID)
	})
	m.HandleFunc("DELETE /api/business/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, used := a.busy.LoadOrStore("business:"+id, true); used {
			http.Error(w, "正在巡检", 409)
			return
		}
		defer a.busy.Delete("business:" + id)
		for _, x := range s.list() {
			if x.Status == "firing" && strings.HasPrefix(x.Key, "false/biz:"+id+":") {
				http.Error(w, "当前业务存在未关闭事件", 409)
				return
			}
		}
		res, e := a.db.Exec("DELETE FROM business WHERE id=?", id)
		changed(w, res, e, id)
	})
	m.HandleFunc("POST /api/business/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		if !s.runBusiness(Business{ID: r.PathValue("id")}, true) {
			http.Error(w, "业务不存在或已在巡检", 409)
			return
		}
		send(w, true)
	})
}
func (a *workspace) businessReport(t string) Report {
	p := Report{Mode: "本地规则", Tool: "business_health"}
	list, _ := a.businesses()
	n, ok, unknown := 0, 0, 0
	for _, b := range list {
		if strings.HasPrefix(t, "业务巡检 #") {
			if !strings.HasPrefix(t, "业务巡检 #"+b.ID+" ") {
				continue
			}
		} else if t != "全部" && !strings.Contains(t, strings.ToLower(b.Name)) && !(strings.Contains(t, "im") && strings.HasPrefix(strings.ToLower(b.Name), "im")) {
			continue
		}
		for _, c := range b.Services {
			last := a.stats(sid(b, c), c.Interval, 24).Last
			n++
			if c.Paused {
				last.State = "paused"
			}
			switch last.State {
			case "ok":
				ok++
			case "fail":
			default:
				unknown++
			}
			stamp := "未采集"
			if last.At != 0 {
				stamp = time.UnixMilli(last.At).Format("15:04:05")
			}
			p.Facts = append(p.Facts, fmt.Sprintf("%s · %s · %s · %s · %d ms · %s", b.Name, c.Name, last.State, stamp, last.MS, last.Detail))
		}
	}
	p.Answer = fmt.Sprintf("最近探测：%d 项通过，%d 项失败，%d 项暂停或未知。仅覆盖已登记检查项。", ok, n-ok-unknown, unknown)
	if n == 0 {
		p.Answer = "没有匹配的业务监控。请先在业务监控中登记服务。"
	}
	return p
}
