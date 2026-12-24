#!/bin/bash
set -u
export PATH=/usr/local/bin:/usr/bin:/bin
case "$(hostname)" in
 forrest-03)
 echo '== nodes'
 k3s kubectl get nodes -o wide
 echo '== pods'
 k3s kubectl get pods -A -o wide
 echo '== services'
 k3s kubectl get svc -A
 echo '== deployments'
 k3s kubectl get deployment -A
 ;;
 forrest-02)
 echo '== containers'
 docker ps -a --format '{{.Names}}  {{.Image}}  {{.Status}}'
 echo '== images'
 docker images --format '{{.Repository}}:{{.Tag}}  {{.Size}}'
 echo '== resources'
 docker stats --no-stream --format '{{.Name}}  CPU {{.CPUPerc}}  MEM {{.MemUsage}}  NET {{.NetIO}}'
 echo '== logs'
 docker logs --tail 10 forrest-demo-1 2>&1
 curl -fsSG http://127.0.0.1:3100/loki/api/v1/query_range --data-urlencode 'query={job="forrest"} |= "forrest-demo GET"' --data-urlencode limit=8 | python3 -c 'import sys,json;print("\n".join(v[1] for x in json.load(sys.stdin)["data"]["result"] for v in x["values"]))'
 echo '== targets'
 curl -fsS http://127.0.0.1:9090/api/v1/targets | python3 -c 'import sys,json;print("\n".join(x["scrapeUrl"]+"  "+x["health"] for x in json.load(sys.stdin)["data"]["activeTargets"]))'
 ;;
esac
echo '== network'
ip -br -4 addr | head -10
ip route | head -10
for i in 31 32 33; do
 ping -n -c1 -W1 192.168.15.$i | grep 'bytes from' || echo "192.168.15.$i no reply"
done
