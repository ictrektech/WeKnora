#!/usr/bin/env bash
# VAI build notification (managed by vai/apps/tools/build-notify)
if [[ "${BASH_SOURCE[0]}" == "$0" && -z "${GITHUB_ACTIONS:-}${VAI_BUILD_ACTIVE:-}" ]]; then
  _vai_notify="$(dirname "${BASH_SOURCE[0]}")/.github/vai_notify.py"
  case " $* " in
    *" --help "*|*" -h "*|*" --list "*|*" --dry-run "*|*" --no-feishu "*) ;;
    *) if [[ -f "$_vai_notify" ]] && command -v python3 >/dev/null; then
         exec python3 -I "$_vai_notify" "$BASH" "$0" "$@"
       fi ;;
  esac
  unset _vai_notify
fi
# End VAI build notification
set -euo pipefail

# Build and push the ictrek WeKnora service images.
#
# The Feishu release table uses one service column per image. The same release
# tag is written to each service that is built:
#   swr.cn-southwest-2.myhuaweicloud.com/ictrek/weknora:<tag>
#   swr.cn-southwest-2.myhuaweicloud.com/ictrek/weknora-ui:<tag>
#   swr.cn-southwest-2.myhuaweicloud.com/ictrek/weknora-docreader:<tag>
#   swr.cn-southwest-2.myhuaweicloud.com/ictrek/weknora-sandbox:<tag>

REGISTRY_PREFIX="swr.cn-southwest-2.myhuaweicloud.com/ictrek"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VOS_VERSION_FILE="${WEKNORA_VOS_VERSION_FILE:-${SCRIPT_DIR}/ictrek.app/VERSION}"
FEISHU_CONFIG_FILE="${FEISHU_CONFIG_FILE:-${HOME}/.feishu.json}"
FEISHU_SPREADSHEET_TOKEN="Htotsn3oahO1zxt73YMcaB1zn8e"
TARGET="${WEKNORA_BUILD_TARGET:-}"
TARGET_SHEET_SPEC="${FEISHU_SHEET_TITLE:-}"
DATE=""
PROFILE_TAG=""
BUILD_PLATFORM=""
TARGET_SHEET_TITLES=()

APP_IMAGE="${REGISTRY_PREFIX}/weknora"
UI_IMAGE="${REGISTRY_PREFIX}/weknora-ui"
DOCREADER_IMAGE="${REGISTRY_PREFIX}/weknora-docreader"
SANDBOX_IMAGE="${REGISTRY_PREFIX}/weknora-sandbox"

BUILD_APP=1
BUILD_FRONTEND=1
BUILD_DOCREADER=1
BUILD_SANDBOX=1
PUSH_IMAGES=1
UPDATE_FEISHU=1
DRY_RUN=0
SKIP_BUILD=0
BUILD_ENGINE="${WEKNORA_BUILD_ENGINE:-auto}"

log() {
  echo "[INFO] $*"
}

err() {
  echo "[ERROR] $*" >&2
}

normalize_build_date() {
  local value="$1"
  if [[ "$value" =~ ^([0-9]{4})-([0-9]{2})-([0-9]{2})$ ]]; then
    printf '%s%s%s\n' "${BASH_REMATCH[1]}" "${BASH_REMATCH[2]}" "${BASH_REMATCH[3]}"
  elif [[ "$value" =~ ^[0-9]{8}$ ]]; then
    printf '%s\n' "$value"
  else
    err "Invalid WEKNORA_BUILD_DATE: ${value}; expected YYYYMMDD"
    return 1
  fi
}

