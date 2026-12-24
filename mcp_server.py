"""Local read-only MCP server over stdio. Requires Python 3.10+."""
import json
import sys
import urllib.request

TOOLS = {
    "health": "Read latest node checks and incident counts",
    "inventory": "Read Kubernetes, Docker and network snapshots",
    "knowledge": "Search local runbooks by keyword",
}


def call(name, args):
    if name not in TOOLS:
        raise ValueError("Unknown tool")
    endpoint = "state" if name == "health" else "ops"
    with urllib.request.urlopen("http://127.0.0.1:17890/api/" + endpoint, timeout=5) as res:
        data = json.load(res)
    if name == "health":
        return {"lab": data["lab"], "active": sum(x["Status"] == "firing" for x in data["rows"])}
    if name == "inventory":
        return data["inventory"]
    query = args.get("query", "").strip().casefold()
    if not query:
        raise ValueError("Missing query")
    return [x for x in data["books"] or [] if query in (x["Title"] + x["Body"]).casefold()][:5]


def dispatch(req):
    method = req["method"]
    params = req.get("params", {})
    if method == "initialize":
        version = params.get("protocolVersion")
        return {"protocolVersion": version if version in ("2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25") else "2025-06-18",
                "capabilities": {"tools": {}}, "serverInfo": {"name": "forrest", "version": "0.3.0"}}
    if method == "ping":
        return {}
    if method == "tools/list":
        return {"tools": [{"name": key, "description": desc, "inputSchema": {
            "type": "object", "properties": {"query": {"type": "string"}} if key == "knowledge" else {},
            "required": ["query"] if key == "knowledge" else [], "additionalProperties": False}}
            for key, desc in TOOLS.items()]}
    if method == "tools/call":
        result = call(params["name"], params.get("arguments", {}))
        return {"content": [{"type": "text", "text": json.dumps(result, ensure_ascii=False)}]}
    raise LookupError()


if __name__ == "__main__":
    for line in sys.stdin.buffer:
        response = {"jsonrpc": "2.0", "id": None}
        try:
            request = json.loads(line)
            if "id" not in request:
                continue
            response["id"] = request["id"]
            response["result"] = dispatch(request)
        except LookupError:
            response["error"] = {"code": -32601, "message": "Method not found"}
        except Exception:
            response["error"] = {"code": -32603, "message": "Check arguments and local service"}
        print(json.dumps(response), flush=True)
