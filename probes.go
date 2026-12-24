package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const loginURL = "https://192.168.15.31:19443/login"
const gatewayURL = "wss://192.168.15.32:19443/ws"

func probeTLS() *tls.Config {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if b, e := os.ReadFile("data/im-roots.pem"); e == nil {
		roots, _ := x509.SystemCertPool()
		if roots == nil {
			roots = x509.NewCertPool()
		}
		roots.AppendCertsFromPEM(b)
		cfg.RootCAs = roots
	}
	return cfg
}
func clientFor(cfg *tls.Config) *http.Client {
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func testLogin(ctx context.Context, c *http.Client, id string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, "POST", loginURL, strings.NewReader(id))
	res, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 100))
	if err != nil || res.StatusCode != 200 || uuid.Validate(string(b)) != nil {
		return "", errors.New("登录票据无效")
	}
	return string(b), nil
}
func conversation(ctx context.Context, offline bool) (string, error) {
	cfg := probeTLS()
	client := clientFor(cfg)
	deadline, _ := ctx.Deadline()
	connect := func(id string) (*websocket.Conn, error) {
		ticket, e := testLogin(ctx, client, id)
		if e != nil {
			return nil, errors.New("登录失败")
		}
		d := websocket.Dialer{TLSClientConfig: cfg}
		c, _, e := d.DialContext(ctx, gatewayURL+"?user="+id, http.Header{"Authorization": {ticket}})
		if e != nil {
			return nil, errors.New("WebSocket 鉴权或建连失败")
		}
		c.SetReadLimit(512)
		c.SetReadDeadline(deadline)
		c.SetWriteDeadline(deadline)
		if _, b, e := c.ReadMessage(); e != nil || string(b) != "ready" {
			c.Close()
			return nil, errors.New("信箱初始化失败")
		}
		return c, nil
	}
	a, e := connect("a-" + uuid.NewString())
	if e != nil {
		return "", e
	}
	defer a.Close()
	id := "b-" + uuid.NewString()
	var b *websocket.Conn
	if !offline {
		b, e = connect(id)
		if e != nil {
			return "", e
		}
		defer b.Close()
	}
	text := uuid.NewString()
	if e = a.WriteMessage(1, []byte(id+":"+text)); e != nil {
		return "", errors.New("发送失败")
	}
	if _, ack, e := a.ReadMessage(); e != nil || string(ack) != "ack:"+text {
		return "", errors.New("未收到匹配 ACK")
	}
	if offline {
		b, e = connect(id)
		if e != nil {
			return "", e
		}
		defer b.Close()
	}
	if _, data, e := b.ReadMessage(); e != nil || string(data) != text {
		return "", errors.New("收件内容校验失败")
	}
	if offline {
		return "离线发送 → ACK → 登录补发一致", nil
	}
	return "双端登录 → ACK → 在线收件一致", nil
}
func targetKey(kind, target string) (string, error) {
	fail := errors.New("目标格式错误，禁止凭据、地址范围或非指定协议")
	switch kind {
	case "HTTP", "WS":
		u, e := url.Parse(target)
		if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
			return "", fail
		}
		if kind == "HTTP" && (u.Scheme == "http" || u.Scheme == "https") || kind == "WS" && (u.Scheme == "ws" || u.Scheme == "wss") {
			return strings.ToLower(u.Host), nil
		}
	case "TCP", "TLS":
		h, p, e := net.SplitHostPort(target)
		port, _ := strconv.Atoi(p)
		if e == nil && h != "" && port > 0 && port <= 65535 {
			return strings.ToLower(target), nil
		}
	case "DNS":
		if fqdn(target) {
			return strings.ToLower(target), nil
		}
	case "IM", "OFFLINE", "LOGIN":
		if target == "im-lab" {
			return "im-lab", nil
		}
	case "K8S", "DOCKER":
		if target != "" {
			return "inventory", nil
		}
	}
	return "", fail
}
func allowed(kind, target string) error {
	k, e := targetKey(kind, target)
	if e != nil {
		return e
	}
	if k == "inventory" && (kind == "K8S" || kind == "DOCKER") {
		return nil
	}
	if _, err := os.Stat("data/im-roots.pem"); err == nil {
		switch k {
		case "im-lab", "192.168.15.31:19443", "192.168.15.32:19443", "192.168.15.33:19443":
			return nil
		}
	}
	b, _ := os.ReadFile("data/monitor-hosts.txt")
	for _, line := range strings.Split(string(b), "\n") {
		if strings.EqualFold(strings.TrimSpace(line), k) {
			return nil
		}
	}
	return fmt.Errorf("目标 %s 未授权，请将其单独写入 data/monitor-hosts.txt", k)
}
func assertJSON(b []byte, path, want string) bool {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return false
	}
	for _, k := range strings.Split(path, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		v, ok = m[k]
		if !ok {
			return false
		}
	}
	return fmt.Sprint(v) == want
}
func (a *workspace) probe(ctx context.Context, c Service, target string) (string, error) {
	if e := allowed(c.Kind, target); e != nil {
		return "", e
	}
	switch c.Kind {
	case "IM", "OFFLINE":
		return conversation(ctx, c.Kind == "OFFLINE")
	case "LOGIN":
		_, e := testLogin(ctx, clientFor(probeTLS()), "a-"+uuid.NewString())
		return "临时登录成功", e
	case "HTTP":
		req, e := http.NewRequestWithContext(ctx, "GET", target, nil)
		if e != nil {
			return "", e
		}
		res, e := clientFor(probeTLS()).Do(req)
		if e != nil {
			return "", e
		}
		defer res.Body.Close()
		if res.StatusCode != c.Code {
			return "", fmt.Errorf("HTTP %d，期望 %d", res.StatusCode, c.Code)
		}
		if c.Expect != "" || c.Path != "" {
			b, e := io.ReadAll(io.LimitReader(res.Body, 1<<20))
			if e != nil {
				return "", e
			}
			if c.Path != "" && !assertJSON(b, c.Path, c.Expect) || c.Path == "" && !strings.Contains(string(b), c.Expect) {
				return "", errors.New("响应断言失败")
			}
		}
		return fmt.Sprintf("HTTP %d", res.StatusCode), nil
	case "WS":
		if target == gatewayURL {
			target += "?user=probe"
		}
		d := websocket.Dialer{TLSClientConfig: probeTLS()}
		conn, _, e := d.DialContext(ctx, target, nil)
		if e != nil {
			return "", e
		}
		conn.Close()
		return "握手 101", nil
	case "DNS":
		ips, e := net.DefaultResolver.LookupHost(ctx, target)
		if e != nil {
			return "", e
		}
		if c.Expect != "" {
			found := false
			for _, ip := range ips {
				if ip == c.Expect {
					found = true
				}
			}
			if !found {
				return "", errors.New("未解析到期望 IP")
			}
		}
		return fmt.Sprintf("解析到 %d 个地址", len(ips)), nil
	case "TCP":
		conn, e := (&net.Dialer{}).DialContext(ctx, "tcp", target)
		if e != nil {
			return "", e
		}
		conn.Close()
		return "连接成功", nil
	case "TLS":
		conn, e := (&tls.Dialer{Config: probeTLS()}).DialContext(ctx, "tcp", target)
		if e != nil {
			return "", e
		}
		defer conn.Close()
		days := int(time.Until(conn.(*tls.Conn).ConnectionState().PeerCertificates[0].NotAfter).Hours() / 24)
		if days < c.CertDays {
			return "", fmt.Errorf("证书仅余 %d 天", days)
		}
		return fmt.Sprintf("证书有效，剩余 %d 天", days), nil
	case "K8S", "DOCKER":
		v := a.ops.get()
		if time.Since(v.At) > 150*time.Second {
			return "", errUnknown
		}
		for _, x := range discover(v) {
			if x.Kind == c.Kind && x.Target == target {
				if x.Good {
					return x.State, nil
				}
				return "", errors.New(x.State)
			}
		}
		if len(v.Errors) > 0 {
			return "", errUnknown
		}
		return "", errors.New("资源已不在清单中")
	}
	return "", errUnknown
}