usage() {
  cat <<'EOF'
Usage: ./build_image.sh [options]

Builds the WeKnora service images and records each service tag in Feishu.

Options:
  --app-only             Build only swr.../weknora
  --frontend-only        Build only swr.../weknora-ui
  --docreader-only       Build only swr.../weknora-docreader
  --sandbox-only         Build only swr.../weknora-sandbox
  --no-push              Build locally without docker push
  --no-feishu            Do not update Feishu after push
  --feishu-only          Do not build or push; only write selected service tags to Feishu
  --dry-run              Print the plan without building or writing Feishu
  --target TARGET        Build target platform: amd or arm (default: detect current machine)
  --sheet SHEET          Override Feishu sheet title list; comma-separated values are accepted
  --tag TAG              Override the auto-generated tag (default: target + next VOS patch version)
  -h, --help             Show this help

Environment:
  FEISHU_CONFIG_FILE     Defaults to ~/.feishu.json on the build host
  WEKNORA_BUILD_TARGET   Optional default for --target
  FEISHU_SHEET_TITLE     Optional default for --sheet, comma-separated values accepted
  WEKNORA_BUILD_DATE     Feishu date row; accepts YYYYMMDD or legacy YYYY-MM-DD,
                         and writes YYYYMMDD (default: current date)
  APK_MIRROR_ARG         Optional Debian mirror for app image
  APT_MIRROR             Optional Debian mirror for docreader image
  NPM_REGISTRY           Optional npm registry for frontend image
  GOPROXY_ARG            Optional Go proxy for app image
  GOPRIVATE_ARG          Optional Go private module pattern for app image
  GOSUMDB_ARG            Optional Go checksum DB setting, default off in Dockerfile
  COMMIT_ID_ARG          Source commit to embed in backend and frontend metadata
  GITHUB_SHA             CI commit source when COMMIT_ID_ARG is not provided
  WEKNORA_VOS_VERSION_FILE
                         Optional VOS version file; defaults to ictrek.app/VERSION
  DOCKER_CLI_VERSION     Optional Docker CLI version bundled into the app image
  WEKNORA_BUILD_ENGINE   auto (default), buildx, or docker. auto prefers buildx
                         and falls back to docker build.
  POSTGRES_MIGRATION_TEST_IMAGE
                         PostgreSQL image used to validate every app image's
                         complete migration chain (default: ictrek's mirrored
                         PostgreSQL 18 image).
EOF
}

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || {
    err "missing command: $1"
    exit 1
  }
}

configure_build_engine() {
  case "$BUILD_ENGINE" in
    auto)
      if docker buildx version >/dev/null 2>&1; then
        BUILD_ENGINE="buildx"
      else
        BUILD_ENGINE="docker"
      fi
      ;;
    buildx)
      docker buildx version >/dev/null 2>&1 || {
        err "WEKNORA_BUILD_ENGINE=buildx but docker buildx is unavailable"
        exit 1
      }
      ;;
    docker)
      ;;
    *)
      err "Unsupported WEKNORA_BUILD_ENGINE=${BUILD_ENGINE}; expected auto, buildx, or docker"
      exit 1
      ;;
  esac
}

docker_build_image() {
  if [[ "$BUILD_ENGINE" == "buildx" ]]; then
    docker buildx build --load --provenance=false --sbom=false "$@"
  else
    docker build "$@"
  fi
}

