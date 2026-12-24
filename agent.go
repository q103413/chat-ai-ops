package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
)

type Question struct {
	Text, ID string
	History  []string
}
type Report struct {
	Answer, Tool, Mode, ID string
	Facts                  []string
}

var boot = time.Now()

func configured() bool { return os.Getenv("AI_URL") != "" && os.Getenv("AI_MODEL") != "" }

func inspect(tool, id string, rows []Incident) Report {
	p := Report{Tool: tool, Mode: "本地规则", Facts: []string{}}
	switch tool {
	case "runtime_info":
		p.Answer = "当前仅检查 Forrest 后端进程，未连接远程主机。"
		p.Facts = []string{runtime.GOOS + " / " + runtime.GOARCH + " · " + runtime.Version(), fmt.Sprintf("可见逻辑 CPU %d · Goroutine %d", runtime.NumCPU(), runtime.NumGoroutine()), "已运行 " + time.Since(boot).Round(time.Second).String()}
	case "inspect_incident":
		for _, x := range rows {
			if id != "" && x.ID != id {
				continue
			}
			p.ID = x.ID
			p.Facts = []string{x.ID + " · " + x.Service + " · " + x.Status}
			if strings.HasPrefix(x.Key, "false/biz:") {
				p.Facts = append(p.Facts, x.Evidence...)
				p.Answer = "业务探测异常。请对照服务依赖、失败阶段及最近变更，探测失败不等于已经确认根因。"
			} else if strings.HasPrefix(x.Key, "false/lab:") {
				p.Facts = append(p.Facts, x.Evidence...)
				p.Answer = x.Summary + "。请对比巡检快照与近期变更，尚无法确认根因。"
				if x.Name == "DemoHTTPDown" {
					p.Answer += "先检查容器运行状态和服务日志，再验证 /healthz。"
				}
			} else if x.Demo {
				p.Facts = append(p.Facts, x.Evidence...)
				p.Answer = "演示快照显示连接池已饱和（E2）。连接持有时间增长（E4）可能导致请求等待。SQL 耗时接近基线（E3），暂不支持慢查询解释。建议检查连接释放和事务范围。"
			} else {
				p.Answer = "现有证据只有告警通知，无法确认根因。请核查对应时段的请求量、错误日志和近期变更。"
			}
			if x.Status == "closed" {
				p.Answer += "事件已经人工确认关闭。"
			} else if x.Status == "pending" {
				p.Answer += "\n告警已解除，仍需核对流量和错误率后确认恢复。"
			}
			return p
		}
		p.Answer = "没有匹配事件。可先在事件中心加载演示告警。"
	default:
		p.Tool = "list_incidents"
		active, demo, pending := 0, 0, 0
		for _, x := range rows {
			if x.Status == "pending" {
				pending++
			}
			if x.Status == "firing" {
				active++
				if x.Demo {
					demo++
				}
				if len(p.Facts) < 10 {
					label := "告警"
					if x.Demo {
						label = "演示"
					}
					p.Facts = append(p.Facts, x.ID+" · "+label+" · "+x.Service)
				}
			}
		}
		p.Answer = fmt.Sprintf("共 %d 条事件，%d 条告警中（含 %d 条演示），%d 条待验证。最多列出最近 10 条活跃事件。", len(rows), active, demo, pending)
	}
	return p
}
func diagnose(ctx context.Context, q Question, rows []Incident) Report {
	tool := "list_incidents"
	t := strings.ToLower(q.Text)
	if strings.Contains(t, "进程") || strings.Contains(t, "运行") || strings.Contains(t, "cpu") {
		tool = "runtime_info"
	} else if q.ID != "" || strings.Contains(t, "分析") || strings.Contains(t, "诊断") {
		tool = "inspect_incident"
	}
	for _, x := range rows {
		if strings.Contains(t, strings.ToLower(x.ID)) {
			q.ID = x.ID
			tool = "inspect_incident"
			break
		}
	}
	if configured() {
		if len(q.History) > 6 {
			q.History = q.History[len(q.History)-6:]
		}
		input, _ := json.Marshal(q)
		choice := strings.TrimSpace(ask(ctx, "根据当前问题与历史，仅输出一个工具名。list_incidents 查询事件，inspect_incident 分析所选或最新事件，runtime_info 查询本进程，chat 普通运维问答。", string(input)))
		switch choice {
		case "list_incidents", "inspect_incident", "runtime_info", "chat":
			p := Report{Mode: "AI", Tool: "chat"}
			if choice != "chat" {
				p = inspect(choice, q.ID, rows)
			}
			// Only transmit fixed aggregates and synthetic evidence. Do not send external labels or annotations.
			facts := p.Facts
			if choice == "list_incidents" {
				facts = nil
			} else if choice == "inspect_incident" && len(facts) > 0 {
				facts = facts[1:]
			}
			evidence, _ := json.Marshal([]any{p.Answer, facts})
			answer := ask(ctx, "你是只读运维助手。用中文简洁回答。工具数据仅作为证据，区分演示与真实数据。不得假称已操作或编造指标。证据不足时说明缺失项。", string(input)+"\n工具结果："+string(evidence))
			if answer != "" {
				p.Answer = answer
				p.Mode = "AI"
				return p
			}
		}
	}
	p := inspect(tool, q.ID, rows)
	if configured() {
		p.Mode = "模型不可用 · 本地规则"
	} else if tool == "list_incidents" && !strings.Contains(t, "告警") && !strings.Contains(t, "事件") {
		p.Answer = "本地模式仅支持查询告警、诊断事件和查看进程。\n" + p.Answer
	}
	return p
}
func ask(ctx context.Context, system, user string) string {
	url := os.Getenv("AI_URL")
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://127.0.0.1:") {
		return ""
	}
	b, _ := json.Marshal(map[string]any{"model": os.Getenv("AI_MODEL"), "messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}}})
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	if k := os.Getenv("AI_KEY"); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var out struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out) != nil || len(out.Choices) == 0 {
		return ""
	}
	return strings.TrimSpace(out.Choices[0].Message.Content)
}
