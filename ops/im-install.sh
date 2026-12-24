#!/bin/bash
set -eu
cd /home/ops/im-stage
install -d /opt/forrest-im
install -m755 imlab /opt/forrest-im/
install -m644 node.pem roots.pem /opt/forrest-im/
install -m400 -o root node.key /opt/forrest-im/
cat >/etc/systemd/system/forrest-im.service <<EOF
[Unit]
Description=Forrest synthetic IM $1
After=network-online.target
[Service]
DynamicUser=yes
WorkingDirectory=/opt/forrest-im
LoadCredential=tls.key:/opt/forrest-im/node.key
Environment=ROLE=$1 BIND=$2
ExecStart=/opt/forrest-im/imlab
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
PrivateTmp=true
[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable forrest-im
systemctl restart forrest-im
sleep 1
systemctl is-active forrest-im
