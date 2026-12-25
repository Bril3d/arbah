#!/usr/bin/env bash
# Shared strict helpers for Arbah Restic backup, check, prune, and restore scripts.
# Never logs passwords, passphrases, tokens, or raw secret environment variables.

umask 077

arbah_log() {
  local level="$1"
  shift
  printf '[%s] [%s] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "${level}" "$*"
}

arbah_die() {
  arbah_log "ERROR" "$*" >&2
  exit 1
}

arbah_require_cmd() {
  local cmd="$1"
  command -v "${cmd}" >/dev/null 2>&1 || arbah_die "Required command not found: ${cmd}"
}

arbah_check_enabled() {
  local enabled="${BACKUP_ENABLED:-false}"
  case "${enabled}" in
    true|TRUE|1|yes|YES)
      return 0
      ;;
    false|FALSE|0|no|NO|"")
      arbah_log "INFO" "BACKUP_ENABLED=${enabled}; skipping backup operation."
      exit 0
      ;;
    *)
      arbah_die "Invalid BACKUP_ENABLED value: ${enabled} (expected true or false)"
      ;;
  esac
}

arbah_configure_restic() {
  arbah_require_cmd restic

  : "${BACKUP_REPOSITORY:?BACKUP_REPOSITORY must be set}"
  : "${BACKUP_PASSWORD_FILE:?BACKUP_PASSWORD_FILE must be set}"

  if [ ! -f "${BACKUP_PASSWORD_FILE}" ]; then
    arbah_die "BACKUP_PASSWORD_FILE does not exist: ${BACKUP_PASSWORD_FILE}"
  fi
  if [ ! -s "${BACKUP_PASSWORD_FILE}" ]; then
    arbah_die "BACKUP_PASSWORD_FILE is empty: ${BACKUP_PASSWORD_FILE}"
  fi

  local backend="${BACKUP_STORAGE_BACKEND:-}"
  if [ -z "${backend}" ]; then
    case "${BACKUP_REPOSITORY}" in
      s3:*) backend="s3" ;;
      sftp:*) backend="sftp" ;;
      /*|./*) backend="local" ;;
      *) backend="custom" ;;
    esac
  fi

  if [ "${backend}" = "local" ] && [ "${BACKUP_ALLOW_LOCAL_REPO:-false}" != "true" ]; then
    arbah_die "Refusing local filesystem backup repository without BACKUP_ALLOW_LOCAL_REPO=true (production backups must be off-VPS)."
  fi

  export RESTIC_REPOSITORY="${BACKUP_REPOSITORY}"
  export RESTIC_PASSWORD_FILE="${BACKUP_PASSWORD_FILE}"

  # Keep backup S3 credentials strictly separate from product-media S3 credentials.
  if [ "${backend}" = "s3" ]; then
    if [ -n "${BACKUP_AWS_ACCESS_KEY_ID:-}" ]; then
      export AWS_ACCESS_KEY_ID="${BACKUP_AWS_ACCESS_KEY_ID}"
    fi
    if [ -n "${BACKUP_AWS_SECRET_ACCESS_KEY:-}" ]; then
      export AWS_SECRET_ACCESS_KEY="${BACKUP_AWS_SECRET_ACCESS_KEY}"
    fi
    if [ -n "${BACKUP_S3_REGION:-}" ]; then
      export AWS_DEFAULT_REGION="${BACKUP_S3_REGION}"
    fi
  fi

  if [ "${backend}" = "sftp" ] && [ -n "${BACKUP_SFTP_KEY_FILE:-}" ]; then
    export RCLONE_SFTP_KEY_FILE="${BACKUP_SFTP_KEY_FILE}"
    # Inject SSH key cleanly for restic SFTP backend without echoing secrets.
    if [ ! -f "${BACKUP_SFTP_KEY_FILE}" ]; then
      arbah_die "BACKUP_SFTP_KEY_FILE does not exist: ${BACKUP_SFTP_KEY_FILE}"
    fi
    export RESTIC_SFTP_COMMAND="ssh -i ${BACKUP_SFTP_KEY_FILE} -o BatchMode=yes -o StrictHostKeyChecking=accept-new"
  fi
}

arbah_restic_cmd() {
  local timeout_secs="${BACKUP_TIMEOUT_SECONDS:-1800}"
  local -a extra_args=()
  if [ -n "${RESTIC_SFTP_COMMAND:-}" ]; then
    extra_args+=(-o "sftp.command=${RESTIC_SFTP_COMMAND}")
  fi
  if command -v timeout >/dev/null 2>&1 && [ "${timeout_secs}" -gt 0 ] 2>/dev/null; then
    timeout "${timeout_secs}" restic "${extra_args[@]}" "$@"
  else
    restic "${extra_args[@]}" "$@"
  fi
}

arbah_init_restic_if_needed() {
  # Only auto-init when explicitly opted in, so wrong credentials/unreachable repos fail loudly!
  if arbah_restic_cmd snapshots --quiet --json >/dev/null 2>&1; then
    return 0
  fi
  if [ "${BACKUP_AUTO_INIT_REPO:-false}" = "true" ]; then
    arbah_log "INFO" "Initializing Restic repository (BACKUP_AUTO_INIT_REPO=true)..."
    arbah_restic_cmd init >/dev/null
    return 0
  fi
  arbah_die "Unable to access Restic repository (check credentials, reachability, password file, or initialize with: restic init)."
}

arbah_acquire_lock() {
  local lock_file="${BACKUP_LOCK_FILE:-/var/lock/arbah-backup.lock}"
  local lock_dir
  lock_dir="$(dirname "${lock_file}")"
  mkdir -p "${lock_dir}"
  if command -v flock >/dev/null 2>&1; then
    exec 9>"${lock_file}"
    if ! flock -n 9; then
      arbah_die "Another Arbah backup job is already running (lock held: ${lock_file})."
    fi
  else
    # Portable fallback using atomic mkdir lock.
    local fallback_dir="${lock_file}.d"
    if ! mkdir "${fallback_dir}" 2>/dev/null; then
      arbah_die "Another Arbah backup job appears to be running (lock dir exists: ${fallback_dir})."
    fi
    ARBAH_LOCK_DIR="${fallback_dir}"
  fi
}

arbah_release_lock() {
  if [ -n "${ARBAH_LOCK_DIR:-}" ] && [ -d "${ARBAH_LOCK_DIR}" ]; then
    rmdir "${ARBAH_LOCK_DIR}" 2>/dev/null || true
  fi
}

arbah_json_escape() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/ }"
  s="${s//$'\r'/ }"
  printf '%s' "${s}"
}

arbah_record_status() {
  local dataset="$1"
  local status="$2"          # success | failure
  local duration_secs="$3"
  local snapshot_id="${4:-}"
  local reason="${5:-}"
  local status_dir="${BACKUP_STATUS_DIR:-/var/lib/arbah-backup}"

  mkdir -p "${status_dir}"
  chmod 700 "${status_dir}" 2>/dev/null || true

  local now_iso now_epoch
  now_iso="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  now_epoch="$(date -u +%s)"

  local state_file="${status_dir}/${dataset}.json"
  local prev_last_success_iso=""
  local prev_last_success_epoch="0"
  if [ -f "${state_file}" ]; then
    prev_last_success_iso="$(sed -n 's/.*"last_success_at":"\([^"]*\)".*/\1/p' "${state_file}" | head -n1 || true)"
    prev_last_success_epoch="$(sed -n 's/.*"last_success_epoch":\([0-9]*\).*/\1/p' "${state_file}" | head -n1 || echo "0")"
  fi

  local last_success_iso="${prev_last_success_iso}"
  local last_success_epoch="${prev_last_success_epoch:-0}"
  if [ "${status}" = "success" ]; then
    last_success_iso="${now_iso}"
    last_success_epoch="${now_epoch}"
  fi

  local tmp_state="${state_file}.tmp.$$"
  printf '{"dataset":"%s","status":"%s","updated_at":"%s","last_success_at":"%s","last_success_epoch":%s,"duration_seconds":%s,"snapshot_id":"%s","failure_reason":"%s"}\n' \
    "$(arbah_json_escape "${dataset}")" \
    "$(arbah_json_escape "${status}")" \
    "${now_iso}" \
    "$(arbah_json_escape "${last_success_iso}")" \
    "${last_success_epoch}" \
    "${duration_secs}" \
    "$(arbah_json_escape "${snapshot_id}")" \
    "$(arbah_json_escape "${reason}")" \
    > "${tmp_state}"
  chmod 600 "${tmp_state}"
  mv -f "${tmp_state}" "${state_file}"

  arbah_write_prom_metrics "${status_dir}"

  if [ "${status}" = "failure" ] && [ -n "${BACKUP_NOTIFY_CMD:-}" ]; then
    # Pass dataset and secret-free reason as positional args via env to avoid shell injection.
    ARBAH_BACKUP_DATASET="${dataset}" ARBAH_BACKUP_REASON="${reason}" ARBAH_BACKUP_TIME="${now_iso}" \
      "${BACKUP_NOTIFY_CMD}" "${dataset}" "${reason}" >/dev/null 2>&1 || true
  fi
}

