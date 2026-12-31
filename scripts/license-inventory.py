"""Offline inventory of darwin-arm64 runtime dependencies. Run after installing
both workspaces and, preferably, building the app. No package code is imported.
OGMA_DIR and RG_BIN have the same meanings as in bundle-ogma.sh.
"""

import argparse
from collections import Counter, deque
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess

root = Path(__file__).resolve().parents[1]
ogma = Path(os.environ.get("OGMA_DIR", root.parent / "ogma")).resolve()
app = root / "build/darwin-arm64/Versta.app/Contents"
out = root / "build/licenses"
notice_name = re.compile(r"^(licen[sc]e|unlicense|copying|copyright|notice|third[-_]?party)", re.I)
external = {"playwright", "playwright-core", "node-pty"}  # bundle-ogma.sh
rows, gaps, optional_peers = [], set(), set()


def run(*args):
    return subprocess.check_output(args, cwd=root, text=True, env=dict(
        os.environ, GOPROXY="off", GOOS="darwin", GOARCH="arm64")).strip()


def texts(folder):
    if not folder.is_dir():
        return []
    return sorted(f for f in folder.iterdir() if f.is_file() and notice_name.match(f.name)
                  and f.suffix.lower() in {"", ".md", ".txt", ".rst", ".pi-tui"})


def identify(text):
    """Hints for modules without an SPDX declaration. Leave unclear text open."""
    plain = " ".join(text.split())
    if match := re.search(r"SPDX-License-Identifier: ([^\n]+)", text):
        return match[1].strip()
    if plain.startswith("This project is dual-licensed under the Unlicense and MIT"):
        return "Unlicense OR MIT"
    if plain.startswith("The MCP project is undergoing a licensing transition"):
        return "Apache-2.0 AND MIT"
    if plain.startswith("Apache License Version 2.0"):
        return "Apache-2.0"
    if plain.startswith("MIT No Attribution"):
        return "MIT-0"
    if "Permission is hereby granted, free of charge" in plain and "THE SOFTWARE IS PROVIDED" in plain:
        return "MIT"
    if "Redistribution and use in source and binary forms" in plain and "Neither the name" in plain:
        return "BSD-3-Clause"
    return "NOASSERTION"


def record(scope, name, version, files, declared="", note=""):
    spdx = declared or (identify(files[0].read_text(errors="replace")) if files else "NOASSERTION")
    if not files or spdx == "NOASSERTION":
        gaps.add(f"{name}@{version} 缺少" + ("本地许可文本" if not files else "可识别的 SPDX 标识"))
    rows.append(dict(scope=scope, name=name, version=version, spdx=spdx,
                     basis="package.json" if declared else "text hint", note=note, files=files))


def go_packages(bundle):
    # Include the update-enabled release build, excluding tools and tests.
    fmt = '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}\t{{.Module.Version}}\t{{.Module.Dir}}{{end}}{{end}}'
    modules = run("go", "list", "-mod=readonly", "-tags=mygo_updates", "-deps", "-f", fmt, "./cmd/versta")
    expected = set()
    for line in sorted(set(modules.splitlines()) - {""}):
        name, version, folder = line.split("\t")
        expected.add((name, version))
        record("Versta Go", name, version, texts(Path(folder)))
    goroot = Path(run("go", "env", "GOROOT"))
    files = texts(goroot) or (texts(goroot.parent) if goroot.name == "libexec" else [])
    record("Runtime", "Go", run("go", "env", "GOVERSION"), files)
    if bundle:
        return  # The desktop binary on disk may still be from a previous build.
    binary = app / "MacOS/Versta"
    if binary.exists():
        linked = {tuple(line.split()[1:3]) for line in run("go", "version", "-m", binary).splitlines()
                  if line.strip().startswith("dep\t")}
        for name, version in linked ^ expected:
            gaps.add(f"{name}@{version} 仅见于" + ("本地应用" if (name, version) in linked else "当前源码"))
    else:
        gaps.add("未找到本地应用，未比对 Go 模块与二进制版本")


def resolve(folder, base, name):
    while folder.is_relative_to(base):
        pkg = folder / "node_modules" / name
        if (pkg / "package.json").is_file():
            return pkg.resolve()
        folder = folder.parent


