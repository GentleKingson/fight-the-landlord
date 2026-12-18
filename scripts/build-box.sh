#!/usr/bin/env bash
set -euo pipefail

# Stage the Q8_0 release in the ignored douzero/models directory before deploying.
echo '3f8543bcaf4e6039920db0cc7df8412169c2d8ac872afd6b753d47e57a96b428  douzero/models/tiers_manifest_gguf.json' | sha256sum -c -
jq -r '.files[] | .sha256 + "  douzero/models/" + .filename' douzero/models/tiers_manifest_gguf.json | sha256sum -c -

out=$PWD/bin/landlord
mkdir -p .amp/in/orb-backup
work=$(mktemp -d "$PWD/.amp/in/orb-backup/ggml.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
src=$work/ddz
export UV_PROJECT_ENVIRONMENT=$work/venv
uv sync --project douzero --locked --only-group ggml --only-group build
export PATH=$work/venv/bin:$PATH

git init -q "$src"
git -C "$src" fetch --depth=1 https://github.com/GentleKingson/doudizhu.git 301c7681f3dc1924ca1c09a2f154bbb03ff7d102
git -C "$src" checkout -q --detach FETCH_HEAD
git -C "$src" submodule update --init --depth 1 third_party/ggml
git -C "$src" apply "$PWD/scripts/classic-wings.patch" "$PWD/scripts/ggml-deadline.patch"
# Upstream forces native CPU flags even with -DGGML_NATIVE=OFF. The Box supports AVX2.
sed -i 's/set(GGML_NATIVE ON/set(GGML_NATIVE OFF/' "$src/cpp_inference/CMakeLists.txt"
cmake -S "$src/cpp_inference" -B "$work/build" -DPython3_EXECUTABLE="$work/venv/bin/python" -DGGML_AVX2=ON -DGGML_AVX512=OFF
cmake --build "$work/build" --target ddz_ggml -j4
read -r -a includes <<< "$(python -m pybind11 --includes)"
g++ -std=c++20 -O1 -shared -fopenmp -fPIC -fvisibility=hidden -I"$src/nanopokerlib/cpp" \
    "${includes[@]}" douzero/ggml_game.cpp -o "$work/build/nanopokerlib.so"

rm -rf "$out"
mkdir -p "$out/ai/models" "$out/licenses"
cp "$src/LICENSE" "$out/licenses/doudizhu"
cp "$src/third_party/ggml/LICENSE" "$out/licenses/ggml"
cp -r "$work/venv/lib/python3.12/site-packages/"numpy* "$work/build/"*.so \
    "$src/cpp_inference/python/ddz_ggml_l6.py" douzero/server.py douzero/src "$out/ai/"
cp douzero/models/tiers_manifest_gguf.json "$out/ai/models/"
for file in $(jq -r '.files | keys[]' douzero/models/tiers_manifest_gguf.json); do
    cp "douzero/models/$file" "$out/ai/models/"
done

npm --prefix web ci --ignore-scripts
npm --prefix web run build
cp -r web/dist "$out/web"
cp config.yaml "$out/"
CGO_ENABLED=0 go build -tags production -trimpath -ldflags='-s -w' -o "$out/server" ./cmd/server
