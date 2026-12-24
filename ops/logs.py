import subprocess,json,time,urllib.request as u
while True:
 try:
  rows=subprocess.check_output(['journalctl','-u','docker','-u','k3s-agent','--since','20 seconds ago','-o','json','--no-pager','-n','40'],timeout=6)
  lines=[json.loads(r) for r in rows.splitlines()]
  values=[[str(int(r['__REALTIME_TIMESTAMP'])*1000),str(r.get('MESSAGE',''))[:1500]] for r in lines]
  try: status=u.urlopen('http://127.0.0.1:18080/healthz',timeout=2).status
  except Exception:status='unavailable'
  values.append([str(time.time_ns()),f'forrest-demo GET /healthz {status}'])
  data={'streams':[{'stream':{'job':'forrest','node':'forrest-02'},'values':values}]}
  u.urlopen(u.Request('http://127.0.0.1:3100/loki/api/v1/push',data=json.dumps(data).encode(),headers={'Content-Type':'application/json'}),timeout=5).close()
 except Exception as e: print(type(e).__name__,flush=True)
 time.sleep(20)
