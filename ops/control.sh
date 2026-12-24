#!/bin/sh
set -eu
export PATH=/usr/local/bin:/usr/bin:/bin
case "$(hostname):$1" in
 forrest-02:demo-restart) exec docker restart --timeout 5 forrest-demo-1 ;;
 forrest-03:scale-[123]) exec k3s kubectl -n default scale deployment/forrest-demo --replicas="${1#scale-}" ;;
 *) exit 1 ;;
esac