normalize_official_image_path() {
  local image="$1"
  local image_without_tag="${image%%:*}"

  if [[ "$image_without_tag" != */* ]]; then
    printf 'library/%s\n' "$image"
  else
    printf '%s\n' "$image"
  fi
}

pull_base_image() {
  local image="$1"
  local normalized_image mirror mirrored_image

  if docker pull "$image"; then
    return 0
  fi

  normalized_image="$(normalize_official_image_path "$image")"
  for mirror in docker.m.daocloud.io docker.1ms.run dockerproxy.com; do
    mirrored_image="${mirror}/${normalized_image}"
    log "Direct pull failed for ${image}; trying Docker registry mirror: ${mirrored_image}"
    if docker pull "$mirrored_image"; then
      docker tag "$mirrored_image" "$image"
      return 0
    fi
  done

  return 1
}

ensure_dockerfile_base_images() {
  local dockerfile="$1"
  local image missing=0

  while IFS= read -r image; do
    [[ -n "$image" ]] || continue
    image="${image//'${TARGETARCH}'/${BUILD_PLATFORM#linux/}}"
    if [[ "$dockerfile" == "docker/Dockerfile.sandbox" && "$image" == "ghcr.io/tencentcloud/cubesandbox-base:"* ]]; then
      log "Skipping Cube-only base image for default sandbox target: ${image}"
      continue
    fi
    if docker image inspect "$image" >/dev/null 2>&1; then
      log "Base image present locally: ${image}"
      continue
    fi

    log "Base image missing locally, pulling: ${image}"
    if ! pull_base_image "$image"; then
      err "Base image is not available locally and pull failed: ${image}"
      missing=1
    fi
  done < <(
    awk '
      toupper($1) == "FROM" {
        image_field = 2
        while (image_field <= NF && $image_field ~ /^--/) {
          image_field++
        }
        if (image_field > NF) {
          next
        }
        froms[++from_count] = $image_field
        for (i = image_field + 1; i <= NF; i++) {
          if (toupper($i) == "AS" && (i + 1) <= NF) {
            aliases[$(i + 1)] = 1
          }
        }
      }
      END {
        for (i = 1; i <= from_count; i++) {
          image = froms[i]
          if (!(image in aliases)) {
            print image
          }
        }
      }
    ' "$dockerfile" | sort -u
  )

  [[ "$missing" == "0" ]]
}

docker_build_with_local_base_fallback() {
  local dockerfile="$1"
  shift

  if [[ "$BUILD_ENGINE" == "buildx" && -n "${BUILDX_BUILDER:-}" ]]; then
    # A deliberately selected builder owns its registry access, cache and
    # resource limits. Daemon pulls do not populate a container builder's
    # cache, and falling back would silently bypass those limits/settings.
    log "Using explicit buildx builder ${BUILDX_BUILDER} for base image resolution"
    docker_build_image "$@"
    return
  fi

  ensure_dockerfile_base_images "$dockerfile"

  if docker_build_image "$@"; then
    return 0
  fi

  if [[ "$BUILD_ENGINE" != "buildx" ]]; then
    return 1
  fi

  log "Buildx build failed for ${dockerfile}; retrying with docker build --pull=false to use local base images"
  DOCKER_BUILDKIT=1 docker build --pull=false "$@"
}

verify_app_image_migrations() (
  set -euo pipefail

  local app_image="$1"
  local postgres_image="${POSTGRES_MIGRATION_TEST_IMAGE:-registry.ictrek.internal/library/postgres:18}"
  local suffix="$$-${RANDOM}"
  local network="weknora-migration-test-${suffix}"
  local postgres_container="weknora-migration-postgres-${suffix}"
  local password="weknora-migration-test"
  local latest_version

  cleanup() {
    docker rm -f "$postgres_container" >/dev/null 2>&1 || true
    docker network rm "$network" >/dev/null 2>&1 || true
  }
  trap cleanup EXIT

  latest_version="$(
    find migrations/versioned -maxdepth 1 -type f -name '*.up.sql' -print \
      | sed -E 's#.*/0*([0-9]+)_.+#\1#' \
      | sort -n \
      | tail -1
  )"
  [[ -n "$latest_version" ]] || {
    err "cannot determine latest PostgreSQL migration version"
    return 1
  }

  log "Validating ${app_image} migrations 0 -> ${latest_version} against a clean PostgreSQL database"
  if docker image inspect "$postgres_image" >/dev/null 2>&1; then
    log "PostgreSQL migration test image present locally: ${postgres_image}"
  else
    pull_base_image "$postgres_image"
  fi
  docker network create "$network" >/dev/null
  docker run -d --name "$postgres_container" --network "$network" \
    -e "POSTGRES_PASSWORD=${password}" \
    -e POSTGRES_DB=weknora_migration_test \
    "$postgres_image" >/dev/null

  local ready=0
  for _ in {1..60}; do
    # The entrypoint's temporary initialization server accepts Unix sockets only.
    if docker exec "$postgres_container" pg_isready -h 127.0.0.1 -U postgres -d weknora_migration_test >/dev/null 2>&1; then
      ready=1
      break
    fi
    sleep 1
  done
  [[ "$ready" == "1" ]] || {
    docker logs "$postgres_container" >&2
    err "temporary PostgreSQL did not become ready"
    return 1
  }

  docker run --rm --network "$network" --entrypoint migrate "$app_image" \
    -path /app/migrations/versioned \
    -database "postgres://postgres:${password}@${postgres_container}:5432/weknora_migration_test?sslmode=disable&options=-c%20app.skip_embedding=true" \
    up

  local state
  state="$(
    docker exec "$postgres_container" psql -U postgres -d weknora_migration_test -Atc \
      "SELECT version || ':' || dirty FROM schema_migrations;
       SELECT CASE WHEN to_regclass('public.tenant_skill_snapshots') IS NOT NULL
                    AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='tenant_skill_snapshots' AND column_name='planned_name')
                    AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='tenants' AND column_name='memory_config')
                   THEN 'schema-ok' ELSE 'schema-incomplete' END;"
  )"
  [[ "$state" == "${latest_version}:false"$'\n'"schema-ok" ]] || {
    err "migration verification returned unexpected state: ${state}"
    return 1
  }
  log "PostgreSQL migration verification passed: version ${latest_version}, dirty=false"
)

