// A small, isolated HTTP target for a real container availability drill.
package main

import (
 "fmt"
 "log"
 "net/http"
 "sync/atomic"
 "time"
)
func main(){
 var checks atomic.Uint64
 m:=http.NewServeMux()
 m.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){checks.Add(1);fmt.Fprintln(w,"ok")})
 m.HandleFunc("GET /metrics",func(w http.ResponseWriter,r *http.Request){fmt.Fprintf(w,"# TYPE forrest_health_checks_total counter\nforrest_health_checks_total %d\n",checks.Load())})
 log.Fatal((&http.Server{Addr:":8080",Handler:m,ReadHeaderTimeout:3*time.Second}).ListenAndServe())
}
