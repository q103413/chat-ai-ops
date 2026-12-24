// Three isolated synthetic services. No production identities or messages.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var mu sync.Mutex
var tickets = map[string]time.Time{}
var pending = map[string]string{}
var peers = map[string]*websocket.Conn{}
var client *http.Client

func relay(url, body string) (string, bool) {
	res, e := client.Post(url, "text/plain", strings.NewReader(body))
	if e != nil {
		return "", false
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 256))
	return string(b), e == nil && res.StatusCode == 200
}
func name(v string) bool {
	return len(v) == 38 && (strings.HasPrefix(v, "a-") || strings.HasPrefix(v, "b-")) && uuid.Validate(v[2:]) == nil
}
func gateway(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("user")
	if id == "probe" {
		c, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if e == nil {
			c.Close()
		}
		return
	}
	if !name(id) {
		http.Error(w, "invalid user", 400)
		return
	}
	if _, ok := relay("https://192.168.15.31:19443/verify", id+":"+r.Header.Get("Authorization")); !ok {
		http.Error(w, "invalid ticket", 401)
		return
	}
	c, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if e != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(256)
	c.SetReadDeadline(time.Now().Add(20 * time.Second))
	mu.Lock()
	peers[id] = c
	body, ok := relay("https://192.168.15.33:19443/take", id)
	if ok {
		write(c, "ready")
		if body != "" {
			write(c, body)
		}
	}
	mu.Unlock()
	defer func() {
		mu.Lock()
		if peers[id] == c {
			delete(peers, id)
		}
		mu.Unlock()
	}()
	if !ok {
		return
	}
	for {
		_, b, e := c.ReadMessage()
		if e != nil {
			return
		}
		dst, text, ok := strings.Cut(string(b), ":")
		if !ok || !name(dst) || uuid.Validate(text) != nil {
			return
		}
		mu.Lock()
		if peer := peers[dst]; peer != nil {
			ok = write(peer, text)
		} else {
			_, ok = relay("https://192.168.15.33:19443/save", string(b))
		}
		if ok {
			write(c, "ack:"+text)
		}
		mu.Unlock()
		if !ok {
			return
		}
	}
}
func write(c *websocket.Conn, s string) bool {
	c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	return c.WriteMessage(1, []byte(s)) == nil
}
func main() {
	roots := x509.NewCertPool()
	b, e := os.ReadFile("roots.pem")
	if e != nil || !roots.AppendCertsFromPEM(b) {
		log.Fatal("roots")
	}
	client = &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	role := os.Getenv("ROLE")
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, role+":ok") })
	if role == "gateway" {
		m.HandleFunc("GET /ws", gateway)
	}
	m.HandleFunc("POST /", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 256))
		s := string(b)
		id, v, _ := strings.Cut(s, ":")
		if !name(id) {
			http.Error(w, "invalid", 400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch role + r.URL.Path {
		case "auth/login":
			if len(tickets) >= 512 {
				http.Error(w, "busy", 429)
				return
			}
			ticket := uuid.NewString()
			tickets[id+":"+ticket] = time.Now().Add(time.Minute)
			io.WriteString(w, ticket)
		case "auth/verify":
			if time.Now().After(tickets[s]) {
				http.Error(w, "expired", 401)
				return
			}
			delete(tickets, s)
		case "mailbox/save":
			if len(pending) >= 512 || uuid.Validate(v) != nil {
				http.Error(w, "invalid", 400)
				return
			}
			pending[id] = v
			time.AfterFunc(time.Minute, func() { mu.Lock(); delete(pending, id); mu.Unlock() })
		case "mailbox/take":
			io.WriteString(w, pending[id])
			delete(pending, id)
		default:
			http.NotFound(w, r)
		}
	})
	go func() {
		for range time.Tick(30 * time.Second) {
			mu.Lock()
			for k, v := range tickets {
				if time.Now().After(v) {
					delete(tickets, k)
				}
			}
			mu.Unlock()
		}
	}()
	server := &http.Server{Addr: os.Getenv("BIND") + ":19443", Handler: m, ReadTimeout: 5 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	log.Fatal(server.ListenAndServeTLS("node.pem", os.Getenv("CREDENTIALS_DIRECTORY")+"/tls.key"))
}
