#!/usr/bin/env bash
set -euo pipefail

target=${1:?Pass the archive target}
expected_version=${2:?Pass the expected CLI version}

extension=tar.gz
executable=r1r
if [[ "$target" == windows_* ]]; then
  extension=zip
  executable=r1r.exe
fi

cd release
shopt -s nullglob
archives=(r1r_*_"$target"."$extension")
if [[ ${#archives[@]} -ne 1 ]]; then
  printf 'Expected one %s archive, found %s\n' "$target" "${#archives[@]}" >&2
  exit 1
fi
archive=${archives[0]}

checksum=$(awk -v archive="$archive" '$2 == archive' checksums.txt)
if [[ -z "$checksum" || "$checksum" == *$'\n'* ]]; then
  printf 'Expected one checksum for %s\n' "$archive" >&2
  exit 1
fi
if [[ "$target" == darwin_* ]]; then
  printf '%s\n' "$checksum" | shasum -a 256 -c
else
  printf '%s\n' "$checksum" | sha256sum --strict -c
fi

workdir=$(mktemp -d)
trap 'rm -rf "$workdir"' EXIT
mkdir -p "$workdir"/{extracted,bin,home}

if [[ "$target" == windows_* ]]; then
  "$(cygpath -u "${SYSTEMROOT:-${SystemRoot:?}}")/System32/tar.exe" -xf "$archive" -C "$workdir/extracted"
  export USERPROFILE="$(cygpath -w "$workdir/home")"
else
  tar -xzf "$archive" -C "$workdir/extracted"
fi
test -f "$workdir/extracted/LICENSE"
install -m 755 "$workdir/extracted/$executable" "$workdir/bin/$executable"

if [[ "$target" == darwin_* && "$expected_version" != dev ]]; then
  codesign --verify --strict --verbose \
    -R='anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13] exists' \
    "$workdir/bin/$executable"
fi

export PATH="$workdir/bin:$PATH"
export HOME="$workdir/home"
export NO_COLOR=1

version=$("$executable" --version | tr -d '\r')
printf '%s\n' "$version"
if [[ "$version" != "r1r version $expected_version" ]]; then
  printf 'Expected r1r version %s\n' "$expected_version" >&2
  exit 1
fi

status=0
"$executable" doctor > "$workdir/doctor.log" 2>&1 || status=$?
cat "$workdir/doctor.log"
grep -q '^Dependency doctor' "$workdir/doctor.log"
grep -q 'Application configuration .* Verified' "$workdir/doctor.log"

case "$status" in
  0) ;;
  1)
    grep -q 'Default model .* Needs attention' "$workdir/doctor.log"
    grep -q 'doctor found unresolved problems' "$workdir/doctor.log"
    ;;
  *)
    printf 'Doctor exited with unexpected status %s\n' "$status" >&2
    exit 1
    ;;
esac
