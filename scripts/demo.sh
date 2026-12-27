#!/bin/sh
# 两种模式共用示例项目，账号、会话、设置和后台各自独立。
# calc 的 Add 故意写错，site 和 notes 是副本。输入示例见 --help。
set -e

usage() {
	cat <<'EOF'
Usage: scripts/demo.sh [--offline | --real] [--dev | --adhoc | --fast] [--fresh] [folder]

Modes:
  --offline    Default: bundled fixture, isolated .versta-offline data.
  --real       Use the original .versta-data accounts and settings. Model
               requests may use your subscription or incur charges.

Options:
  --dev        Run via go tool mygo dev -sign - (live reload, no signing identity lookup).
  --adhoc      Alias for --dev.
  --fast       Default: run via CGO_ENABLED=0 go run ./cmd/versta (skips .app
               bundle and codesign).
  --fresh      Create a new temporary project without previous accounts or settings.
  -h, --help   Show this help message and exit.

Both modes default to ${TMPDIR:-/tmp}/versta-demo and share its project files.

离线模型输入示例（工具会实际操作演示项目）
  hello               分段回复 echo: hello
  write note.txt hi   请求写入文件，默认权限下可测试审批
  slow                等待取消
  ask                 提问
  plan demo           在计划模式下提案，批准后可停止并继续
EOF
}

mode=
fast=1
fresh=0

while [ $# -gt 0 ]; do
	case "$1" in
	--real|--offline)
		if [ -n "$mode" ] && [ "$mode" != "${1#--}" ]; then
			echo "scripts/demo.sh: choose either --real or --offline" >&2
			exit 1
		fi
		mode=${1#--}
		shift
		;;
	--dev|--adhoc)
		fast=0
		shift
		;;
	--fast)
		fast=1
		shift
		;;
	--fresh)
		fresh=1
		shift
		;;
	-h|--help)
		usage
		exit 0
		;;
	--)
		shift
		break
		;;
	-*)
		echo "scripts/demo.sh: unknown option: $1" >&2
		usage >&2
		exit 1
		;;
	*)
		break
		;;
	esac
done

mode=${mode:-offline}
if [ "$fresh" = 1 ] && [ $# -gt 0 ]; then
	echo "scripts/demo.sh: --fresh cannot be combined with a folder" >&2
	exit 1
fi
if [ $# -gt 1 ]; then
	echo "scripts/demo.sh: too many arguments" >&2
	usage >&2
	exit 1
fi

project=$(cd "$(dirname "$0")/.." && pwd)
if [ $# -eq 1 ]; then
	root=$1
elif [ "$fresh" = 0 ]; then
	tmp=${TMPDIR:-/tmp}
	root="${tmp%/}/versta-demo"
else
	root=$(mktemp -d -t versta-demo)
fi
mkdir -p "$root"
root=$(cd "$root" && pwd)

repo() {
	mkdir -p "$root/$1"
	cd "$root/$1"
	[ -d .git ] && return 1
	git init -q
}

if repo calc; then
	cat >go.mod <<'EOF'
module calc

go 1.22
EOF
	cat >add.go <<'EOF'
// Package calc does arithmetic.
package calc

// Add returns the sum of a and b.
func Add(a, b int) int {
	return a - b
}
EOF
	cat >add_test.go <<'EOF'
package calc

import "testing"

func TestAdd(t *testing.T) {
	for _, c := range []struct{ a, b, want int }{
		{2, 3, 5},
		{-1, 1, 0},
		{0, 0, 0},
	} {
		if got := Add(c.a, c.b); got != c.want {
			t.Errorf("Add(%d, %d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
EOF
	mkdir -p docs internal/ops
	cat >docs/notes.md <<'EOF'
# Calc Notes

Sample nested documentation for demo directory tree.
EOF
	cat >internal/ops/sub.go <<'EOF'
package ops

// Sub returns a - b.
func Sub(a, b int) int {
	return a - b
}
EOF
	cat >.gitignore <<'EOF'
.tmp/
.gocache/
*.test
*.out
coverage.txt
.DS_Store
EOF
	git add .gitignore go.mod add.go add_test.go docs/notes.md internal/ops/sub.go && git -c commit.gpgsign=false -c user.name=demo -c user.email=demo@example.test commit -qm "calc"
fi
for name in site notes; do
	if repo $name; then
		cp -R "$root/calc/.gitignore" "$root/calc/go.mod" "$root/calc/add.go" "$root/calc/add_test.go" "$root/calc/docs" "$root/calc/internal" .
		git add .gitignore go.mod add.go add_test.go docs/notes.md internal/ops/sub.go && git -c commit.gpgsign=false -c user.name=demo -c user.email=demo@example.test commit -qm "$name"
	fi
done

# 演示中的 Go 命令可能把缓存写到项目内。只在这些仓库本地忽略，兼容旧目录。
for name in calc site notes; do
	exclude="$root/$name/.git/info/exclude"
	mkdir -p "$root/$name/.git/info"
	for pat in '/.gocache/' '/.tmp/' '*.test' '*.out' '.DS_Store'; do
		if ! grep -qxF "$pat" "$exclude" 2>/dev/null; then
			printf '%s\n' "$pat" >>"$exclude"
		fi
	done
done

echo "demo mode: $mode"
echo "demo folder: $root"
cd "$project"
export VERSTA_DEMO="$root" VERSTA_DEMO_MODE="$mode"
if [ "$mode" = real ]; then
	unset VERSTA_DEMO_FIXTURE
	if [ -z "${VERSTA_OGMA_CMD:-}" ] && [ -z "${VERSTA_E2E_OGMA:-}" ] && [ ! -x "$project/resources/darwin-arm64/ogma/ogma" ]; then
		ogma_dir=${OGMA_DIR:-"$project/../ogma"}
		if [ -f "$ogma_dir/scripts/build.mjs" ]; then
			if [ ! -f "$ogma_dir/dist/ogma.mjs" ]; then
				echo "Building missing Ogma development files..."
				(cd "$ogma_dir" && node scripts/build.mjs)
			fi
			export VERSTA_E2E_OGMA="$ogma_dir/dist/ogma.mjs"
		elif [ ! -f "$HOME/Projects/ogma/dist/ogma.mjs" ]; then
			echo "Ogma missing. Set OGMA_DIR to your Ogma checkout or VERSTA_OGMA_CMD to the executable." >&2
			exit 1
		fi
	fi
	echo "Real accounts enabled. Model requests may incur charges."
else
	export VERSTA_DEMO_FIXTURE="$project/ogma/testdata/fixture.mjs"
fi
if [ "$fast" = 1 ]; then
	# 用自己的一份页面：之后再打包 web/dist，开着的窗口照样能加载。
	bun run build:web >/dev/null
	rm -rf "$root/.versta-web"
	cp -R "$project/web/dist" "$root/.versta-web"
	VERSTA_FRONTEND="$root/.versta-web" CGO_ENABLED=0 exec go run ./cmd/versta
else
	exec go tool mygo dev -sign -
fi
