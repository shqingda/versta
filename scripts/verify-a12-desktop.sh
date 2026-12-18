#!/bin/bash
# Timed probe of the real desktop bridge, in an isolated non-activating app.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(mktemp -d /tmp/v13.XXXXXX)
trap 'rm -rf "$root"' EXIT
mkdir "$root"/{home,tmp,src}
rev=$(git rev-parse HEAD)
git archive "$rev" | tar xf - -C "$root/src"
cp -cR node_modules "$root/src/"
mkdir -p "$root/src/resources"
cp -cR resources/darwin-arm64 "$root/src/resources/"
python3 scripts/guard-preview.py "$root" "$root/src"
export GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)"
echo "source=$rev"
cd "$root/src"
sed -i '' -e '/^  updates: {/,/^  },/d' -e "s/com.shqingda.versta/com.versta.preview.${root##*.}/" mygo.config.ts
export A12_TRACE=${A12_TRACE:-0}
python3 - <<'PY'
import os
from pathlib import Path
def patch(path, old, new):
    p=Path(path)
    text=p.read_text()
    assert text.count(old)==1,old
    p.write_text(text.replace(old,new))
for name, anchor in [
    ("main","func main() {"),
    ("app","mygo.App.WhenReady(func() {"),
    ("kernel","store.InitTerminals(filepath.Join(dir, \"terminal-tabs.json\"))"),
    ("window","systemGlass(w)"),
    ("serve","go store.Serve(ctx, srv)"),
]:
    patch("cmd/versta/main.go",anchor,anchor+f'\n\tif len(os.Args) == 1 {{ println("A12_STAGE {name}", time.Now().UnixNano()) }}')
patch("cmd/versta/main.go","mygo.Bind(service)","mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)\n\tmygo.Bind(service)")
patch("cmd/versta/main.go",'Title:           "Versta",','Title: "Versta A12", DisableFocus: true,')
patch("cmd/versta/desktop.go",r'''func (host) CloseWindow() {
	if w := mygo.FocusedWindow(); w != nil {
		w.Close()
	}
}''','''func (host) CloseWindow() {
    println("A12_READY",time.Now().UnixNano())
    time.AfterFunc(time.Second, mygo.App.Quit)
}''')
if os.environ["A12_TRACE"]=="1":
    patch("view/service_composer.go","func (v *Versta) Steer(sessionID, text string) error {",
          'func (v *Versta) Steer(sessionID, text string) error {\n if sessionID=="A12" { println("A12_WEB",text); return nil }')
    patch("web/index.html","<head>",'<head><script>window.__head=performance.now()</script>')
    patch("web/src/main.tsx","async function show() {","const entry=performance.now(); async function show() {")
    patch("web/src/main.tsx",'  createRoot(', '  (window as any).__data=performance.now();\n  createRoot(')
patch("web/src/main.tsx","void show();",'''import { Versta } from "./mygo";
void show().then(() => {
  const ready = () => {
    if (!document.querySelector(".composer textarea:enabled") || document.visibilityState !== "visible")
      return requestAnimationFrame(ready);
    requestAnimationFrame(() => { void Versta.closeWindow(); });
  };
  requestAnimationFrame(ready);
});''')
if os.environ["A12_TRACE"]=="1":
    patch("web/src/main.tsx",'  const ready = () => {', '  let firstRaf = 0, textareaAt = 0, enabledAt = 0, visAt = 0;\n  const ready = () => {\n    if (!firstRaf) firstRaf = performance.now();\n    if (!textareaAt && document.querySelector(".composer textarea")) textareaAt = performance.now();\n    if (!enabledAt && document.querySelector(".composer textarea:enabled")) enabledAt = performance.now();\n    if (!visAt && document.visibilityState === "visible") visAt = performance.now();')
    patch("web/src/main.tsx","void Versta.closeWindow();", """void Versta.steer("A12", JSON.stringify({
        origin:performance.timeOrigin,head:(window as any).__head,entry,data:(window as any).__data,
        firstRaf,textareaAt,enabledAt,visAt,ready:performance.now()
    })).finally(()=>Versta.closeWindow());""")
PY
sandbox-exec -p '(version 1)(allow default)(deny network-outbound (remote ip "*:*"))' \
  env -i HOME="$root/home" TMPDIR="$root/tmp/" SHELL=/bin/sh LANG=en_US.UTF-8 \
  PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin OGMA_OFFLINE=1 \
  GOMODCACHE="$GOMODCACHE" GOCACHE="$GOCACHE" GOPROXY=off GOTOOLCHAIN=local \
  go tool mygo build -skip-dmg -platform darwin/arm64 >"$root/build.log" 2>&1 || { tail -15 "$root/build.log";exit 1; }
