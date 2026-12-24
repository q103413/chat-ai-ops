package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type workspace struct {
	ops  Operations
	lab  Lab
	db   *sql.DB
	busy sync.Map
}

func openWorkspace(path string) (*workspace, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`
 PRAGMA foreign_keys=ON;
 PRAGMA journal_mode=WAL;
 PRAGMA busy_timeout=3000;
 PRAGMA secure_delete=ON;
 CREATE TABLE IF NOT EXISTS business(id TEXT PRIMARY KEY,name TEXT COLLATE NOCASE,env TEXT COLLATE NOCASE,config TEXT,UNIQUE(name,env));
 CREATE TABLE IF NOT EXISTS flags(name TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS checks(sid TEXT,ts INTEGER,status TEXT,info TEXT,PRIMARY KEY(sid,ts));
 CREATE INDEX IF NOT EXISTS checks_ts ON checks(ts);
 CREATE TABLE IF NOT EXISTS domains(id TEXT PRIMARY KEY,name TEXT UNIQUE COLLATE NOCASE,info TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS jobs(ts INTEGER PRIMARY KEY,summary TEXT);
 CREATE TABLE IF NOT EXISTS books(id INTEGER PRIMARY KEY AUTOINCREMENT,title TEXT,body TEXT);
 CREATE TABLE IF NOT EXISTS schedule(seconds INTEGER);
 INSERT INTO schedule SELECT 60 WHERE NOT EXISTS(SELECT 1 FROM schedule);
 CREATE TABLE IF NOT EXISTS samples(ts INTEGER,name TEXT,info TEXT,PRIMARY KEY(ts,name));
 CREATE TABLE IF NOT EXISTS models(id TEXT PRIMARY KEY,name TEXT COLLATE NOCASE UNIQUE, endpoint TEXT,model TEXT,secret BLOB);
 CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY,title TEXT,memory TEXT,model TEXT,updated INTEGER);
 CREATE TABLE IF NOT EXISTS turns(id INTEGER PRIMARY KEY,session TEXT REFERENCES sessions(id) ON DELETE CASCADE,question TEXT,response TEXT,created INTEGER);
 CREATE INDEX IF NOT EXISTS history ON turns(session,id);
 CREATE TABLE IF NOT EXISTS assets(id TEXT PRIMARY KEY,name TEXT COLLATE NOCASE,host TEXT COLLATE NOCASE,env TEXT COLLATE NOCASE, status TEXT, info TEXT, UNIQUE(env,host),UNIQUE(env,name));
 `)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &workspace{db: db}, nil
}