column_letter() {
  python3 - "$1" <<'PY'
import sys
n = int(sys.argv[1])
s = ""
while n > 0:
    n, r = divmod(n - 1, 26)
    s = chr(ord("A") + r) + s
print(s)
PY
}

read_feishu_field() {
  local field="$1"
  python3 - "$FEISHU_CONFIG_FILE" "$field" <<'PY'
import json, sys
path, field = sys.argv[1], sys.argv[2]
with open(path, 'r', encoding='utf-8') as f:
    data = json.load(f)
val = data.get(field, "")
if not isinstance(val, str):
    val = str(val)
print(val)
PY
}

get_feishu_token() {
  local app_id="$1"
  local app_secret="$2"
  local resp

  resp=$(
    curl --fail -sS -X POST 'https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal' \
      -H 'Content-Type: application/json' \
      -d "{\"app_id\":\"${app_id}\",\"app_secret\":\"${app_secret}\"}"
  ) || {
    err "get_feishu_token: curl failed"
    return 1
  }

  python3 - "$resp" <<'PY'
import json, sys
resp = sys.argv[1]
data = json.loads(resp)
if data.get("code") != 0:
    raise SystemExit(f"get_feishu_token failed: {data}")
print(data["tenant_access_token"])
PY
}

feishu_api_json() {
  local method="$1"
  local url="$2"
  local token="$3"
  local body="${4:-}"

  if [[ -n "$body" ]]; then
    curl --fail -sS -X "$method" "$url" \
      -H "Authorization: Bearer ${token}" \
      -H "Content-Type: application/json" \
      --data "$body"
  else
    curl --fail -sS -X "$method" "$url" \
      -H "Authorization: Bearer ${token}"
  fi
}

get_sheet_id_by_title() {
  local token="$1"
  local target_title="$2"
  local resp

  resp=$(
    feishu_api_json "GET" \
      "https://open.feishu.cn/open-apis/sheets/v3/spreadsheets/${FEISHU_SPREADSHEET_TOKEN}/sheets/query" \
      "$token"
  )

  python3 - "$target_title" "$resp" <<'PY'
import json, sys
target = sys.argv[1]
data = json.loads(sys.argv[2])
if data.get("code") != 0:
    raise SystemExit(f"query sheets failed: {data}")
for sheet in data.get("data", {}).get("sheets", []):
    if sheet.get("title") == target:
        print(sheet["sheet_id"])
        raise SystemExit(0)
raise SystemExit(f"sheet title not found: {target}")
PY
}

get_range_values() {
  local token="$1"
  local range="$2"

  feishu_api_json "GET" \
    "https://open.feishu.cn/open-apis/sheets/v2/spreadsheets/${FEISHU_SPREADSHEET_TOKEN}/values/${range}" \
    "$token"
}

write_cell() {
  local token="$1"
  local sheet_id="$2"
  local cell="$3"
  local value="$4"
  local resp

  resp=$(
    feishu_api_json "PUT" \
      "https://open.feishu.cn/open-apis/sheets/v2/spreadsheets/${FEISHU_SPREADSHEET_TOKEN}/values" \
      "$token" \
      "{\"valueRange\":{\"range\":\"${sheet_id}!${cell}:${cell}\",\"values\":[[\"${value}\"]]}}"
  )

  python3 - "$resp" <<'PY'
import json, sys
data = json.loads(sys.argv[1])
if data.get("code") != 0:
    raise SystemExit(f"write_cell failed: {data}")
PY
}

