# Forrest AIOps · 三节点本地工作台

## V0.4 业务监控

进入「业务监控」选择 IM 即时通讯，点击「AI 巡检」，或在运维对话输入「检查 IM 全部业务」。三节点实验覆盖登录、网关、信箱、在线投递与离线补发，共 7 项。支持登记自有业务、添加多实例、资源发现、依赖拓扑、告警门限、Webhook、异常历史及可用率统计。

[业务接入、配置示例与演练记录](docs/business-monitoring.md)

## 运维平台

[工作台](http://127.0.0.1:17890) · [Grafana](http://127.0.0.1:17892/d/forrest/forrest-lab) · [部署与排查](docs/operations.md) · [项目记忆](MEMORY.md)

- 可观测中心展示 Prometheus 目标、Loki 健康日志以及 Grafana 仪表盘入口。
- Kubernetes 页面展示节点、Pod、Deployment 和 Service。Docker 页面展示容器、镜像、资源与实验日志。网络页面展示实验拓扑、地址、路由和三节点间的 ICMP 结果。
- Agent 工具页可维护本地手册、查询任务历史并调整只读采集计划。对话中输入「知识库 Docker」或「Kubernetes 状态」测试。资源清单的原文保留在本地工具结果，模型只收到汇总。知识库匹配内容会发送给所选模型。
- 应用与 SSH 隧道只绑定本机。此版本用于独立实验环境，不提供企业身份认证或多租户隔离。

## 启动和登录

双击 [start-lab.cmd](start-lab.cmd) 启动本机已经安装好的三台 VMware 虚拟机和后台工作台，打开 http://127.0.0.1:17890 。脚本跳过已运行的节点。开机后等待 Ubuntu、SSH 和模型服务就绪，第一次巡检可能需要一分钟。仅运行应用可在项目目录执行 start.cmd。不要同时运行两个后端。

- 双击 [login.cmd](login.cmd) 选择节点，或在 D:\aiops 执行 `python lab.py ssh 1`。末尾数字选 1、2 或 3。
- 用户名为 ops，SSH 采用每台独立的 Ed25519 密钥。控制台或 sudo 使用对应的随机密码。仅在本机私密终端执行 `python lab.py password 1` 后按提示输入对应主机名查看单台密码。不要将输出放入模型、聊天或工单。
- 本机密钥在当前用户的 .ssh\forrest-lab 下，私钥由目录权限保护，密码文件和模型 API 密钥使用 Windows 当前用户 DPAPI 加密。主机公钥从 VMware 串口输出固定到独立的 known_hosts。请备份原 Windows 用户凭据和密钥，禁止提交到 Git。
- VMware 文件在 .tools/lab/forrest-0N 中，系统盘按需增长。关机时先停止工作台，再使用 VMware 正常关闭客户机，或在节点内执行 sudo poweroff。不要直接删除磁盘、重装、挂载 installer.iso 或重新运行 .tools 下的初始化程序。
- Windows Docker Desktop 依赖 WSL 2。Windows 启用可选组件后需重启再启动 Docker Desktop 并检查 docker info。实验服务独立运行在第二台虚拟机上。

| 主机 | 地址 | 用途 |
| --- | --- | --- |
| forrest-01 | 192.168.15.31 | systemd 服务 forrest-model，CPU 模式 Qwen2.5 1.5B Instruct |
| forrest-02 | 192.168.15.32 | Docker Engine 和 Compose，在 /home/ops/demo 部署本仓库 demo 目录的 Go 服务 |
| forrest-03 | 192.168.15.33 | Linux 巡检与后续实验 |

三台均为 Ubuntu Server 24.04.5，2 vCPU、4 GiB 内存、32 GiB 虚拟磁盘。VMnet8 NAT 子网为 192.168.15.0/24。三台已组成 K3s 集群，forrest-03 是单控制平面，forrest-01、02 为工作节点。

## 体验

1. 在对话输入框下方选择本地 Qwen，输入“巡检三个节点，列出每台的内存与根分区使用率”。可以核对回答下方的工具原始读数。模型体量较小，结果需要核验。
2. 在服务器资产页面点击节点卡片查看最近 60 次采样。台账支持新增、修改、删除、名称与地址去重、检索、环境和状态筛选、分页。聊天中输入“资产 Ubuntu”查询清单。手动登记的资产不会自动获得 SSH 权限。
3. 左侧切换和搜索会话。点击会话记忆设置标题与长期背景。保存的历史和工具结果存放于 data/forrest.db。每次模型请求只携带本会话的长期记忆、最近六轮截断文本（每轮问题 240 字，回答 420 字）、当前问题和必要的工具摘要。切换模型会将这些内容发往新接口，建议切换供应商时新建对话。停止生成时未完成的回复不作为完整回合写入。
4. 模型配置支持添加多个 Chat Completions 兼容接口。填写完整 HTTPS 地址，回环地址可用 HTTP。支持 Bearer 密钥、流式 SSE 和非流式 JSON。也可在启动前配置 AI_URL、AI_MODEL、AI_KEY。首次连接失败会显示本地规则回退，生成中断会报告错误。浏览器和 Go 服务之间使用逐行 JSON。
5. 事件中心的“载入演示告警”只操作静态样本。在第二台机器执行 `cd ~/demo && sudo docker compose ps` 和 `curl -fsS http://127.0.0.1:18080/metrics` 可验证真实服务。要演练时仅停止 demo 容器，实验后及时恢复。仅本机工作台可在确认后重启实验容器或调整指定 Deployment 副本数。Agent 和 MCP 均无执行入口。

## 巡检与告警

data/lab.enabled 启用本地三节点监控和模型隧道。服务端通过独立的限制命令 SSH 密钥读取固定指标。每轮并发采集结束后等待 15 秒。SQLite 保留近 24 小时采样。连续三轮 SSH 采集异常、根分区至少 85%、内存至少 90% 或二号机 demo HTTP 检查失败，分别触发事件。连续三轮对应读数正常后进入待验证，手动填写处理措施和恢复依据才可关闭。平台不会自动修复服务。SSH 失联不等同于服务器宕机。

模型后端只监听一号机 127.0.0.1:18081。工作台通过 SSH 转发本机 127.0.0.1:17891。数据留在本机和虚拟机，除非自行添加并选择外部接口。工作台仅监听 127.0.0.1:17890，没有多用户授权，切勿映射到公网。会话、资产和告警记录不加密。模型密钥不会通过查询接口返回。不要在资产或会话中存放凭据。

外部 Alertmanager 可配置 ALERT_TOKEN 环境变量后向 POST /webhooks/alertmanager 发送带 Authorization: Bearer 令牌的 JSON。需同一主机网络空间。每条 alerts 项需带 fingerprint、startsAt、status、labels.alertname。按指纹和起始时间去重。外部告警只保存通知，恢复依据由操作人核对。事件快照位于 data/incidents.json。

## 开发

本机在 .tools 下有独立 Go 工具链。首次搭建应用可执行 python setup.py、npm ci --ignore-scripts 和 build.cmd。构建使用 Go 1.26 及以上、Node 22、Windows x64。build.cmd 运行 Vue 构建、Go 测试和编译，需先停止占用 forrest.exe 的实例。node smoke.mjs 在 17890 未占用时使用本机 Chrome 和临时数据进行端到端验证。独立部署应用不会自动创建实验节点或私钥。

启用输入框底部的 Agent 按钮后，平台会额外请求一次模型选择只读工具。工具名经过白名单过滤，最多组合三项，参数来自平台或用户选择。关闭后按关键词选择单个工具。模型只参与分析，不能下发命令。

## 域名与 CDN

在侧栏打开「域名与 CDN」，以完整域名为单位管理负责人、注册商、DNS 服务商、解析记录、域名和证书到期日。域名使用 ASCII 或 Punycode。支持 A、AAAA、CNAME、TXT，同一主机名不能混用 CNAME 与其他记录。

可登记加速服务商、加速 CNAME、回源主机、协议、端口、缓存秒数和启停状态。「填入 DNS 草稿」会替换当前编辑表单的解析记录，保存后才更新本地数据。「需关注」显示 30 天内到期、已过期、登记的 CNAME 与加速配置不匹配等情况。空日期不会产生提示。

对话中输入「域名」或「CDN www.example.com」查询。工具卡片列出最多 20 个域名，模型只收到工具汇总和用户输入的对话上下文。当前无外部 DNS 或 CDN 提供商连接，不检查实时证书、发布解析或清理线上缓存。
