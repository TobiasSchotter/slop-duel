#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OCG="$ROOT/third_party/ocgcore"
OUT="$ROOT/build/ocgcore"
mkdir -p "$OUT/lua" "$OUT/obj"

CXX="${CXX:-g++}"
JOBS="$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)"

LUA_SRCS=(
  lapi lauxlib lbaselib lcode lctype ldebug ldo ldump lfunc lgc
  liolib llex lmathlib lmem lobject lopcodes lparser lstate lstring
  lstrlib ltable ltablib ltm lundump lvm lzio
)

OCG_SRCS=(
  card duel effect field interpreter libcard libdebug libduel
  libeffect libgroup ocgapi operations playerop processor
  processor_visit scriptlib
)

echo "[build-ocgcore] Preparing bundled Lua C++ sources..."
for s in "${LUA_SRCS[@]}"; do
  cat "$OCG/lua/luaconf-customize.h" "$OCG/lua/src/${s}.c" > "$OUT/lua/${s}.cpp"
done

echo "[build-ocgcore] Compiling Lua + ocgcore ($JOBS jobs)..."
PIDS=()
for s in "${LUA_SRCS[@]}"; do
  "$CXX" -O2 -fPIC -std=c++17 -fno-rtti -w -I"$OCG/lua/src" -c "$OUT/lua/${s}.cpp" -o "$OUT/obj/lua_${s}.o" &
  PIDS+=($!)
  if [ "${#PIDS[@]}" -ge "$JOBS" ]; then wait "${PIDS[0]}"; PIDS=("${PIDS[@]:1}"); fi
done
for s in "${OCG_SRCS[@]}"; do
  "$CXX" -O2 -fPIC -std=c++17 -fno-rtti -DOCGCORE_EXPORT_FUNCTIONS -I"$OCG" -I"$OCG/lua/src" -c "$OCG/${s}.cpp" -o "$OUT/obj/ocg_${s}.o" &
  PIDS+=($!)
  if [ "${#PIDS[@]}" -ge "$JOBS" ]; then wait "${PIDS[0]}"; PIDS=("${PIDS[@]:1}"); fi
done
for pid in "${PIDS[@]}"; do wait "$pid"; done

ar rcs "$OUT/libocgcore.a" "$OUT"/obj/*.o
echo "[build-ocgcore] Built $OUT/libocgcore.a ($(du -h "$OUT/libocgcore.a" | cut -f1))"
