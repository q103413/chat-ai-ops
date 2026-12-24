# Forrest 项目记忆

目标是将 Chat、AIOps 和只读 Agent 集成到同一运维工作台。优先验证真实数据与恢复路径。后续变更应保留现有告警、会话、资产、实验节点及密钥，禁止提交 data、.tools、.env、SSH 私钥、模型权重或虚拟机文件。

## 当前运行环境

- Windows 主机运行 Go 与 Vue，SQLite 存会话、知识、采样和任务，事件保存在 data/incidents.json。切换模型时提醒用户当前会话上下文会随请求发送。
- VMware NAT 三台 Ubuntu 24.04，地址从 192.168.15.31 到 .33。01 负责本地 Qwen 推理，02 承载 Docker 示例与可观测服务，03 是 K3s 控制平面。Windows Docker Desktop 已安装，重启后的引擎状态未验证。
- 新增资源巡检每分钟运行，可从 Agent 工具页调整。与既有 15 秒间隔 SSH 健康检查独立。不要把资产登记或命令未返回数据解释成健康。
- 启动入口 start-lab.cmd。项目专用 Go 在 .tools。使用 build.cmd、node smoke.mjs 和 docs/operations.md 的集成检查。GitHub 远端 q103413/chat-ai-ops，分支 main。
- 下一步可扩展单点登录、角色权限、审计和更大规模的采集器。当前为单机实验环境，不支持跨租户、任意命令或自动修复。

已部署 default/forrest-demo 三副本实验工作负载。管理操作限定为工作台人工确认的实验容器重启和 1–3 副本调整，模型和 MCP 不具备执行权限。

域名与 CDN 以完整主机名为唯一键保存至 SQLite domains 表，入口为 /api/domains。提醒基于手工登记日期与本地配置；云端同步尚未启用。测试见 edge_test.go 和 edge-test.mjs。

## V0.4 业务监控

- business.go / business_api.go / probes.go / business.js 管理业务、定时检查、事件和页面。配置与 30 天采样在 SQLite，工作台启动时依据 data/im-roots.pem 一次性登记 IM 实验。
- 三节点独立 systemd 服务 forrest-im 分别承担 auth、gateway、mailbox，监听各自实验 IP 的 19443。仅使用临时测试身份，不是生产 IM。详情见 docs/business-monitoring.md。
- 自有目标使用 data/monitor-hosts.txt 显式授权。MONITOR_WEBHOOK 可选，不提交密钥和本地配置。服务发现复用现有 Kubernetes 与 Docker 快照。
- 演练 INC-0002 至 INC-0005 证明仅检查登录和连接会漏掉投递失败。关注实际收件证据、采样覆盖及未知状态。
