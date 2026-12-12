#!/usr/bin/env python3
"""Measures Ogma's ACP process: start to `initialize`, `session/new`, and the
physical footprint after each (macOS `footprint`, as Activity Monitor counts).

  scripts/bench-ogma.py -- node --max-semi-space-size=1 ~/Projects/ogma/dist/ogma.mjs
  scripts/bench-ogma.py -n 5 -- bun ~/Projects/ogma/dist/ogma.mjs
"""
import argparse, json, os, re, select, subprocess, tempfile, time

def footprint(pid):
    out = subprocess.run(["footprint", "-p", str(pid)], capture_output=True, text=True).stdout
    m = re.search(r"(?:phys_footprint|Footprint):\s*([\d.]+)\s*(KB|MB|GB)", out)
    return float(m[1]) * {"KB": 1 / 1024, "MB": 1, "GB": 1024}[m[2]] if m else float("nan")

def call(p, i, method, params):
    p.stdin.write((json.dumps({"jsonrpc": "2.0", "id": i, "method": method, "params": params}) + "\n").encode())
    p.stdin.flush()
    while select.select([p.stdout], [], [], 15)[0]:
        line = p.stdout.readline()
        if not line:
            raise SystemExit("the process exited")
        d = json.loads(line)
        if d.get("id") == i and "method" not in d:
            if "error" in d:
                raise SystemExit(f"{method}: {d['error']}")
            return
    raise SystemExit(f"{method}: no answer in 15 s")

a = argparse.ArgumentParser()
a.add_argument("-n", type=int, default=3)
a.add_argument("cmd", nargs="+")
a = a.parse_args()
for _ in range(a.n):
    with tempfile.TemporaryDirectory() as home:
        t = time.time()
        p = subprocess.Popen([os.path.expanduser(c) for c in a.cmd] + ["--acp", "--home", home, "--cwd", home],
                             stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        try:
            call(p, 1, "initialize", {"protocolVersion": 2, "info": {"name": "bench", "version": "1"}, "capabilities": {}})
            t1 = time.time() - t; time.sleep(1.5); m1 = footprint(p.pid)
            t = time.time(); call(p, 2, "session/new", {"cwd": home, "mcpServers": []})
            t2 = time.time() - t; time.sleep(1.5)
            print(f"init {t1:.2f}s {m1:.0f}MB | session/new {t2:.2f}s {footprint(p.pid):.0f}MB")
        finally:
            p.kill(); p.wait()