def packages(scope, base):
    if not (base / "package.json").is_file():
        gaps.add(f"{scope} 缺少 package.json")
        return
    pending = deque([(base, False)] + [(p.parent, False) for p in sorted(base.glob("packages/*/package.json"))])
    seen, found = set(), {}
    while pending:
        folder, excluded = pending.popleft()
        if (folder, excluded) in seen:
            continue
        seen.add((folder, excluded))
        data = json.loads((folder / "package.json").read_text())
        if folder != base and not (folder.parent == base / "packages" and data.get("private")):
            key = data["name"], data["version"]
            if key not in found or not excluded:
                found[key] = folder, data.get("license"), excluded
        for key in ("dependencies", "optionalDependencies", "peerDependencies"):
            for dep, requested in data.get(key, {}).items():
                if key == "peerDependencies" and dep.startswith("@types/"):
                    continue  # type declarations do not go into the runtime bundle
                target = resolve(folder, base, dep)
                if target:
                    pending.append((target, excluded or scope == "Ogma" and dep in external))
                elif key == "peerDependencies" and data.get("peerDependenciesMeta", {}).get(dep, {}).get("optional") is True:
                    optional_peers.add(f"{scope} / {data['name']}@{data['version']} → {dep}@{requested}")
                else:
                    label = "可选依赖未安装" if key == "optionalDependencies" else "依赖未安装"
                    gaps.add(f"{scope} / {data['name']} 的{label} {dep}")
    for (name, version), (folder, license_id, excluded) in sorted(found.items()):
        note = "打包时外置的模块或其依赖" if excluded else ""
        if name == "lucide-react":
            note = "LICENSE 另列源自 Feather 的图标与 MIT 声明"
        record(scope, name, version, texts(folder), license_id, note)


def bun_notices(folder, version):
    files = texts(folder)
    if files or version != "1.5.0":
        return files, ""
    # The npm binary omits LICENSE.md. Match the exact upstream revision
    # reported by the pinned bun --revision, without running it in this scan.
    url = "https://github.com/oven-sh/bun/blob/9749a871ac9f4fec0bc51eea60116890314e5e37/LICENSE.md"
    digest = "16f24303cf09bbea532339982d76693e126fc8baa86238279419fa86926eb1ff"
    path = root / "scripts/licenses/bun-1.5.0/LICENSE.md"
    if not path.is_file() or hashlib.sha256(path.read_bytes()).hexdigest() != digest:
        gaps.add(f"Bun {version} 上游文件缺失或 SHA-256 不匹配，未收录 {path.name}")
        return [], ""
    return [path], f"[上游 LICENSE.md]({url}) 含 Bun 的 MIT 声明及链接组件说明"


def runtimes():
    bun = root / "node_modules/@oven/bun-darwin-aarch64"
    if (bun / "package.json").is_file():
        data = json.loads((bun / "package.json").read_text())
        expected = json.loads((root / "package.json").read_text())["devDependencies"][data["name"]]
        if data["version"] != expected or not (bun / "bin/bun").is_file():
            gaps.add("Bun 二进制缺失或安装版本与项目固定版本不同")
        files, note = bun_notices(bun, data["version"])
        record("Runtime", data["name"], data["version"], files, data.get("license"), note)
    else:
        gaps.add("缺少打包用的 Bun 安装包")
    rg = next((Path(p).resolve() for p in [os.getenv("RG_BIN"), app / "Resources/ogma/bin/rg",
               root / "resources/darwin-arm64/ogma/bin/rg", shutil.which("rg")] if p and Path(p).is_file()), None)
    if rg:
        info = run(str(rg), "--version")
        version = info.split()[1]
        files = texts(rg.parent.parent) if rg.parent.name == "bin" else []
        note = str(rg)
        if version == "16.0.0" and "rev 669cb4c755" in info:
            files = texts(root / "scripts/licenses/ripgrep-16.0.0")
            note = "[上游 arm64 压缩包](https://github.com/BurntSushi/ripgrep/releases/tag/16.0.0) 中的许可文本"
        if not files:
            for prefix in ("/opt/homebrew", "/usr/local"):
                files = texts(Path(prefix) / "Cellar/ripgrep" / version)
                if files:
                    note += " (同版本 Homebrew 许可文本供参考，未确认二进制来源)"
                    break
        record("Runtime", "ripgrep", version, files, note=note)
        if "+pcre2" in info:
            pcre = run(str(rg), "--pcre2-version").split()[1]
            if pcre == "10.45":
                record("Runtime", "PCRE2", pcre, texts(root / "scripts/licenses/pcre2-10.45"),
                       "BSD-3-Clause WITH PCRE2-exception",
                       "[上游许可](https://github.com/PCRE2Project/pcre2/blob/pcre2-10.45/LICENCE.md)，由 ripgrep 使用")
            else:
                gaps.add(f"需核对 ripgrep 使用的 PCRE2 {pcre} 许可")
    else:
        gaps.add("未找到 rg 二进制")
    tui = ogma / "packages/tui/src"
    port = tui / "terminal/process-terminal.ts"
    version = re.search(r"pi-tui\s+// ([0-9.]+)", port.read_text()) if port.is_file() else None
    record("Ogma vendored", "pi-tui", version[1] if version else "unknown", texts(tui), note="Ogma 的移植代码")