arbah_write_prom_metrics() {
  local status_dir="$1"
  local prom_file="${status_dir}/arbah_backup.prom"
  local tmp_prom="${prom_file}.tmp.$$"

  {
    printf '# HELP arbah_backup_last_success_timestamp_seconds Unix timestamp of last successful backup/check by dataset.\n'
    printf '# TYPE arbah_backup_last_success_timestamp_seconds gauge\n'
    printf '# HELP arbah_backup_last_duration_seconds Duration in seconds of last backup/check run by dataset.\n'
    printf '# TYPE arbah_backup_last_duration_seconds gauge\n'
    printf '# HELP arbah_backup_last_status Status of last backup/check run (1=success, 0=failure).\n'
    printf '# TYPE arbah_backup_last_status gauge\n'

    local f ds st ep dur val
    for f in "${status_dir}"/*.json; do
      [ -f "${f}" ] || continue
      ds="$(sed -n 's/.*"dataset":"\([^"]*\)".*/\1/p' "${f}" | head -n1 || true)"
      st="$(sed -n 's/.*"status":"\([^"]*\)".*/\1/p' "${f}" | head -n1 || true)"
      ep="$(sed -n 's/.*"last_success_epoch":\([0-9]*\).*/\1/p' "${f}" | head -n1 || echo "0")"
      dur="$(sed -n 's/.*"duration_seconds":\([0-9]*\).*/\1/p' "${f}" | head -n1 || echo "0")"
      [ -n "${ds}" ] || continue
      val=0
      if [ "${st}" = "success" ]; then
        val=1
      fi
      printf 'arbah_backup_last_success_timestamp_seconds{dataset="%s"} %s\n' "${ds}" "${ep:-0}"
      printf 'arbah_backup_last_duration_seconds{dataset="%s"} %s\n' "${ds}" "${dur:-0}"
      printf 'arbah_backup_last_status{dataset="%s"} %s\n' "${ds}" "${val}"
    done
  } > "${tmp_prom}"
  chmod 644 "${tmp_prom}"
  mv -f "${tmp_prom}" "${prom_file}"
}

arbah_assert_safe_restore_dir() {
  local target="$1"
  [ -n "${target}" ] || arbah_die "Restore target directory must not be empty."

  # Reject relative paths and any '..' traversal segments.
  case "${target}" in
    /*) ;;
    *) arbah_die "Restore target directory must be an absolute path: ${target}" ;;
  esac
  case "/${target}/" in
    */../*) arbah_die "Restore target directory must not contain '..': ${target}" ;;
  esac

  # Normalize trailing slash.
  local norm="${target%/}"
  case "${norm}" in
    ""|"/"|"/bin"|"/boot"|"/dev"|"/etc"|"/home"|"/lib"|"/lib64"|"/opt"|"/proc"|"/root"|"/run"|"/sbin"|"/srv"|"/sys"|"/tmp"|"/usr"|"/var"|"/var/lib"|"/var/log")
      arbah_die "Refusing unsafe system directory as restore target: ${target}"
      ;;
  esac
}

arbah_validate_pg_ident() {
  local ident="$1"
  [[ "${ident}" =~ ^[a-zA-Z_][a-zA-Z0-9_]*$ ]] || arbah_die "Invalid PostgreSQL identifier: ${ident}"
}

arbah_pg_exec() {
  local tool="$1"
  shift
  if [ "${BACKUP_PG_MODE:-compose}" = "direct" ]; then
    arbah_require_cmd "${tool}"
    PGPASSWORD="${BACKUP_PG_PASSWORD}" "${tool}" \
      -h "${POSTGRES_HOST:?POSTGRES_HOST must be set in direct mode}" \
      -p "${POSTGRES_PORT:-5432}" \
      "$@"
  else
    arbah_require_cmd docker
    local compose_args="${COMPOSE_ARGS:--f compose.yaml -f compose.prod.yaml}"
    local -a args=()
    # shellcheck disable=SC2206
    args=(${compose_args})
    docker compose "${args[@]}" exec -T -e PGPASSWORD="${BACKUP_PG_PASSWORD}" postgres "${tool}" "$@"
  fi
}

arbah_latest_snapshot_id() {
  local tag="$1"
  arbah_restic_cmd snapshots --tag "${tag}" --latest 1 --json \
    | sed -n 's/.*"short_id":"\([^"]*\)".*/\1/p' | head -n1 || true
}
