#!/bin/bash
# Offline arm64 size probe. Input is the upstream bun-v1.4.5 source tarball.
set -euo pipefail
archive=${1:?supply bun-v1.4.5.tar.gz}
echo "118dc25c12ec4ef3d95b597866a477079e170a071c79ccebca90954e05b0215e  $archive" | shasum -a 256 -c - >/dev/null
root=$(mktemp -d /tmp/a12bun.XXXXXX)
trap 'rm -rf "$root"' EXIT
mkdir "$root/src" "$root/home"
tar -xzf "$archive" --strip-components=1 -C "$root/src"
cd "$root/src"
offline() {
  sandbox-exec -p '(version 1)(allow default)(deny network*)' env -i \
    PATH=/opt/homebrew/bin:/usr/bin:/bin HOME="$root/home" TMPDIR="$root/" "$@"
}
echo "Bun v1.4.5 source checksum verified"
if offline bun scripts/build.ts --profile=release --build-type=MinSizeRel --configure-only; then
  echo "Full configuration succeeded"
else
  echo "Full configuration failed. Only measuring independent objects."
fi
cd src/jsc/bindings
cat > "$root/test.c" <<'C'
#include "llhttp.h"
#include <string.h>
static int complete;
static int done(llhttp_t *p) { complete++; return 0; }
int main(void) {
  llhttp_settings_t settings;
  llhttp_settings_init(&settings);
  settings.on_message_complete = done;
  llhttp_t p;
  llhttp_init(&p, HTTP_REQUEST, &settings);
  const char *request="GET / HTTP/1.1\r\nHost: localhost\r\n\r\n";
  if (llhttp_execute(&p, request, strlen(request)) != HPE_OK || complete != 1) return 1;
  return llhttp_execute(&p, "GET / HTTP/X\r\n", 14) == HPE_OK;
}
C
offline clang --version | head -1
for opt in O3 Os Oz; do
  echo "$opt"
  mkdir "$root/$opt"
  for name in api http llhttp; do
    offline clang -arch arm64 "-$opt" -c "node/http/llhttp/$name.c" -o "$root/$opt/$name.o"
  done
  offline clang -arch arm64 -Inode/http/llhttp "$root/test.c" "$root/$opt/"*.o -o "$root/test"
  offline "$root/test"
  offline clang++ -std=c++20 -arch arm64 "-$opt" -c image_coregraphics_shim.cpp -o "$root/$opt/image.o"
  (cd "$root/$opt" && size *.o)
done
echo "All HTTP parser smoke tests passed. No Bun executable produced."
