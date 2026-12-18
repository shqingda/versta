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
python3 - <<'PY'
from pathlib import Path
def patch(path, old, new):
    p=Path(path)
    text=p.read_text()
    assert text.count(old)==1,old
    p.write_text(text.replace(old,new))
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
patch("web/src/main.tsx","void show();",'''import { Versta } from "./mygo";
void show().then(() => {
  const ready = () => {
    if (!document.querySelector(".composer textarea:enabled") || document.visibilityState !== "visible")
      return requestAnimationFrame(ready);
    requestAnimationFrame(() => { void Versta.closeWindow(); });
  };
  requestAnimationFrame(ready);
});''')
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
for i in range(3):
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
        print(i+1,label,round((int(stamp[1])-start)/1e6,2),"ms",flush=True)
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