codesign --verify --deep --strict build/darwin-arm64/Versta.app
python3 - "$root" <<'PY'
from pathlib import Path
import re, subprocess, sys, time, threading
root=Path(sys.argv[1])
app=Path.cwd()/"build/darwin-arm64/Versta.app/Contents"
ogma=app/"Resources/ogma"
cmd=["/usr/bin/sandbox-exec","-p",'(version 1)(allow default)(deny network-outbound (remote ip "*:*"))',str(app/"MacOS/Versta")]
import os, json, shutil
trace=os.environ["A12_TRACE"]=="1"
if trace:
    original=app.parent
    sandbox=cmd[:3]
    for j in range(1,6):
        dst=root/f"copy{j}.app"
        shutil.copytree(original,dst,symlinks=True)
        if j >= 3:
            # Re-sign copies 3..5 with distinct identifiers to force a fresh cdhash.
            subprocess.run(["codesign","--force","--sign","-","-i",f"com.versta.preview.cdhash.{j}",str(dst/"Contents/MacOS/Versta")],check=True,capture_output=True)
for i in range(12 if trace else 3):
    if trace:
        j=i//2
        app=(root/f"copy{j}.app" if j else original)/"Contents"
        ogma=app/"Resources/ogma"
        wrapped=(i%2) != (j%2)
        cmd=(sandbox if wrapped else [])+[str(app/"MacOS/Versta")]
    p=root/str(i)
    for name in ("calc","home",".versta-offline"): (p/name).mkdir(parents=True)
    env=dict(HOME=str(p/"home"),TMPDIR=str(root/"tmp")+"/",SHELL="/bin/sh",PATH="/usr/bin:/bin:/usr/sbin:/sbin",
        LANG="en_US.UTF-8",OGMA_OFFLINE="1",VERSTA_DEMO=str(p),VERSTA_DEMO_MODE="offline",
        VERSTA_PREVIEW_APP_ID="com.versta.preview."+root.suffix[1:],
        VERSTA_OGMA_CMD=f"{ogma}/bin/bun --smol {ogma}/ogma.mjs",
        VERSTA_DEMO_FIXTURE=str(Path.cwd()/"ogma/testdata/fixture.mjs"))
    def run(*args):
        return subprocess.run(cmd+list(args),env=env,cwd=p,timeout=20,capture_output=True,check=True)
    def sample(label):
        start=time.time_ns()
        r=run()
        stamp=re.search(rb"A12_READY (\d+)",r.stderr)
        if not stamp: raise RuntimeError("missing ready event")
        stages=[f"{name.decode()}={(int(t)-start)/1e6:.1f}" for name,t in re.findall(rb"A12_STAGE (\w+) (\d+)",r.stderr)]
        if [s.split("=")[0] for s in stages] != ["main","app","kernel","serve","window"]:
            raise RuntimeError("incomplete desktop timings")
        print(i+1,label,round((int(stamp[1])-start)/1e6,2),"ms",*stages,flush=True)
    if trace:
        env["GODEBUG"]="inittrace=1"
        start=time.time_ns()
        proc=subprocess.Popen(cmd,env=env,cwd=p,stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
        spawned=time.time_ns()
        try: err=proc.communicate(timeout=15)[1]
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
            raise
        def ms(key):
            m=re.search(key+rb" (\d+)",err)
            if not m: raise RuntimeError((key,err[-350:]))
            return round((int(m[1])-start)/1e6,2)
        web=json.loads(re.search(rb"A12_WEB (.*)",err)[1])
        web["origin"]-=start/1e6
        init=re.findall(rb"^init (\S+) @([0-9.]+) ms clock, ([0-9.]+) ms",err.split(b"A12_STAGE main")[0],re.M)
        top_init=sorted([(float(x[2]),x[0].decode()) for x in init],reverse=True)[:5]
        print(json.dumps(dict(copy=j,resigned=j>=3,first=i%2==0,sandbox=wrapped,spawn=round((spawned-start)/1e6,2),
            main=ms(b"A12_STAGE main"),app=ms(b"A12_STAGE app"),kernel=ms(b"A12_STAGE kernel"),
            window=ms(b"A12_STAGE window"),serve=ms(b"A12_STAGE serve"),
            done=ms(b"A12_READY"),init_count=len(init),init_ms=round(sum(float(x[2]) for x in init),3),
            top_init=top_init if i==0 else None,
            web={k:round(v,2) for k,v in web.items()})),flush=True)
        continue
    sample("new_profile")
    (p/".versta-offline/daemon-mode.json").write_text('{"enabled":true}')
    daemon=subprocess.Popen(cmd+["--daemon"],cwd=p,env=env,stdout=subprocess.DEVNULL,stderr=None)
    # The shutdown client checks that the PID disappears. Reap concurrently
    # so a zombie owned by this harness cannot hold up its check.
    reaper=threading.Thread(target=daemon.wait,daemon=True)
    reaper.start()
    try:
        for _ in range(100):
            if daemon.poll() is not None: raise RuntimeError("daemon exited")
            try:
                run("--daemon-status")
                break
            except subprocess.CalledProcessError: time.sleep(.05)
        else: raise RuntimeError("daemon did not start")
        sample("reopen")
        try:
            run("--quit-daemon")
        except subprocess.CalledProcessError as e:
            print(e.stderr.decode(),file=sys.stderr)
            raise
        reaper.join(timeout=10)
        if daemon.returncode!=0: raise RuntimeError("daemon exit failed")
    finally:
        if daemon.poll() is None:
            daemon.kill()
            reaper.join()
PY
