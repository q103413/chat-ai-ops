package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

func (x Sample) fact() string {
	ts := x.Checked.Format("2006-01-02 15:04:05")
	if !x.OK {
		return ts + " · SSH 巡检未取得有效数据"
	}
	f := fmt.Sprintf("%s · 1 分钟负载 %.2f · 内存 %d%% · 根分区 %d%%", ts, x.Load, x.RAM, x.Disk)
	if x.HTTP != "" {
		f += " · demo HTTP " + x.HTTP
	}
	return f
}
func (a *workspace) recordSamples(samples []Sample) {
	tx, e := a.db.Begin()
	if e != nil {
		log.Print(e)
		return
	}
	defer tx.Rollback()
	for _, x := range samples {
		b, _ := json.Marshal(x)
		if _, e = tx.Exec("INSERT OR REPLACE INTO samples VALUES(?,?,?)", x.Checked.UnixMilli(), x.Name, string(b)); e != nil {
			log.Print(e)
			return
		}
	}
	if _, e = tx.Exec("DELETE FROM samples WHERE ts<?", time.Now().Add(-24*time.Hour).UnixMilli()); e != nil {
		log.Print(e)
		return
	}
	if e = tx.Commit(); e != nil {
		log.Print(e)
	}
}
func (a *workspace) trend(w http.ResponseWriter, r *http.Request) {
	list, e := readMany(a.db, "SELECT info FROM samples WHERE name=? ORDER BY ts DESC LIMIT 60", func(r *sql.Rows, v *Sample) error {
		var b string
		if err := r.Scan(&b); err != nil {
			return err
		}
		return json.Unmarshal([]byte(b), v)
	}, r.URL.Query().Get("node"))
	respond(w, list, e)
}
func (s *Store) closeIncident(w http.ResponseWriter, r *http.Request) {
	var v struct{ Resolution string }
	if !decode(w, r, &v) {
		return
	}
	v.Resolution = strings.TrimSpace(v.Resolution)
	if v.Resolution == "" || len(v.Resolution) > 3000 {
		http.Error(w, "请填写处理措施和恢复依据", 400)
		return
	}
	s.Lock()
	defer s.Unlock()
	rows := append([]Incident{}, s.rows...)
	for i, x := range rows {
		if x.ID == r.PathValue("id") {
			if x.Status != "pending" {
				http.Error(w, "仅待验证事件可以确认关闭", 409)
				return
			}
			if strings.HasPrefix(x.Key, "false/biz:") {
				key := strings.Split(x.Key, "/")[1]
				valid := false
				list, _ := s.app.businesses()
				for _, b := range list {
					for _, c := range b.Services {
						if key == "biz:"+b.ID+":"+c.ID && !c.Paused && s.app.stats(sid(b, c), c.Interval, 24).Last.State == "ok" {
							valid = true
						}
					}
				}
				if !valid {
					http.Error(w, "业务未通过最新探测，请先检查", 409)
					return
				}
			}
			if strings.HasPrefix(x.Key, "false/lab:") {
				valid := false
				for _, n := range s.app.lab.snapshot() {
					if n.Name != x.Service || !n.OK || time.Since(n.Checked) > 90*time.Second {
						continue
					}
					valid = x.Name == "ProbeFailed" || x.Name == "HighDisk" && n.Disk < 85 || x.Name == "HighMemory" && n.RAM < 90 || x.Name == "DemoHTTPDown" && n.HTTP == "healthy"
				}
				if !valid {
					http.Error(w, "最近巡检数据缺失或仍有异常", 409)
					return
				}
			}
			rows[i].Status = "closed"
			rows[i].Closed = time.Now()
			rows[i].Resolution = v.Resolution
			respond(w, rows[i], s.commit(rows))
			return
		}
	}
	http.Error(w, "事件不存在", 404)
}
