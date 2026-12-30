#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Copyright (c) 2026 Yannic Bastian Rieger

# The config file's name inside a mounted image volume is taken from
# oras's automatic org.opencontainers.image.title annotation, which it
# derives from the local file's basename -- hence staging the config as
# literally "config.json" (and the root layer as "root.tar.zst") below.
#
# Requires: oras, tar, zstd, jq.
#
# Usage:
#   create-image-artifact.sh --root-dir DIR --platform PLATFORM --cmd ARG [--cmd ARG ...] \
#     [--version VERSION] [--created RFC3339] [--created-by TOOL] \
#     [--label KEY=VALUE ...] [--layout DIR] [--tag TAG] [--out FILE]
#
# Example:
#   create-image-artifact.sh --root-dir ./server --platform paper \
#     --cmd java --cmd -jar --cmd paper-26.3-278.jar --cmd --nogui \
#     --version 26.3-278 --label env=dev
#
#   # writes ./server-oci-layout/ (the raw OCI image layout) and
#   # ./server-oci-layout.tar.zst (the single-file artifact bundle)
set -euo pipefail

ARTIFACT_TYPE=application/vnd.chunks.cloud.image.v1
ROOT_MEDIA_TYPE=application/vnd.chunks.cloud.root.v1.tar+zstd
CONFIG_MEDIA_TYPE=application/vnd.chunks.cloud.image.config.v1+json

ROOT_DIR=
PLATFORM=
VERSION=
CREATED=
CREATED_BY=
LAYOUT_DIR=
TAG=latest
OUT=
CMD=()
LABELS=()

usage() {
  sed -n '2,29p' "${BASH_SOURCE[0]}"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --root-dir) ROOT_DIR=$2; shift 2 ;;
    --platform) PLATFORM=$2; shift 2 ;;
    --cmd) CMD+=("$2"); shift 2 ;;
    --version) VERSION=$2; shift 2 ;;
    --created) CREATED=$2; shift 2 ;;
    --created-by) CREATED_BY=$2; shift 2 ;;
    --label) LABELS+=("$2"); shift 2 ;;
    --layout) LAYOUT_DIR=$2; shift 2 ;;
    --tag) TAG=$2; shift 2 ;;
    --out) OUT=$2; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown argument: $1" >&2; usage >&2; exit 1 ;;
  esac
done

[[ -n "$ROOT_DIR" ]] || { echo "error: --root-dir is required" >&2; exit 1; }
[[ -d "$ROOT_DIR" ]] || { echo "error: $ROOT_DIR is not a directory" >&2; exit 1; }
[[ -n "$PLATFORM" ]] || { echo "error: --platform is required" >&2; exit 1; }
[[ ${#CMD[@]} -gt 0 ]] || { echo "error: at least one --cmd is required" >&2; exit 1; }

ROOT_DIR=$(cd "$ROOT_DIR" && pwd)
BASE=$(basename "$ROOT_DIR")
LAYOUT_DIR=${LAYOUT_DIR:-"${BASE}-oci-layout"}
OUT=${OUT:-"$(basename "$LAYOUT_DIR").tar.zst"}
[[ "$OUT" = /* ]] || OUT="$(pwd)/$OUT"
rm -rf "$LAYOUT_DIR"
mkdir -p "$LAYOUT_DIR"
LAYOUT_DIR=$(cd "$LAYOUT_DIR" && pwd)

CREATED=${CREATED:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}
CREATED_BY=${CREATED_BY:-$(basename "${BASH_SOURCE[0]}")}

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

(cd "$ROOT_DIR" && tar -L -cf - .) | zstd -q -o "$WORK/root.tar.zst"

CMD_JSON=$(printf '%s\n' "${CMD[@]}" | jq -R . | jq -s .)
LABELS_JSON=$(printf '%s\n' "${LABELS[@]-}" | sed '/^$/d' | jq -R 'split("=") | {(.[0]): (.[1:] | join("="))}' | jq -s 'add // {}')

jq -n \
  --arg platform "$PLATFORM" \
  --argjson cmd "$CMD_JSON" \
  --arg version "$VERSION" \
  --arg created "$CREATED" \
  --arg createdBy "$CREATED_BY" \
  --argjson labels "$LABELS_JSON" \
  '{platform: $platform, cmd: $cmd}
   + (if $version != "" then {version: $version} else {} end)
   + (if $created != "" then {created: $created} else {} end)
   + (if $createdBy != "" then {createdBy: $createdBy} else {} end)
   + (if ($labels | length) > 0 then {labels: $labels} else {} end)' \
  > "$WORK/image-config.json"

cd "$WORK"
oras push --artifact-type "$ARTIFACT_TYPE" \
  --oci-layout "${LAYOUT_DIR}:${TAG}" \
  --config "image-config.json:${CONFIG_MEDIA_TYPE}" \
  "root.tar.zst:${ROOT_MEDIA_TYPE}" \
  "image-config.json:${CONFIG_MEDIA_TYPE}"

(cd "$LAYOUT_DIR" && tar -cf - .) | zstd -f -q -o "$OUT"
echo "created OCI layout ${LAYOUT_DIR} (tag ${TAG})"
echo "wrote artifact bundle ${OUT}"
