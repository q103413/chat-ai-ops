from http.server import BaseHTTPRequestHandler,HTTPServer
import os,sys,shutil
class Export(BaseHTTPRequestHandler):
 def do_GET(self):
  if self.client_address[0]!='192.168.15.32' or self.path!='/metrics':
   self.send_error(403);return
  mem={r.split(':')[0]:int(r.split()[1]) for r in open('/proc/meminfo')}
  disk=shutil.disk_usage('/')
  body=f"lab_memory_percent {100*(1-mem['MemAvailable']/mem['MemTotal'])}\nlab_disk_percent {disk.used*100/disk.total}\nlab_load {os.getloadavg()[0]}\n"
  self.send_response(200);self.send_header('Content-Type','text/plain; version=0.0.4');self.end_headers();self.wfile.write(body.encode())
HTTPServer((sys.argv[1],19100),Export).serve_forever()
