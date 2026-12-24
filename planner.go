package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Model output is a list of fixed read operations. No command, URL, host or
// query supplied by the model is ever interpreted as a tool argument.
func planTools(ctx context.Context, m Model, key string, q Question) []string {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var raw strings.Builder
	e := complete(ctx, m, key, []msg{
		{"system", `根据问题选择最多三个只读工具。仅输出工具名的 JSON 数组。lab_health 是节点内存、磁盘、负载和示例 HTTP 状态。list_assets 是资产登记汇总。list_incidents 是告警和事件汇总。inspect_incident 是指定或最近事件的证据。infrastructure 是容器与 Kubernetes 状态。runtime_info 是平台进程。示例：综合巡检和告警输出 ["lab_health","list_incidents"]。无需工具时输出 []。`},
		{"user", q.Text}}, func(delta string) error {
		if raw.Len()+len(delta) > 500 {
			return errors.New("plan limit")
		}
		raw.WriteString(delta)
		return nil
	})
	if e != nil {
		return nil
	}
	s := strings.TrimSpace(raw.String())
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "```json"), "```"))
	var list []string
	if json.Unmarshal([]byte(s), &list) != nil || len(list) > 3 {
		return nil
	}
	return list
}
func (a *workspace) collect(primary Report, q Question, rows []Incident, tools []string) []Report {
	out := []Report{}
	seen := map[string]bool{}
	if primary.Tool != "chat" {
		out = append(out, primary)
		seen[primary.Tool] = true
	}
	for _, tool := range tools {
		if len(out) >= 3 {
			break
		}
		if seen[tool] {
			continue
		}
		seen[tool] = true
		var x Report
		switch tool {
		case "list_incidents", "runtime_info":
			x = inspect(tool, "", rows)
		case "inspect_incident":
			for _, row := range rows {
				if strings.Contains(strings.ToLower(q.Text), strings.ToLower(row.ID)) {
					q.ID = row.ID
					break
				}
			}
			x = inspect(tool, q.ID, rows)
		case "infrastructure":
			x = a.infra()
		case "lab_health":
			x = a.lab.report()
		case "list_assets":
			x = a.tool(Question{Text: "资产"}, rows)
		default:
			continue
		}
		out = append(out, x)
	}
	if len(out) == 0 {
		return []Report{primary}
	}
	return out
}
func mergeReports(reports []Report) Report {
	if len(reports) == 1 {
		return reports[0]
	}
	p := Report{Mode: "本地规则"}
	var tools, answers []string
	for _, r := range reports {
		tools = append(tools, r.Tool)
		answers = append(answers, r.Answer)
		p.Facts = append(p.Facts, r.Tool+" · "+r.Answer)
		p.Facts = append(p.Facts, r.Facts...)
		if r.ID != "" {
			p.ID = r.ID
		}
	}
	p.Tool = strings.Join(tools, " + ")
	p.Answer = strings.Join(answers, "\n")
	return p
}