def write():
    out.mkdir(parents=True, exist_ok=True)
    rows.sort(key=lambda row: (row["scope"], row["name"], row["version"]))
    gaps.add("按本地依赖图统计，未逐文件核对打包裁剪结果、内嵌代码、字体或所有子目录的声明")
    gaps.add("已收录 Bun 链接说明和 ripgrep 的 PCRE2 许可，未逐项核对全部静态链接组件")
    pinned = (root / "scripts/ogma.ref").read_text().strip()
    current = run("git", "-C", str(ogma), "rev-parse", "HEAD") if (ogma / ".git").exists() else "unknown"
    if pinned != current:
        gaps.add(f"本地 Ogma 与 scripts/ogma.ref 不一致，固定版本为 {pinned}")
    report = ["# Versta 第三方依赖本地清单", "", f"darwin-arm64，Ogma {current}", "",
              "在 Versta 目录运行 `python3 -B scripts/license-inventory.py` 可重新生成。仅统计已安装的生产依赖，跳过开发工具和类型声明包。",
              "SPDX 来自包声明或许可文本特征，供人工核查。原文行号对应 NOTICES.txt，来源路径和摘要见 inventory.json。",
              "", "## 待核对", "", *["- " + gap for gap in sorted(gaps)]]
    if optional_peers:
        report.extend(["", "## 未安装的可选 peer 依赖", "", *["- " + dep for dep in sorted(optional_peers)]])
    report.extend(["", "## 依赖明细", "", "| 范围 | 名称 | 版本 | SPDX | 原文行号 | 备注 |", "|---|---|---|---|---|---|"])
    lines = []
    for row in rows:
        row["notices"] = []
        for path in row.pop("files"):
            data = path.read_bytes()
            lines.append(f"== {row['name']}@{row['version']} / {path.name} ==")
            first = len(lines) + 1
            lines.extend(data.decode(errors="replace").splitlines())
            row["notices"].append(dict(source=str(path), sha256=hashlib.sha256(data).hexdigest(),
                                       lines=f"{first}-{len(lines)}"))
            lines.append("")
        refs = ", ".join(f["lines"] for f in row["notices"]) or "缺失"
        report.append("| {scope} | {name} | {version} | {spdx} | ".format(**row) + refs + " | " + row["note"] + " |")
    inventory = dict(ogma=current, pinned=pinned, gaps=sorted(gaps),
                     uninstalled_optional_peers=sorted(optional_peers), packages=rows)
    (out / "inventory.json").write_text(json.dumps(inventory, ensure_ascii=False, indent=2) + "\n")
    (out / "NOTICES.txt").write_text("\n".join(lines))
    (out / "README.md").write_text("\n".join(report) + "\n")
    print(out, dict(Counter(row["scope"] for row in rows)))
    print(f"{len(rows)} entries, {sum(len(r['notices']) for r in rows)} notice files")
    for gap in sorted(gaps):
        print("-", gap)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle", action="store_true", help="generate notices before the desktop app is built")
    args = parser.parse_args()
    go_packages(args.bundle)
    packages("Versta Web", root)
    packages("Ogma", ogma)
    runtimes()
    write()
    if args.bundle and any(not row["notices"] for row in rows):
        raise SystemExit("Missing third-party notices. See build/licenses/README.md")