find_or_create_component_column() {
  local token="$1"
  local sheet_id="$2"
  local component_name="$3"
  local repo_uri="$4"
  local resp_file

  resp_file="$(mktemp)"
  get_range_values "$token" "${sheet_id}!A1:ZZ2" > "$resp_file"

  python3 - "$component_name" "$resp_file" <<'PY'
import json, sys
target = sys.argv[1]
with open(sys.argv[2], "r", encoding="utf-8") as f:
    data = json.load(f)
if data.get("code") != 0:
    raise SystemExit(f"read header failed: {data}")
values = data.get("data", {}).get("valueRange", {}).get("values", [])
row = values[0] if values else []
repo_row = values[1] if len(values) > 1 else []

def cell_text(v):
    if v is None:
        return ""
    if isinstance(v, str):
        return v.strip()
    if isinstance(v, dict):
        return str(v.get("text") or v.get("link") or "").strip()
    if isinstance(v, list):
        return "".join(cell_text(x) for x in v).strip()
    return str(v).strip()

max_len = max(len(row), len(repo_row))

# First search the whole inspected header range. This preserves existing
# service columns even if a previous manual/script mistake left them far to the
# right of the compact component block.
for i in range(2, max_len + 1):
    header = cell_text(row[i - 1]) if i <= len(row) else ""
    repo = cell_text(repo_row[i - 1]) if i <= len(repo_row) else ""
    if header == target:
        print(i)
        raise SystemExit(0)

# If the service does not exist yet, append it after the compact component block
# that starts at column B. Do not use distant stray columns when choosing the
# insertion position; otherwise one accidental far-right column would make every
# future component create a large blank gap again.
for i in range(2, max_len + 2):
    header = cell_text(row[i - 1]) if i <= len(row) else ""
    repo = cell_text(repo_row[i - 1]) if i <= len(repo_row) else ""
    if not header and not repo:
        print(i)
        raise SystemExit(0)
print(max_len + 1)
PY
  rm -f "$resp_file"
}

find_date_row() {
  local token="$1"
  local sheet_id="$2"
  local target_date="$3"
  local resp

  resp=$(get_range_values "$token" "${sheet_id}!A4:A2000")

  python3 - "$target_date" "$resp" <<'PY'
import json, sys
target = sys.argv[1]
data = json.loads(sys.argv[2])
if data.get("code") != 0:
    raise SystemExit(f"read date column failed: {data}")
values = data.get("data", {}).get("valueRange", {}).get("values", [])

def normalize_date(value):
    text = str(value).strip()
    if len(text) == 10 and text[4] == "-" and text[7] == "-":
        return text[:4] + text[5:7] + text[8:10]
    return text

target = normalize_date(target)
for idx, row in enumerate(values, start=4):
    if row and normalize_date(row[0]) == target:
        print(idx)
        raise SystemExit(0)
print("")
PY
}

prepend_date_row() {
  local token="$1"
  local sheet_id="$2"
  local today="$3"
  local resp

  resp=$(
    feishu_api_json "POST" \
      "https://open.feishu.cn/open-apis/sheets/v2/spreadsheets/${FEISHU_SPREADSHEET_TOKEN}/values_prepend" \
      "$token" \
      "{\"valueRange\":{\"range\":\"${sheet_id}!A4:A4\",\"values\":[[\"${today}\"]]}}"
  )

  python3 - "$resp" <<'PY'
import json, sys
data = json.loads(sys.argv[1])
if data.get("code") != 0:
    raise SystemExit(f"prepend_date_row failed: {data}")
PY
}

update_feishu_cell() {
  local token="$1"
  local sheet_id="$2"
  local sheet_title="$3"
  local component_name="$4"
  local repo_uri="$5"
  local row="$6"
  local tag="$7"
  local component_col_idx component_col

  component_col_idx="$(find_or_create_component_column "$token" "$sheet_id" "$component_name" "$repo_uri")"
  component_col="$(column_letter "$component_col_idx")"

  write_cell "$token" "$sheet_id" "${component_col}1" "$component_name"
  write_cell "$token" "$sheet_id" "${component_col}2" "$repo_uri"
  write_cell "$token" "$sheet_id" "${component_col}${row}" "$tag"

  log "Feishu updated: ${sheet_title}!${component_col}${row} = ${tag} (${component_name})"
}

