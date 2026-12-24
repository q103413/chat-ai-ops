package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Sample struct {
	Name, Host, HTTP  string
	OK                bool
	Load              float64
	RAM, Disk, Uptime int
	Checked           time.Time
}
type Lab struct {
	sync.RWMutex
	last []Sample
}

func (l *Lab) snapshot() []Sample { l.RLock(); defer l.RUnlock(); return append([]Sample{}, l.last...) }
func pollNode(keys string, i int) Sample {
	x := Sample{Name: fmt.Sprintf("forrest-%02d", i), Host: fmt.Sprintf("192.168.15.%d", 30+i)}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	ssh := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe"), "-F", "NUL", "-o", "IdentitiesOnly=yes", "-o", "ConnectTimeout=6", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile="+filepath.Join(keys, "known_hosts"), "-i", filepath.Join(keys, "probe-"+x.Name), "ops@"+x.Host, "inspect")
	ssh.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := ssh.Output()
	x.Checked = time.Now()
	if e != nil {
		return x
	}
	var host, service string
	scanner := strings.NewReader(string(b))
	_, e = fmt.Fscan(scanner, &host, &x.Load, &x.RAM, &x.Disk, &x.Uptime, &service)
	if i == 2 {
		fmt.Fscan(scanner, &x.HTTP)
		if x.HTTP != "healthy" && x.HTTP != "failed" {
			x.HTTP = "unknown"
		}
	}
	x.OK = e == nil && host == x.Name && service == "active" && x.RAM >= 0 && x.RAM <= 100 && x.Disk >= 0 && x.Disk <= 100
	return x
}
func (l *Lab) report() Report {
	p := Report{Mode: "本地规则", Tool: "lab_health", Answer: "暂无实验节点巡检结果。"}
	samples := l.snapshot()
	if len(samples) == 0 {
		return p
	}
	ok := 0
	for _, x := range samples {
		line := x.Name + " · 采集失败，不能判定主机离线"
		if time.Since(x.Checked) > 90*time.Second {
			line = x.Name + " · 快照过期"
		} else if x.OK {
			ok++
			line = fmt.Sprintf("%s · 1 分钟负载 %.2f · 内存 %d%% · 根分区 %d%% · 已运行 %d 分钟", x.Name, x.Load, x.RAM, x.Disk, x.Uptime/60)
		}
		if x.OK && x.HTTP != "" {
			line += " · demo HTTP " + x.HTTP
		}
		p.Facts = append(p.Facts, line+" · "+x.Checked.Format("15:04:05"))
	}
	p.Answer = fmt.Sprintf("最近一次巡检，%d/%d 台节点返回有效数据。负载为 1 分钟平均值，HTTP 探测仅覆盖实验服务。", ok, len(samples))
	return p
}
func (s *Store) monitor() {
	home, e := os.UserHomeDir()
	if e != nil {
		return
	}
	keys := filepath.Join(home, ".ssh", "forrest-lab")
	if _, e := os.Stat("data/lab.enabled"); e != nil {
		return
	}
	if _, e := os.Stat(filepath.Join(keys, "known_hosts")); e != nil {
		return
	}
	counts := map[string]int{}
	for {
		samples := make([]Sample, 3)
		var wg sync.WaitGroup
		for i := range samples {
			wg.Add(1)
			go func() { defer wg.Done(); samples[i] = pollNode(keys, i+1) }()
		}
		wg.Wait()
		s.app.lab.Lock()
		s.app.lab.last = samples
		s.app.lab.Unlock()
		s.app.recordSamples(samples)
		for _, x := range samples {
			s.check(counts, x, "ProbeFailed", !x.OK, "连续三轮未获取有效 SSH 巡检数据")
			if x.OK {
				if x.HTTP == "healthy" || x.HTTP == "failed" {
					s.check(counts, x, "DemoHTTPDown", x.HTTP == "failed", "示例容器 /healthz 连续三轮请求失败")
				}
				s.check(counts, x, "HighDisk", x.Disk >= 85, "根分区使用率连续三轮达到 85%")
				s.check(counts, x, "HighMemory", x.RAM >= 90, "内存使用率连续三轮达到 90%")
			}
		}
		time.Sleep(15 * time.Second)
	}
}
func (s *Store) check(counts map[string]int, x Sample, rule string, bad bool, summary string) {
	key := "lab:" + x.Name + ":" + rule
	if bad {
		counts[key] = max(counts[key], 0) + 1
	} else {
		counts[key] = min(counts[key], 0) - 1
	}
	if counts[key] > -3 && counts[key] < 3 {
		return
	}
	var started time.Time
	for _, v := range s.list() {
		if strings.HasPrefix(v.Key, "false/"+key+"/") && v.Status == "firing" {
			started = v.Start
			break
		}
	}
	if bad != started.IsZero() {
		return
	}
	a := Alert{sample: &x, Fingerprint: key, Status: "firing", StartsAt: time.Now().UTC(), Labels: map[string]string{"alertname": rule, "environment": "vmware-lab", "service": x.Name, "severity": "warning"}, Annotations: map[string]string{"summary": summary}}
	if !bad {
		a.Status = "resolved"
		a.StartsAt = started
		a.EndsAt = time.Now().UTC()
	}
	if err := s.apply([]Alert{a}, false); err != nil {
		log.Print("monitor: ", err)
	}
}

func modelTunnel() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	keys := filepath.Join(home, ".ssh", "forrest-lab")
	if _, err = os.Stat("data/lab.enabled"); err != nil {
		return
	}
	if _, err = os.Stat(filepath.Join(keys, "model-tunnel")); err != nil {
		return
	}
	for {
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe"), "-F", "NUL", "-N", "-T", "-o", "ExitOnForwardFailure=yes", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=2", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6", "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile="+filepath.Join(keys, "known_hosts"), "-i", filepath.Join(keys, "model-tunnel"), "-L", "127.0.0.1:17891:127.0.0.1:18081", "ops@192.168.15.31")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		cmd.Run()
		time.Sleep(20 * time.Second)
	}
}