type Model struct {
	ID, Name, Endpoint, Model string
	HasKey                    bool
}
type Session struct {
	ID, Title, Memory, Model string
	Updated                  int64
}
type Turn struct {
	Question string
	Report
	Created int64
}
type Asset struct {
	ID, Name, Host, Env, OS, Group, Owner, Tags, Status, Notes string
	Port                                                       int
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(r.Body).Decode(v) != nil {
		http.Error(w, "请求格式错误", 400)
		return false
	}
	return true
}
func respond(w http.ResponseWriter, val any, err error) {
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			http.Error(w, "名称或同环境的地址已存在", 409)
		} else if err == sql.ErrNoRows {
			http.Error(w, "记录不存在，请刷新", 404)
		} else {
			http.Error(w, "本地读写失败", 500)
		}
		return
	}
	send(w, val)
}
func changed(w http.ResponseWriter, res sql.Result, err error, id string) {
	if err == nil {
		if n, _ := res.RowsAffected(); n == 0 {
			err = sql.ErrNoRows
		}
	}
	respond(w, map[string]string{"ID": id}, err)
}
func readMany[T any](db *sql.DB, query string, scan func(*sql.Rows, *T) error, args ...any) ([]T, error) {
	out := []T{}
	rows, e := db.Query(query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v T
		if e = scan(rows, &v); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func validEndpoint(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(s) > 1024 {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1" || u.Hostname() == "localhost")
}
func envModel() Model {
	return Model{"env", "环境变量", os.Getenv("AI_URL"), os.Getenv("AI_MODEL"), os.Getenv("AI_KEY") != ""}
}
func (a *workspace) model(id string) (Model, string, error) {
	if id == "env" && configured() {
		return envModel(), os.Getenv("AI_KEY"), nil
	}
	var m Model
	var key []byte
	e := a.db.QueryRow("SELECT id,name,endpoint,model,secret FROM models WHERE id=?", id).Scan(&m.ID, &m.Name, &m.Endpoint, &m.Model, &key)
	if e != nil {
		return m, "", e
	}
	k, e := protect(key, true)
	return m, string(k), e
}
func (a *workspace) saveModel(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Model
		Key   string
		Clear bool
	}
	if !decode(w, r, &v) {
		return
	}
	m := v.Model
	m.Name = strings.TrimSpace(m.Name)
	m.Model = strings.TrimSpace(m.Model)
	m.Endpoint = strings.TrimSpace(m.Endpoint)
	if !validEndpoint(m.Endpoint) || m.Name == "" || m.Model == "" || len(m.Name) > 150 || len(m.Model) > 200 || len(v.Key) > 8192 || strings.ContainsAny(v.Key, "\r\n") {
		http.Error(w, "请填写名称、模型 ID 和完整 HTTPS 地址，本地可用 HTTP 回环地址", 400)
		return
	}
	key, e := protect([]byte(strings.TrimSpace(v.Key)), false)
	if e != nil {
		http.Error(w, "密钥加密失败", 500)
		return
	}
	if m.ID == "" {
		m.ID = uuid.NewString()
		res, e := a.db.Exec("INSERT INTO models VALUES(?,?,?,?,?)", m.ID, m.Name, m.Endpoint, m.Model, key)
		changed(w, res, e, m.ID)
		return
	}
	if len(key) == 0 && !v.Clear {
		res, e := a.db.Exec("UPDATE models SET name=?,model=?,endpoint=? WHERE id=? AND (endpoint=? OR coalesce(length(secret),0)=0)", m.Name, m.Model, m.Endpoint, m.ID, m.Endpoint)
		if e == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				http.Error(w, "修改接口地址须重新输入或清除旧密钥", 409)
				return
			}
		}
		changed(w, res, e, m.ID)
		return
	}
	res, e := a.db.Exec("UPDATE models SET name=?,model=?,endpoint=?,secret=? WHERE id=?", m.Name, m.Model, m.Endpoint, key, m.ID)
	changed(w, res, e, m.ID)
}
func (a *workspace) turns(id string, limit int) ([]Turn, error) {
	return readMany(a.db, "SELECT question,response,created FROM (SELECT * FROM turns WHERE session=? ORDER BY id DESC LIMIT ?) ORDER BY id", func(r *sql.Rows, t *Turn) error {
		var b string
		if e := r.Scan(&t.Question, &b, &t.Created); e != nil {
			return e
		}
		return json.Unmarshal([]byte(b), &t.Report)
	}, id, limit)
}
func (a *workspace) session(id string) (Session, error) {
	var v Session
	e := a.db.QueryRow("SELECT id,title,memory,model,updated FROM sessions WHERE id=?", id).Scan(&v.ID, &v.Title, &v.Memory, &v.Model, &v.Updated)
	return v, e
}
func (a *workspace) saveSession(w http.ResponseWriter, r *http.Request) {
	var v Session
	if !decode(w, r, &v) {
		return
	}
	v.Title = strings.TrimSpace(v.Title)
	if v.Title == "" || utf8.RuneCountInString(v.Title) > 80 || utf8.RuneCountInString(v.Memory) > 2000 || len(v.Model) > 48 {
		http.Error(w, "标题限 1–80 字，记忆限 2000 字", 400)
		return
	}
	if v.ID == "" {
		v.ID = uuid.NewString()
		res, e := a.db.Exec("INSERT INTO sessions VALUES(?,?,?,?,?)", v.ID, v.Title, v.Memory, v.Model, time.Now().UnixMilli())
		changed(w, res, e, v.ID)
		return
	}
	res, e := a.db.Exec("UPDATE sessions SET title=?,memory=?,model=?,updated=? WHERE id=?", v.Title, v.Memory, v.Model, time.Now().UnixMilli(), v.ID)
	changed(w, res, e, v.ID)
}

var dnsLabel = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")