update_feishu() {
  local tag="$1"
  local app_id app_secret token sheet_id date_row sheet_title

  if [[ ! -f "$FEISHU_CONFIG_FILE" ]]; then
    err "Feishu config not found: $FEISHU_CONFIG_FILE"
    exit 1
  fi

  app_id="$(read_feishu_field "feishu_app_id")"
  app_secret="$(read_feishu_field "feishu_app_secret")"
  if [[ -z "$app_id" || -z "$app_secret" ]]; then
    err "feishu_app_id or feishu_app_secret missing in $FEISHU_CONFIG_FILE"
    exit 1
  fi

  for sheet_title in "${TARGET_SHEET_TITLES[@]}"; do
    token="$(get_feishu_token "$app_id" "$app_secret")"
    sheet_id="$(get_sheet_id_by_title "$token" "$sheet_title")"
    log "Resolved sheet: ${sheet_title} -> ${sheet_id}"

    token="$(get_feishu_token "$app_id" "$app_secret")"
    date_row="$(find_date_row "$token" "$sheet_id" "$DATE")"
    if [[ -z "$date_row" ]]; then
      log "Date ${DATE} not found in ${sheet_title}, creating a new row at top of data area"
      token="$(get_feishu_token "$app_id" "$app_secret")"
      prepend_date_row "$token" "$sheet_id" "$DATE"
      date_row=4
    else
      log "Date ${DATE} already exists in ${sheet_title} at row ${date_row}"
      # Keep legacy YYYY-MM-DD rows readable while converging the selected
      # row to the canonical YYYYMMDD format.
      write_cell "$token" "$sheet_id" "A${date_row}" "$DATE"
    fi

    token="$(get_feishu_token "$app_id" "$app_secret")"
    [[ "$BUILD_APP" == "1" ]] && update_feishu_cell "$token" "$sheet_id" "$sheet_title" "weknora" "$APP_IMAGE" "$date_row" "$tag"
    [[ "$BUILD_FRONTEND" == "1" ]] && update_feishu_cell "$token" "$sheet_id" "$sheet_title" "weknora-ui" "$UI_IMAGE" "$date_row" "$tag"
    [[ "$BUILD_DOCREADER" == "1" ]] && update_feishu_cell "$token" "$sheet_id" "$sheet_title" "weknora-docreader" "$DOCREADER_IMAGE" "$date_row" "$tag"
    [[ "$BUILD_SANDBOX" == "1" ]] && update_feishu_cell "$token" "$sheet_id" "$sheet_title" "weknora-sandbox" "$SANDBOX_IMAGE" "$date_row" "$tag"
  done

  return 0
}

TAG_OVERRIDE=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --app-only)
      BUILD_APP=1
      BUILD_FRONTEND=0
      BUILD_DOCREADER=0
      BUILD_SANDBOX=0
      shift
      ;;
    --frontend-only)
      BUILD_APP=0
      BUILD_FRONTEND=1
      BUILD_DOCREADER=0
      BUILD_SANDBOX=0
      shift
      ;;
    --docreader-only)
      BUILD_APP=0
      BUILD_FRONTEND=0
      BUILD_DOCREADER=1
      BUILD_SANDBOX=0
      shift
      ;;
    --sandbox-only)
      BUILD_APP=0
      BUILD_FRONTEND=0
      BUILD_DOCREADER=0
      BUILD_SANDBOX=1
      shift
      ;;
    --no-push)
      PUSH_IMAGES=0
      shift
      ;;
    --no-feishu)
      UPDATE_FEISHU=0
      shift
      ;;
    --feishu-only)
      SKIP_BUILD=1
      PUSH_IMAGES=0
      UPDATE_FEISHU=1
      shift
      ;;
    --dry-run)
      DRY_RUN=1
      PUSH_IMAGES=0
      UPDATE_FEISHU=0
      shift
      ;;
    --tag)
      [[ -n "${2:-}" ]] || {
        err "--tag requires a value"
        usage
        exit 1
      }
      TAG_OVERRIDE="$2"
      shift 2
      ;;
    --target)
      TARGET="$2"
      shift 2
      ;;
    --sheet)
      TARGET_SHEET_SPEC="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      err "Unknown option: $1"
      usage
      exit 1
      ;;
  esac
done

# Feishu release-table date rows use a compact YYYYMMDD value. Accept the
# legacy hyphenated form in the environment, but always normalize what we
# write back to the table. Do this after argument parsing so --help remains
# usable even when an inherited environment variable is malformed.
DATE="$(normalize_build_date "${WEKNORA_BUILD_DATE:-$(date +%Y%m%d)}")"

require_cmd python3

ARCH="$(uname -m)"
if [[ -z "$TARGET" ]]; then
  case "$ARCH" in
    x86_64)
      TARGET="amd"
      ;;
    aarch64|arm64)
      TARGET="arm"
      ;;
    *)
      err "Unable to infer build target from architecture: ${ARCH}; pass --target amd or --target arm"
      exit 1
      ;;
  esac
fi

case "$TARGET" in
  amd)
    PROFILE_TAG="amd"
    BUILD_PLATFORM="linux/amd64"
    TARGET_SHEET_SPEC="${TARGET_SHEET_SPEC:-AMD_with_cuda,AMD_with_mxn100}"
    ;;
  arm)
    PROFILE_TAG="arm"
    BUILD_PLATFORM="linux/arm64"
    TARGET_SHEET_SPEC="${TARGET_SHEET_SPEC:-ARM_without_cuda,l4t,ARM_with_cuda,thor_spark,SOPHON_bm1688}"
    ;;
  *)
    err "Unsupported target: ${TARGET}; expected amd or arm"
    exit 1
    ;;
