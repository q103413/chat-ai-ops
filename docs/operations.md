# 实验部署与验收

仓库提供应用、仪表盘和采集脚本。它不含已部署的 VMware 镜像、主机配置密钥或数据库。普通开发可不连接实验环境，先运行 README 中的构建及测试。以下是现有三节点的部署记录。

## 资源与通信

K3s v1.37.4+k3s1 使用官方 Linux amd64 二进制与配套离线镜像，03 运行 server，禁用 traefik 和 servicelb。01、02 的 agent 通过 03 的 6443 加入。令牌保存在节点的 root 私有文件。使用控制节点上的 sudo k3s kubectl get nodes 和 sudo k3s kubectl get pods -A 检查。控制面未做高可用。

三个节点的 lab-export.service 使用 nobody 运行 ops/export.py，参数为本机实验 IP，端口 19100，仅接受 02 的来源地址。只导出内存、根分区及一分钟负载。

02 上的 ops/install.sh 是首次部署脚本，需要 root 权限，预先将验证过的 Grafana 12.3.1、Prometheus Linux amd64 发布包以及 Loki Linux amd64 zip 放在 /home/ops 下，依次改名为 grafana.pkg、prom.pkg 和 loki.pkg。脚本会写入专用配置并随机生成管理密码，不要重复运行覆盖已有配置。复制 ops/lab.json 到 /opt/forrest/dashboards/。lab-logs.service 使用 nobody 和 systemd-journal 补充组运行 ops/logs.py，轮询 Docker 和 k3s-agent 日志及 /healthz，发送给本机 Loki。20 秒窗口是轻量采集，可能有缺漏。Prometheus 保留 7 天，Loki 未配置自动过期，需关注磁盘。

Prometheus、Grafana、Loki 分别监听 02 的回环 9090、3000、3100。Grafana 通过受限 SSH 隧道转发到 Windows 回环 17892，启用匿名只读 Viewer。不要暴露给不可信用户。节点 02 使用 systemctl status forrest-prom forrest-loki forrest-grafana lab-logs 排查。采集快照由三个节点的 /usr/local/bin/forrest-report 返回，源文件为 ops/report.sh。仅允许 root 写入该脚本。每节点使用独立 report-forrest-0N 密钥、固定主机公钥和 restrict 强制命令，仅能执行无参数报告脚本。额外的 grafana-tunnel 密钥仅用于 02 本机 Grafana 转发。

## MCP 与自动化

MCP 客户端使用 stdio，命令 python，参数为项目 mcp_server.py 的绝对路径。Windows 示例：

```json
{"mcpServers":{"forrest":{"command":"python","args":["D:\\aiops\\mcp_server.py"]}}}
```

工具 health 读取健康摘要，inventory 读取完整资源与拓扑，knowledge 接受 query 搜索本地手册。服务不允许远程执行。只给可信客户端使用，结果可能包含内部资产和日志。定时资源采集由应用进程执行，关闭应用后停止。每项最多显示 150 行，最新快照在内存，任务摘要最多 200 条。

## 实测清单

1. GET /api/state 检查三台 SSH 成功和二号机 HTTP healthy。
2. GET /api/ops 检查 inventory.Sections，三台节点 Ready，四个 Prometheus 目标 up，查看日志、容器和网络。
3. 在工作台打开 Grafana 仪表盘确认资源曲线。检查知识库搜索和采集任务历史。
4. 运行 node smoke.mjs 前停止本机工作台，测试会在独立目录运行，结束后重新启动 start-lab.cmd。

## 演示工作负载管理

将二号节点的 forrest-demo:latest 镜像用 docker save 导出，在三台机器上用 k3s ctr images import 导入。应用 ops/workload.yaml 到 default 命名空间。初始 3 副本，镜像不从外部拉取。Docker 单机实例独立运行。

仅本机工作台可调用 POST /api/control。界面要求人工确认，仅接受 demo-restart 或 scale-1、scale-2、scale-3。二号和三号节点分别使用 control-forrest-02、control-forrest-03 独立密钥，restrict 强制命令只向 root 持有的 /usr/local/bin/forrest-control 传一个参数，sudoers 精确限定主机各自支持的参数。命令见 ops/control.sh。操作结果进入最近 200 条任务记录。提交成功只表示命令已受理，需复核容器、Pod 和服务健康。切勿公开本机 API，来源校验不能代替用户身份认证。

## 域名和 CDN 台账

GET /api/domains 列出登记数据。POST /api/domains 不带 ID 时新增，带 ID 时全量替换该条配置。DELETE /api/domains/{id} 删除本地条目和内嵌 DNS、CDN 信息。所有日期按工作台本机日历日计算，页面每分钟刷新。不得将 API 密钥放进备注或解析值。尚未对接外部服务商。

业务监控专题见 [V0.4 指南](business-monitoring.md)，涵盖 IM 模拟服务、目标授权、SLA 口径及故障复现。
