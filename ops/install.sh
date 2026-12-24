#!/bin/bash
set -eu
cd /home/ops
base=/opt/forrest
mkdir -p $base/{grafana,prom,loki}
tar xzf grafana.pkg --strip-components=1 -C $base/grafana
tar xzf prom.pkg --strip-components=1 -C $base/prom
python3 -m zipfile -e loki.pkg $base/loki
chmod +x $base/loki/loki-linux-amd64
cd $base
id forrestobs >/dev/null 2>&1 || useradd --system -M -s /usr/sbin/nologin forrestobs
mkdir -p grafana/conf/provisioning/{datasources,dashboards} dashboards
cat > grafana/conf/provisioning/datasources/lab.yaml <<'EOF'
apiVersion: 1
datasources:
  - name: Prometheus
    type: prometheus
    uid: prom
    url: http://127.0.0.1:9090
    access: proxy
    isDefault: true
  - name: Loki
    type: loki
    uid: loki
    url: http://127.0.0.1:3100
    access: proxy
EOF
cat > grafana/conf/provisioning/dashboards/lab.yaml <<'EOF'
apiVersion: 1
providers:
  - name: Lab
    type: file
    options:
      path: /opt/forrest/dashboards
EOF
cat > prom.yml <<'EOF'
global:
  scrape_interval: 15s
scrape_configs:
  - job_name: forrest-demo
    static_configs:
      - targets: ['127.0.0.1:18080']
  - job_name: linux
    static_configs:
      - targets: ['192.168.15.31:19100','192.168.15.32:19100','192.168.15.33:19100']
EOF
cat > loki.yml <<'EOF'
auth_enabled: false
server:
  http_listen_address: 127.0.0.1
  http_listen_port: 3100
  grpc_listen_address: 127.0.0.1
common:
  instance_addr: 127.0.0.1
  path_prefix: /var/lib/forrest-loki
  storage:
    filesystem:
      chunks_directory: /var/lib/forrest-loki/chunks
      rules_directory: /var/lib/forrest-loki/rules
  replication_factor: 1
  ring:
    kvstore:
      store: inmemory
schema_config:
  configs:
    - from: 2024-01-01
      store: tsdb
      object_store: filesystem
      schema: v13
      index:
        prefix: idx_
        period: 24h
analytics:
  reporting_enabled: false
EOF
cat > grafana/custom.ini <<EOF
[server]
http_addr = 127.0.0.1
http_port = 3000
[security]
admin_password = $(openssl rand -hex 24)
[auth.anonymous]
enabled = true
org_role = Viewer
[analytics]
reporting_enabled = false
[paths]
data = /var/lib/forrest-grafana
logs = /var/lib/forrest-grafana/logs
plugins = /var/lib/forrest-grafana/plugins
EOF
chown root:forrestobs grafana/custom.ini
chmod 640 grafana/custom.ini
unit(){
cat >/etc/systemd/system/forrest-$1.service <<EOF
[Unit]
After=network.target
[Service]
User=forrestobs
WorkingDirectory=/opt/forrest
StateDirectory=forrest-$1
ExecStart=/opt/forrest/$2
Restart=on-failure
RestartSec=10
NoNewPrivileges=true
[Install]
WantedBy=multi-user.target
EOF
}
unit prom 'prom/prometheus --config.file=prom.yml --storage.tsdb.path=/var/lib/forrest-prom --storage.tsdb.retention.time=7d --web.listen-address=127.0.0.1:9090'
unit grafana 'grafana/bin/grafana server --homepath=/opt/forrest/grafana --config=/opt/forrest/grafana/custom.ini'
unit loki 'loki/loki-linux-amd64 -config.file=loki.yml'
systemctl daemon-reload
systemctl enable --now forrest-{prom,grafana,loki}
