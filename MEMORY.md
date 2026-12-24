# Forrest 项目记忆

目标是将 Chat、AIOps 和只读 Agent 集成到同一运维工作台。优先验证真实数据与恢复路径。后续变更应保留现有告警、会话、资产、实验节点及密钥，禁止提交 data、.tools、.env、SSH 私钥、模型权重或虚拟机文件。

## 当前运行环境

- Windows 主机运行 Go 与 Vue，SQLite 存会话、知识、采样和任务，事件保存在 data/incidents.json。切换模型时提醒用户当前会话上下文会随请求发送。
- VMware NAT 三台 Ubuntu 24.04，地址从 192.168.15.31 到 .33。01 负责本地 Qwen 推理，02 承载 Docker 示例与可观测服务，03 是 K3s 控制平面。Windows Docker Desktop 已安装，重启后的引擎状态未验证。
- 新增资源巡检每分钟运行，可从 Agent 工具页调整。与既有 15 秒间隔 SSH 健康检查独立。不要把资产登记或命令未返回数据解释成健康。
- 启动入口 start-lab.cmd。项目专用 Go 在 .tools。使用 build.cmd、node smoke.mjs 和 docs/operations.md 的集成检查。GitHub 远端 q103413/chat-ai-ops，分支 main。
- 下一步可扩展单点登录、角色权限、审计和更大规模的采集器。当前为单机实验环境，不支持跨租户、任意命令或自动修复。

已部署 default/forrest-demo 三副本实验工作负载。管理操作限定为工作台人工确认的实验容器重启和 1–3 副本调整，模型和 MCP 不具备执行权限。
