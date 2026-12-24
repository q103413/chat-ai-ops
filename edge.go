package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

type DNSRecord struct {
	Type, Value string
	TTL         int
}
type CDN struct {
	Provider, CNAME, Origin, Protocol string
	Port, Cache                       int
	Enabled                           bool
}
type Domain struct {
	ID, Name, Owner, Registrar, DNSProvider, Expiry, Certificate, Notes string
	Records                                                             []DNSRecord
	CDN                                                                 *CDN
	Warnings                                                            []string
}

func canonical(s string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
}
func fqdn(s string) bool { return strings.Contains(s, ".") && hostName(s) }
func (d *Domain) validate() error {
	d.Name = canonical(d.Name)
	d.Warnings = nil
	if !fqdn(d.Name) {
		return errors.New("请填写完整域名，不含路径或协议")
	}
	if len(d.Records) > 64 {
		return errors.New("每个域名最多登记 64 条记录")
	}
	for _, date := range []string{d.Expiry, d.Certificate} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return errors.New("日期格式应为 YYYY-MM-DD")
			}
		}
	}
	seen := map[string]bool{}
	for i := range d.Records {
		r := &d.Records[i]
		r.Value = strings.TrimSpace(r.Value)
		if r.TTL < 1 || r.TTL > 2147483647 || r.Value == "" || len(r.Value) > 4096 {
			return fmt.Errorf("第 %d 条记录值或 TTL 无效", i+1)
		}
		switch r.Type {
		case "A", "AAAA":
			ip, e := netip.ParseAddr(r.Value)
			if e != nil || ip.Zone() != "" || (r.Type == "A") != ip.Is4() {
				return fmt.Errorf("第 %d 条地址与记录类型不符", i+1)
			}
			r.Value = ip.String()
		case "CNAME":
			r.Value = canonical(r.Value)
			if len(d.Records) != 1 || !fqdn(r.Value) || r.Value == d.Name {
				return errors.New("CNAME 不能与同名其他记录共存或指向自身，请核对目标域名")
			}
		case "TXT":
		default:
			return errors.New("不支持的 DNS 类型")
		}
		k := r.Type + ":" + r.Value
		if seen[k] {
			return errors.New("DNS 记录重复")
		}
		seen[k] = true
	}
	if c := d.CDN; c != nil {
		c.Provider = strings.TrimSpace(c.Provider)
		c.CNAME = canonical(c.CNAME)
		c.Origin = canonical(c.Origin)
		if c.Provider == "" || !fqdn(c.CNAME) || c.CNAME == d.Name {
			return errors.New("请填写服务商与有效的 CDN CNAME")
		}
		ip, err := netip.ParseAddr(c.Origin)
		if (!fqdn(c.Origin) && (err != nil || ip.Zone() != "")) || c.Origin == d.Name || c.Origin == c.CNAME {
			return errors.New("回源地址须为 IP 或独立域名，不能指回加速域名或 CDN CNAME")
		}
		if (c.Protocol != "https" && c.Protocol != "http") || c.Port < 1 || c.Port > 65535 || c.Cache < 0 || c.Cache > 31536000 {
			return errors.New("请检查回源协议、端口和缓存时间（0–31536000 秒）")
		}
	}
	return nil
}
func (d *Domain) check(now time.Time) {
	d.Warnings = []string{}
	today, _ := time.Parse(time.DateOnly, now.Format(time.DateOnly))
	for i, s := range []string{d.Expiry, d.Certificate} {
		label := []string{"域名", "证书"}[i]
		if s == "" {
			continue
		}
		t, e := time.Parse(time.DateOnly, s)
		if e != nil {
			continue
		}
		days := int(t.Sub(today).Hours() / 24)
		if days < 0 {
			d.Warnings = append(d.Warnings, label+"已过期")
		} else if days == 0 {
			d.Warnings = append(d.Warnings, label+"今日到期")
		} else if days <= 30 {
			d.Warnings = append(d.Warnings, fmt.Sprintf("%s %d 天后到期", label, days))
		}
	}
	if c := d.CDN; c != nil {
		matches := len(d.Records) == 1 && d.Records[0].Type == "CNAME" && d.Records[0].Value == c.CNAME
		if c.Enabled && !matches {
			d.Warnings = append(d.Warnings, "登记的 CNAME 未匹配")
		}
		if !c.Enabled && matches {
			d.Warnings = append(d.Warnings, "已暂停，仍指向 CDN")
		}
	}
}
func (a *workspace) domains() ([]Domain, error) {
	return readMany(a.db, "SELECT info FROM domains ORDER BY name", func(r *sql.Rows, v *Domain) error {
		var b string
		if err := r.Scan(&b); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(b), v); err != nil {
			return err
		}
		v.check(time.Now())
		return nil
	})
}
func (a *workspace) edgeRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/domains", func(w http.ResponseWriter, r *http.Request) { list, e := a.domains(); respond(w, list, e) })
	m.HandleFunc("POST /api/domains", func(w http.ResponseWriter, r *http.Request) {
		var d Domain
		if !decode(w, r, &d) {
			return
		}
		if err := d.validate(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		create := d.ID == ""
		if create {
			d.ID = uuid.NewString()
		}
		b, _ := json.Marshal(d)
		if len(b) > 65536 {
			http.Error(w, "记录过长", 400)
			return
		}
		q := "UPDATE domains SET name=?,info=? WHERE id=?"
		if create {
			q = "INSERT INTO domains(name,info,id) VALUES(?,?,?)"
		}
		res, e := a.db.Exec(q, d.Name, string(b), d.ID)
		if e != nil && strings.Contains(e.Error(), "UNIQUE") {
			http.Error(w, "该域名已登记，请编辑已有记录", 409)
			return
		}
		changed(w, res, e, d.ID)
	})
	m.HandleFunc("DELETE /api/domains/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		res, e := a.db.Exec("DELETE FROM domains WHERE id=?", id)
		changed(w, res, e, id)
	})
}
func (a *workspace) domainReport(t string) Report {
	p := Report{Tool: "domain_inventory", Mode: "本地规则"}
	rows, e := a.domains()
	if e != nil {
		p.Answer = "读取域名失败"
		return p
	}
	n, enabled, warning := 0, 0, 0
	for _, v := range rows {
		if strings.Contains(t, ".") && !strings.Contains(t, v.Name) {
			continue
		}
		n++
		label := "未登记 CDN"
		if v.CDN != nil {
			label = v.CDN.Provider + " · 暂停"
			if v.CDN.Enabled {
				enabled++
				label = v.CDN.Provider + " · 启用"
			}
		}
		if len(v.Warnings) > 0 {
			warning++
			label += " · " + strings.Join(v.Warnings, "、")
		}
		if len(p.Facts) < 20 {
			p.Facts = append(p.Facts, v.Name+" · "+label)
		}
	}
	p.Answer = fmt.Sprintf("本地匹配 %d 个域名，登记启用 CDN 的有 %d 个，存在提醒的有 %d 个。未验证线上状态。", n, enabled, warning)
	return p
}