func hostName(s string) bool {
	if len(s) > 253 || strings.Trim(s, ".0123456789") == "" {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if !dnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}
func (a *workspace) saveAsset(w http.ResponseWriter, r *http.Request) {
	var v Asset
	if !decode(w, r, &v) {
		return
	}
	v.Host = strings.ToLower(strings.TrimSpace(v.Host))
	v.Name = strings.TrimSpace(v.Name)
	v.Env = strings.TrimSpace(v.Env)
	if addr, e := netip.ParseAddr(v.Host); e == nil && addr.Zone() == "" {
		v.Host = addr.Unmap().String()
	} else if !hostName(v.Host) {
		http.Error(w, "请填写有效的 IPv4、IPv6 或主机名", 400)
		return
	}
	if v.Name == "" || v.Env == "" || len(v.Env) > 120 || len(v.Name) > 200 || v.Port < 1 || v.Port > 65535 || (v.Status != "在用" && v.Status != "维护" && v.Status != "下线") {
		http.Error(w, "请检查名称、环境、端口和登记状态", 400)
		return
	}
	create := v.ID == ""
	if create {
		v.ID = uuid.NewString()
	}
	b, _ := json.Marshal(v)
	if len(b) > 8192 {
		http.Error(w, "资产信息过长", 400)
		return
	}
	query := "UPDATE assets SET name=?,host=?,env=?,status=?,info=? WHERE id=?"
	if create {
		query = "INSERT INTO assets(name,host,env,status,info,id) VALUES(?,?,?,?,?,?)"
	}
	res, e := a.db.Exec(query, v.Name, v.Host, v.Env, v.Status, string(b), v.ID)
	changed(w, res, e, v.ID)
}
func (a *workspace) assets(search, env, status string, limit, offset int) ([]Asset, int, error) {
	where := " FROM assets WHERE instr(lower(info),lower(?))>0 AND (?='' OR env=?) AND (?='' OR status=?)"
	args := []any{search, env, env, status, status}
	var total int
	if e := a.db.QueryRow("SELECT count(*)"+where, args...).Scan(&total); e != nil {
		return nil, 0, e
	}
	list, e := readMany(a.db, "SELECT info"+where+" ORDER BY name,env LIMIT ? OFFSET ?", func(r *sql.Rows, v *Asset) error {
		var b string
		if e := r.Scan(&b); e != nil {
			return e
		}
		return json.Unmarshal([]byte(b), v)
	}, append(args, limit, offset)...)
	return list, total, e
}
func (a *workspace) routes(m *http.ServeMux, s *Store) {
	a.platform(m)
	a.edgeRoutes(m)
	a.businessRoutes(m, s)
	m.HandleFunc("GET /api/trend", a.trend)
	m.HandleFunc("GET /api/models", func(w http.ResponseWriter, r *http.Request) {
		list, e := readMany(a.db, "SELECT id,name,endpoint,model,coalesce(length(secret),0)>0 FROM models ORDER BY name", func(r *sql.Rows, v *Model) error { return r.Scan(&v.ID, &v.Name, &v.Endpoint, &v.Model, &v.HasKey) })
		if configured() {
			v := envModel()
			v.Endpoint = ""
			list = append(list, v)
		}
		respond(w, list, e)
	})
	m.HandleFunc("POST /api/models", a.saveModel)
	m.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		list, e := readMany(a.db, "SELECT id,title,model,updated FROM sessions ORDER BY updated DESC", func(r *sql.Rows, v *Session) error { return r.Scan(&v.ID, &v.Title, &v.Model, &v.Updated) })
		respond(w, list, e)
	})
	m.HandleFunc("POST /api/sessions", a.saveSession)
	m.HandleFunc("GET /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.session(r.PathValue("id"))
		if e != nil {
			respond(w, nil, e)
			return
		}
		turns, e := a.turns(v.ID, -1)
		respond(w, map[string]any{"session": v, "turns": turns}, e)
	})
	m.HandleFunc("POST /api/assets", a.saveAsset)
	m.HandleFunc("GET /api/assets", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page := 1
		fmt.Sscan(q.Get("page"), &page)
		if page < 1 || page > 100000 {
			page = 1
		}
		list, n, e := a.assets(q.Get("q"), q.Get("env"), q.Get("status"), 20, (page-1)*20)
		if e != nil {
			respond(w, nil, e)
			return
		}
		envs, e := readMany(a.db, "SELECT DISTINCT env FROM assets ORDER BY env", func(r *sql.Rows, v *string) error { return r.Scan(v) })
		respond(w, map[string]any{"rows": list, "total": n, "envs": envs}, e)
	})
	for _, table := range []string{"sessions", "models", "assets"} {
		m.HandleFunc("DELETE /api/"+table+"/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			if table == "sessions" {
				if _, used := a.busy.LoadOrStore(id, true); used {
					http.Error(w, "该会话正在生成回复", 409)
					return
				}
				defer a.busy.Delete(id)
			}
			res, e := a.db.Exec("DELETE FROM "+table+" WHERE id=?", id)
			changed(w, res, e, id)
		})
	}
	m.HandleFunc("POST /api/stream", func(w http.ResponseWriter, r *http.Request) { a.stream(s, w, r) })
}
