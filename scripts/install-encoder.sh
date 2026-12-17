#!/usr/bin/env bash
# Build the classic-rules encoder without changing the pinned upstream checkout.
set -euo pipefail
root="$1"
python_bin="$2"
patch_file="$(realpath "$(dirname "$0")/classic-wings.patch")"
build_dir="$(mktemp -d)"
trap 'rm -rf "$build_dir"' EXIT
git -C "$root" archive HEAD nanopokerlib | tar -x -C "$build_dir"
git -C "$build_dir" apply "$patch_file"
export NANOPOKERLIB_VERSION="0b$(git -C "$root" log -1 --format=%cd --date=format:%Y%m%d)+g$(git -C "$root" rev-parse --short HEAD).classic1"
export CMAKE_PREFIX_PATH="$("$python_bin" -m pybind11 --cmakedir)${CMAKE_PREFIX_PATH:+:$CMAKE_PREFIX_PATH}"
export NANOPOKERLIB_BUILD_JOBS="${NANOPOKERLIB_BUILD_JOBS:-2}"
uv pip install --python "$python_bin" --no-deps --no-build-isolation "$build_dir/nanopokerlib"
