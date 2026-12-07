#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export UV_PROJECT_ENVIRONMENT="${UV_PROJECT_ENVIRONMENT:-$PWD/douzero/.venv}"
# Retain the native encoder and any dev tools restored from an orb snapshot.
uv sync --project douzero --locked --no-dev --group build --inexact --python "${PYTHON:-3.12}"
python_bin="$UV_PROJECT_ENVIRONMENT/bin/python"
marvel_dir="${MARVEL_ROOT:-$PWD/douzero/vendor/doudizhu}"
marvel_revision=81218773c12d5de4fd27d14309831c766429c6d4
if [ ! -d "$marvel_dir/.git" ]; then
  git init "$marvel_dir"
  git -C "$marvel_dir" remote add origin https://github.com/GentleKingson/doudizhu.git
fi
if [ -n "$(git -C "$marvel_dir" status --porcelain)" ]; then
  echo "MARVEL source has local changes; use a clean MARVEL_ROOT" >&2
  exit 1
fi
if ! git -C "$marvel_dir" cat-file -e "$marvel_revision^{commit}" 2>/dev/null; then
  echo "[MARVEL ${SECONDS}s] Fetching pinned source"
  git -C "$marvel_dir" fetch --depth=1 origin "$marvel_revision"
fi
git -C "$marvel_dir" checkout --detach "$marvel_revision"
# Make pybind11 discoverable by upstream's CMake build.
export CMAKE_PREFIX_PATH="$("$python_bin" -m pybind11 --cmakedir)${CMAKE_PREFIX_PATH:+:$CMAKE_PREFIX_PATH}"
export NANOPOKERLIB_BUILD_JOBS="${NANOPOKERLIB_BUILD_JOBS:-2}"
echo "[MARVEL ${SECONDS}s] Installing native encoder"
uv pip install --python "$python_bin" --no-deps --no-build-isolation "$marvel_dir/nanopokerlib"
echo "[MARVEL ${SECONDS}s] Ready. MARVEL_ROOT=$marvel_dir $python_bin douzero/server.py"