esac

IFS=',' read -r -a TARGET_SHEET_TITLES <<< "$TARGET_SHEET_SPEC"
if [[ "${#TARGET_SHEET_TITLES[@]}" -eq 0 ]]; then
  err "No Feishu sheet titles configured"
  exit 1
fi

if [[ "$DRY_RUN" != "1" && "$SKIP_BUILD" != "1" ]]; then
  case "${TARGET}:${ARCH}" in
    amd:x86_64|arm:aarch64|arm:arm64)
      ;;
    *)
      err "Target ${TARGET} does not match native architecture ${ARCH}. Use a matching build host or extend this script with buildx."
      exit 1
      ;;
  esac
fi

next_vos_version() {
  local version major minor patch

  [[ -f "$VOS_VERSION_FILE" ]] || {
    err "VOS version file not found: ${VOS_VERSION_FILE}"
    return 1
  }

  version="$(tr -d '[:space:]' < "$VOS_VERSION_FILE")"
  if [[ ! "$version" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
    err "Invalid VOS version in ${VOS_VERSION_FILE}: ${version}"
    return 1
  fi

  major="${BASH_REMATCH[1]}"
  minor="${BASH_REMATCH[2]}"
  patch="${BASH_REMATCH[3]}"
  printf '%s.%s.%s\n' "$major" "$minor" "$((patch + 1))"
}

# The VOS build context is commonly synced without .git, so do not rely on
# Git metadata being available on the build host. Prefer an explicit value or
# the CI commit, then fall back to the local checkout/commit marker.
resolve_commit_id() {
  local candidate="${COMMIT_ID_ARG:-}"

  if [[ -z "$candidate" && -n "${GITHUB_SHA:-}" ]]; then
    candidate="${GITHUB_SHA:0:7}"
  fi

  if [[ -z "$candidate" && -e "${SCRIPT_DIR}/.git" ]] && command -v git >/dev/null 2>&1; then
    candidate="$(git -C "$SCRIPT_DIR" rev-parse --short HEAD 2>/dev/null || true)"
  fi

  if [[ -z "$candidate" && -r "${SCRIPT_DIR}/.git-commit" ]]; then
    candidate="$(tr -d '[:space:]' < "${SCRIPT_DIR}/.git-commit")"
  fi

  if [[ -z "$candidate" ]]; then
    candidate="unknown"
  fi
  printf '%s\n' "$candidate"
}

if [[ -n "$TAG_OVERRIDE" ]]; then
  TAG="$TAG_OVERRIDE"
else
  NEXT_VOS_VERSION="$(next_vos_version)"
  TAG="${PROFILE_TAG}_${NEXT_VOS_VERSION}"
  log "VOS_VERSION_FILE=${VOS_VERSION_FILE}"
  log "NEXT_VOS_VERSION=${NEXT_VOS_VERSION}"
fi

log "TARGET=${TARGET}"
log "PROFILE_TAG=${PROFILE_TAG}"
log "TARGET_SHEETS=${TARGET_SHEET_TITLES[*]}"
log "TAG=${TAG}"
log "APP_IMAGE=${APP_IMAGE}:${TAG}"
log "UI_IMAGE=${UI_IMAGE}:${TAG}"
log "DOCREADER_IMAGE=${DOCREADER_IMAGE}:${TAG}"
log "SANDBOX_IMAGE=${SANDBOX_IMAGE}:${TAG}"
COMMIT_ID_VALUE="$(resolve_commit_id)"
log "COMMIT_ID=${COMMIT_ID_VALUE}"

if [[ "$DRY_RUN" == "1" ]]; then
  exit 0
fi

if [[ "$SKIP_BUILD" != "1" ]]; then
  require_cmd docker
  configure_build_engine
  log "BUILD_ENGINE=${BUILD_ENGINE}"
fi
if [[ "$UPDATE_FEISHU" == "1" ]]; then
  require_cmd curl
fi

# The runtime installs hundreds of packages; Aliyun is more reliable on mainland build hosts.
APP_BUILD_ARGS=(
  --build-arg "TARGETARCH=${BUILD_PLATFORM#linux/}"
  --build-arg "APK_MIRROR_ARG=${APK_MIRROR_ARG:-mirrors.aliyun.com}"
  --build-arg "GOPROXY_ARG=${GOPROXY_ARG:-https://goproxy.cn,direct}"
  --build-arg "GOPRIVATE_ARG=${GOPRIVATE_ARG:-}"
  --build-arg "GOSUMDB_ARG=${GOSUMDB_ARG:-off}"
  --build-arg "RUSTUP_DIST_SERVER_ARG=${RUSTUP_DIST_SERVER_ARG:-https://mirrors.tuna.tsinghua.edu.cn/rustup}"
  --build-arg "RUSTUP_UPDATE_ROOT_ARG=${RUSTUP_UPDATE_ROOT_ARG:-https://mirrors.tuna.tsinghua.edu.cn/rustup/rustup}"
  --build-arg "VERSION_ARG=${TAG}"
  --build-arg "COMMIT_ID_ARG=${COMMIT_ID_VALUE}"
  --build-arg "BUILD_TIME_ARG=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  --build-arg "GO_VERSION_ARG=$(go version 2>/dev/null | awk '{print $3}' || echo unknown)"
)

FRONTEND_BUILD_ARGS=(
  --build-arg "NPM_REGISTRY=${NPM_REGISTRY:-https://registry.npmmirror.com}"
  --build-arg "VITE_FRONTEND_COMMIT=${COMMIT_ID_VALUE}"
  # The runtime <base> supports both / and the VOS application prefix.
  --build-arg "VITE_BASE_PATH=./"
)

DOCREADER_BUILD_ARGS=(
  --build-arg "VERSION_ARG=${TAG}"
  --build-arg "COMMIT_ID_ARG=${COMMIT_ID_VALUE}"
  --build-arg "APT_MIRROR=${APT_MIRROR:-http://mirrors.tuna.tsinghua.edu.cn}"
)

if [[ "$SKIP_BUILD" != "1" && "$BUILD_APP" == "1" ]]; then
  docker_build_with_local_base_fallback docker/Dockerfile.app \
    "${APP_BUILD_ARGS[@]}" \
    -f docker/Dockerfile.app \
    -t "${APP_IMAGE}:${TAG}" \
    .
  verify_app_image_migrations "${APP_IMAGE}:${TAG}"
fi

if [[ "$SKIP_BUILD" != "1" && "$BUILD_FRONTEND" == "1" ]]; then
  # The frontend imports repository-level docs/api Markdown at build time.
  docker_build_with_local_base_fallback frontend/Dockerfile \
    "${FRONTEND_BUILD_ARGS[@]}" \
    -f frontend/Dockerfile \
    -t "${UI_IMAGE}:${TAG}" \
    .
  bash ictrek.app/scripts/verify_frontend_image.sh "${UI_IMAGE}:${TAG}"
fi

if [[ "$SKIP_BUILD" != "1" && "$BUILD_DOCREADER" == "1" ]]; then
  docker_build_with_local_base_fallback docker/Dockerfile.docreader \
    "${DOCREADER_BUILD_ARGS[@]}" \
    -f docker/Dockerfile.docreader \
    -t "${DOCREADER_IMAGE}:${TAG}" \
    .
fi

if [[ "$SKIP_BUILD" != "1" && "$BUILD_SANDBOX" == "1" ]]; then
  docker_build_with_local_base_fallback docker/Dockerfile.sandbox \
    --platform "${BUILD_PLATFORM}" \
    --build-arg "TARGETPLATFORM=${BUILD_PLATFORM}" \
    -f docker/Dockerfile.sandbox \
    --target sandbox \
    -t "${SANDBOX_IMAGE}:${TAG}" \
    .
fi

if [[ "$PUSH_IMAGES" == "1" ]]; then
  [[ "$BUILD_APP" == "1" ]] && docker push "${APP_IMAGE}:${TAG}"
  [[ "$BUILD_FRONTEND" == "1" ]] && docker push "${UI_IMAGE}:${TAG}"
  [[ "$BUILD_DOCREADER" == "1" ]] && docker push "${DOCREADER_IMAGE}:${TAG}"
  [[ "$BUILD_SANDBOX" == "1" ]] && docker push "${SANDBOX_IMAGE}:${TAG}"
fi

if [[ "$UPDATE_FEISHU" == "1" ]]; then
  update_feishu "$TAG"
fi

log "Done."
