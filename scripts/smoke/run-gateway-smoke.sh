#!/usr/bin/env bash
# Real-process gateway smoke baseline (B1 identity, B2 messaging, B3 capability policy).
# Comments and output are English-only. The script never prints credentials,
# tokens, signing keys, API keys, request bodies, or raw process output.
set -euo pipefail
umask 077

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

TMP=""
CHECK_PY=""
GATEWAY_PID=""
PORT=""
TEMP_DB=""
LOG=""
DB_CREATED=0
DB_CREATE_ATTEMPTED=0
DB_CLEANUP_REPORTED=0
TMP_FINALIZED=0
FAILED=0
SEC_SCAN_OK=0

emit() {
  printf '%s\n' "$1"
  if [ -n "$TMP" ] && [ -d "$TMP" ]; then
    printf '%s\n' "$1" >> "$TMP/check-results.txt"
  fi
}

pass() { emit "PASS $1 $2"; }
fail() { emit "FAIL $1 $2"; FAILED=$((FAILED + 1)); }

guard_fail() {
  fail "$1" "$2"
  emit "SMOKE FAILED"
  exit 1
}

run_helper() {
  python3 "$CHECK_PY" "$@" 2>>"$TMP/helper.err"
}

pid_exited() {
  local pid="$1"
  if ! kill -0 "$pid" 2>/dev/null; then
    return 0
  fi
  local stat
  if stat=$(ps -o stat= -p "$pid" 2>/dev/null); then
    stat=$(printf '%s' "$stat" | tr -d '[:space:]')
    case "$stat" in
      Z*) return 0 ;;
    esac
  fi
  # Unknown state must never be treated as exited: cleanup must still wait
  # for a live process instead of skipping TERM/KILL and hanging on wait.
  return 1
}

wait_pid_exit() {
  local pid="$1"
  local ticks="$2"
  local i=0
  while [ "$i" -lt "$ticks" ]; do
    if pid_exited "$pid"; then
      return 0
    fi
    sleep 0.1
    i=$((i + 1))
  done
  pid_exited "$pid"
}

psql_maint() {
  (
    . "$TMP/psql-maint.sh"
    psql -X -q -A -t -v ON_ERROR_STOP=1 -c "$1"
  ) 2>>"$TMP/psql.err"
}

psql_admin() {
  (
    . "$TMP/psql-admin.sh"
    psql -X -q -A -t -v ON_ERROR_STOP=1 -c "$1"
  ) 2>>"$TMP/psql.err"
}

drop_temp_db() {
  if [ -z "$TEMP_DB" ]; then
    return 1
  fi
  psql_maint "DROP DATABASE IF EXISTS \"$TEMP_DB\" WITH (FORCE)" >/dev/null
}

temp_db_absent() {
  local count
  if ! count=$(psql_maint "SELECT count(*) FROM pg_database WHERE datname = '$TEMP_DB'"); then
    return 1
  fi
  [ "$count" = "0" ]
}

stop_gateway_quiet() {
  local pid="$GATEWAY_PID"
  GATEWAY_PID=""
  if [ -z "$pid" ]; then
    return 0
  fi
  if ! pid_exited "$pid"; then
    kill -TERM "$pid" 2>/dev/null || true
    if ! wait_pid_exit "$pid" 150; then
      kill -KILL "$pid" 2>/dev/null || true
      wait_pid_exit "$pid" 50 || true
    fi
  fi
  wait "$pid" 2>/dev/null || true
}

finalize_tmp() {
  if [ "$TMP_FINALIZED" -eq 1 ]; then
    return 0
  fi
  TMP_FINALIZED=1
  if [ -z "$TMP" ] || [ ! -d "$TMP" ]; then
    return 0
  fi
  if [ "${SMOKE_KEEP_TMP:-}" = "1" ] && [ "$SEC_SCAN_OK" -eq 1 ]; then
    find "$TMP" -mindepth 1 -maxdepth 1 \
      ! -name 'gateway.log' ! -name 'check-results.txt' \
      -exec rm -rf {} + 2>/dev/null || true
    printf 'KEEP_TMP_DIR %s\n' "$TMP"
  else
    if [ "${SMOKE_KEEP_TMP:-}" = "1" ]; then
      printf 'KEEP_TMP_SKIPPED redaction scan not verified\n'
    fi
    rm -rf "$TMP"
  fi
}

cleanup() {
  local status=$?
  trap - EXIT INT TERM
  if [ -n "$GATEWAY_PID" ]; then
    stop_gateway_quiet
  fi
  if [ "$DB_CREATED" -eq 1 ] || [ "$DB_CREATE_ATTEMPTED" -eq 1 ]; then
    if drop_temp_db && temp_db_absent; then
      DB_CREATED=0
      DB_CREATE_ATTEMPTED=0
    else
      if [ "$DB_CLEANUP_REPORTED" -eq 0 ]; then
        emit "FAIL CLEANUP_DB_DROPPED temporary database cleanup failed"
        FAILED=$((FAILED + 1))
      fi
      status=1
    fi
  fi
  finalize_tmp
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Environment guards run before any local resource is created.
if [ "$(printf '%s' "${APP_ENV:-}" | tr '[:upper:]' '[:lower:]')" = "prod" ]; then
  guard_fail SETUP_CONFIG "refusing to run with APP_ENV=prod"
fi

missing_vars=""
if [ -z "${TEST_DATABASE_URL:-}" ]; then
  missing_vars="$missing_vars TEST_DATABASE_URL"
fi
if [ -z "${GATEWAY_DATABASE_URL:-}" ]; then
  missing_vars="$missing_vars GATEWAY_DATABASE_URL"
fi
if [ -n "$missing_vars" ]; then
  guard_fail SETUP_CONFIG "missing required environment variable(s):$missing_vars"
fi

missing_tools=""
for tool in go curl psql python3 ps; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    missing_tools="$missing_tools $tool"
  fi
done
if [ -n "$missing_tools" ]; then
  guard_fail SETUP_CONFIG "missing required tool(s):$missing_tools"
fi

TMP=$(mktemp -d "${TMPDIR:-/tmp}/cairn-smoke.XXXXXX")
chmod 700 "$TMP"
CHECK_PY="$TMP/lib/check.py"
mkdir -p "$TMP/lib" "$TMP/bin" "$TMP/bodies" "$TMP/headers" "$TMP/errors" \
  "$TMP/curl" "$TMP/identity" "$TMP/payloads"
touch "$TMP/check-results.txt" "$TMP/helper.err" "$TMP/psql.err" \
  "$TMP/curl.err" "$TMP/secrets.tsv"
chmod 600 "$TMP/check-results.txt" "$TMP/helper.err" "$TMP/psql.err" \
  "$TMP/curl.err" "$TMP/secrets.tsv"

cat > "$CHECK_PY" <<'PYEOF'
#!/usr/bin/env python3
"""Smoke helper: URL preparation, HTTP/DB assertions, and redaction scanning.

Generated into the smoke temporary directory by run-gateway-smoke.sh. It never
prints credentials, tokens, request bodies, or raw process output; failure
reasons contain only structural information.
"""
import copy
import json
import os
import re
import secrets
import shlex
import socket
import sys
import urllib.parse


class CheckError(Exception):
    pass


def die(reason):
    print(reason)
    sys.exit(1)


def write_private(path, text):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as handle:
        handle.write(text)
    os.chmod(path, 0o600)


def append_secret(secrets_tsv, category, value):
    if value is None:
        return
    value = value.replace("\n", "").replace("\r", "")
    if not value:
        return
    fd = os.open(secrets_tsv, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
    with os.fdopen(fd, "a", encoding="utf-8") as handle:
        handle.write("%s\t%s\n" % (category, value))


def load_secrets(secrets_tsv):
    items = []
    seen = set()
    try:
        with open(secrets_tsv, encoding="utf-8") as handle:
            for line in handle:
                line = line.rstrip("\n")
                if "\t" not in line:
                    continue
                category, value = line.split("\t", 1)
                if not value:
                    continue
                key = (category, value)
                if key in seen:
                    continue
                seen.add(key)
                items.append(key)
    except OSError:
        pass
    return items


def load_json(path):
    try:
        with open(path, encoding="utf-8") as handle:
            return json.load(handle)
    except (OSError, ValueError):
        raise CheckError("missing-or-invalid-json")


def read_text(path):
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read()
    except OSError:
        raise CheckError("missing-file")


def parse_status(value):
    if not re.fullmatch(r"[0-9]{3}", str(value)):
        raise CheckError("invalid-http-status")
    return int(value)


def parse_bool(value):
    if value == "true":
        return True
    if value == "false":
        return False
    raise CheckError("invalid-boolean-expectation")


def header_has_no_store(path):
    try:
        text = read_text(path)
    except CheckError:
        return False
    for line in text.splitlines():
        if ":" not in line:
            continue
        name, value = line.split(":", 1)
        if name.strip().lower() != "cache-control":
            continue
        directives = [part.strip().lower() for part in value.split(",")]
        if "no-store" in directives:
            return True
    return False


def is_uuid(value):
    if not isinstance(value, str):
        return False
    return re.fullmatch(
        r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}",
        value,
    ) is not None


def parse_db_url(name, raw):
    if not raw:
        raise CheckError(name + " is empty")
    try:
        parsed = urllib.parse.urlsplit(raw)
        port = parsed.port or 5432
    except ValueError:
        raise CheckError(name + " is not a valid URL")
    if parsed.scheme not in ("postgres", "postgresql"):
        raise CheckError(name + " must use a postgres scheme")
    if not parsed.username:
        raise CheckError(name + " is missing username")
    if not parsed.password:
        raise CheckError(name + " is missing password")
    if not parsed.hostname:
        raise CheckError(name + " is missing host")
    db = parsed.path.lstrip("/")
    if not db:
        raise CheckError(name + " is missing database name")
    user = urllib.parse.unquote(parsed.username)
    password = urllib.parse.unquote(parsed.password)
    for field in (parsed.hostname, user, password, db):
        if any(ch in field for ch in ("\n", "\r", "\x00")):
            raise CheckError(name + " contains an unsupported control character")
    query = {}
    for key, values in urllib.parse.parse_qs(
        parsed.query, keep_blank_values=True
    ).items():
        if values:
            query[key] = values[-1]
    return {
        "scheme": parsed.scheme,
        "host": parsed.hostname,
        "port": port,
        "user": user,
        "password": password,
        "db": db,
        "query": query,
    }


def replace_db(raw, db):
    parsed = urllib.parse.urlsplit(raw)
    return urllib.parse.urlunsplit(
        (parsed.scheme, parsed.netloc, "/" + db, parsed.query, "")
    )


def pgpass_escape(value):
    return value.replace("\\", "\\\\").replace(":", "\\:")


def pgpass_line(parsed, db):
    fields = (
        parsed["host"],
        str(parsed["port"]),
        db,
        parsed["user"],
        parsed["password"],
    )
    return ":".join(pgpass_escape(field) for field in fields)


def write_psql_env(path, parsed, db, pgpass_path):
    lines = [
        "unset PGPASSWORD 2>/dev/null || true",
        "export PGHOST=" + shlex.quote(parsed["host"]),
        "export PGPORT=" + shlex.quote(str(parsed["port"])),
        "export PGUSER=" + shlex.quote(parsed["user"]),
        "export PGDATABASE=" + shlex.quote(db),
        "export PGPASSFILE=" + shlex.quote(pgpass_path),
        "export PGAPPNAME='cairn-smoke'",
        "export PGCONNECT_TIMEOUT='5'",
    ]
    mapping = {
        "sslmode": "PGSSLMODE",
        "sslrootcert": "PGSSLROOTCERT",
        "sslcert": "PGSSLCERT",
        "sslkey": "PGSSLKEY",
        "connect_timeout": "PGCONNECT_TIMEOUT",
        "options": "PGOPTIONS",
    }
    for key, env_name in mapping.items():
        if key in parsed["query"]:
            lines.append("export %s=%s" % (env_name, shlex.quote(parsed["query"][key])))
    write_private(path, "\n".join(lines) + "\n")


def cmd_urls(tmp):
    raw_test = os.environ.get("TEST_DATABASE_URL", "")
    raw_gate = os.environ.get("GATEWAY_DATABASE_URL", "")
    test = parse_db_url("TEST_DATABASE_URL", raw_test)
    gate = parse_db_url("GATEWAY_DATABASE_URL", raw_gate)
    temp_db = "cairn_smoke_" + secrets.token_hex(6)
    admin_url = replace_db(raw_test, temp_db)
    runtime_url = replace_db(raw_gate, temp_db)

    write_private(
        os.path.join(tmp, "urls.env"),
        "SMOKE_TEMP_DB=%s\nSMOKE_ADMIN_URL=%s\nSMOKE_RUNTIME_URL=%s\n"
        % (
            shlex.quote(temp_db),
            shlex.quote(admin_url),
            shlex.quote(runtime_url),
        ),
    )
    write_private(
        os.path.join(tmp, "urls.json"),
        json.dumps(
            {
                "temp_db": temp_db,
                "admin_url": admin_url,
                "runtime_url": runtime_url,
            },
            indent=2,
        )
        + "\n",
    )
    write_private(os.path.join(tmp, "temp_db.txt"), temp_db + "\n")

    pgpass_path = os.path.join(tmp, "pgpass")
    pgpass_text = "\n".join(
        [pgpass_line(test, test["db"]), pgpass_line(test, temp_db)]
    ) + "\n"
    write_private(pgpass_path, pgpass_text)
    write_psql_env(os.path.join(tmp, "psql-maint.sh"), test, test["db"], pgpass_path)
    write_psql_env(os.path.join(tmp, "psql-admin.sh"), test, temp_db, pgpass_path)

    secrets_tsv = os.path.join(tmp, "secrets.tsv")
    append_secret(secrets_tsv, "db_password", test["password"])
    append_secret(secrets_tsv, "db_password", gate["password"])
    append_secret(secrets_tsv, "database_url", raw_test)
    append_secret(secrets_tsv, "database_url", raw_gate)
    append_secret(secrets_tsv, "database_url", admin_url)
    append_secret(secrets_tsv, "database_url", runtime_url)
    return "urls-prepared"


def cmd_fixtures(tmp):
    suffix = secrets.token_hex(4)
    fixtures = {
        "user_subject": "smoke-user-" + suffix,
        "admin_subject": "smoke-admin-" + suffix,
        "operator_subject": "smoke-operator-" + suffix,
        "unknown_subject": "smoke-unknown-" + suffix,
        "user_display": "Smoke User " + suffix,
        "admin_display": "Smoke Admin " + suffix,
        "operator_display": "Smoke Operator " + suffix,
        "message_content": "smoke-message-" + suffix,
        "denied_content": "smoke-denied-" + suffix,
    }
    write_private(
        os.path.join(tmp, "fixtures.json"), json.dumps(fixtures, indent=2) + "\n"
    )
    payloads = os.path.join(tmp, "payloads")

    user_payload = {
        "provider": "joymini",
        "issuer": "user",
        "subject": fixtures["user_subject"],
        "principal_type": "HUMAN",
        "scopes": ["im"],
        "profile": {"display_name": fixtures["user_display"]},
    }
    admin_payload = {
        "provider": "joymini",
        "issuer": "admin",
        "subject": fixtures["admin_subject"],
        "principal_type": "OPERATOR",
        "scopes": ["im", "im_admin"],
        "profile": {"display_name": fixtures["admin_display"]},
    }
    operator_payload = {
        "provider": "joymini",
        "issuer": "user",
        "subject": fixtures["operator_subject"],
        "principal_type": "OPERATOR",
        "scopes": ["im"],
        "profile": {"display_name": fixtures["operator_display"]},
    }
    unknown_payload = {
        "provider": "joymini",
        "issuer": "unknown",
        "subject": fixtures["unknown_subject"],
        "principal_type": "HUMAN",
        "scopes": ["im"],
    }
    write_private(os.path.join(payloads, "token-user.json"), json.dumps(user_payload) + "\n")
    write_private(os.path.join(payloads, "token-admin.json"), json.dumps(admin_payload) + "\n")
    write_private(os.path.join(payloads, "token-operator.json"), json.dumps(operator_payload) + "\n")
    write_private(os.path.join(payloads, "token-unknown.json"), json.dumps(unknown_payload) + "\n")
    write_private(
        os.path.join(payloads, "conversation-create.json"),
        json.dumps({"type": "GROUP", "name": "Smoke Group"}) + "\n",
    )
    write_private(
        os.path.join(payloads, "message-send.json"),
        json.dumps({"type": "TEXT", "content": fixtures["message_content"]}) + "\n",
    )
    write_private(
        os.path.join(payloads, "message-denied.json"),
        json.dumps({"type": "TEXT", "content": fixtures["denied_content"]}) + "\n",
    )

    secrets_tsv = os.path.join(tmp, "secrets.tsv")
    for key in ("user_subject", "admin_subject", "operator_subject", "unknown_subject"):
        append_secret(secrets_tsv, "synthetic_subject", fixtures[key])
    for key in ("user_display", "admin_display", "operator_display"):
        append_secret(secrets_tsv, "synthetic_display_name", fixtures[key])
    append_secret(secrets_tsv, "message_content", fixtures["message_content"])
    append_secret(secrets_tsv, "message_content", fixtures["denied_content"])
    return "fixtures-prepared"


def cmd_port():
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    finally:
        sock.close()
    if not (1 <= port <= 65535):
        raise CheckError("ephemeral-port-invalid")
    return str(port)


def cmd_env_files(tmp, port_text):
    if not re.fullmatch(r"[0-9]+", port_text):
        raise CheckError("ephemeral-port-invalid")
    port = int(port_text)
    if not (1 <= port <= 65535):
        raise CheckError("ephemeral-port-invalid")
    urls = load_json(os.path.join(tmp, "urls.json"))
    signing_key = secrets.token_hex(32)
    append_secret(os.path.join(tmp, "secrets.tsv"), "signing_key", signing_key)
    lines = [
        "export APP_ENV='dev'",
        "export SERVICE_NAME='gateway'",
        "export VERSION='0.1.0'",
        "export LOG_LEVEL='info'",
        "export GATEWAY_HTTP_ADDR=" + shlex.quote("127.0.0.1:" + str(port)),
        "export GATEWAY_HTTP_RATE_LIMIT_RPS='100'",
        "export GATEWAY_HTTP_RATE_LIMIT_BURST='200'",
        "export GATEWAY_HTTP_MAX_BODY_BYTES='1048576'",
        "export GATEWAY_SHUTDOWN_TIMEOUT_SECONDS='10'",
        "export GATEWAY_CORS_ALLOWED_ORIGINS=''",
        "export AUTH_TOKEN_SIGNING_KEY=" + shlex.quote(signing_key),
        "export AUTH_TOKEN_SIGNING_KEY_ID='smoke-1'",
        "export AUTH_TOKEN_PREVIOUS_VERIFY_KEYS=''",
        "export AUTH_TOKEN_TTL_SECONDS='900'",
        "export AUTH_MOCK_IDENTITY_ENABLED='false'",
        "export GATEWAY_DATABASE_URL=" + shlex.quote(urls["runtime_url"]),
    ]
    write_private(os.path.join(tmp, "gateway-env.sh"), "\n".join(lines) + "\n")
    return "gateway-env-prepared"


def cmd_register_key(issue_path, secrets_tsv, curl_cfg, expected_scopes_csv):
    issue = load_json(issue_path)
    required = {
        "id",
        "app_id",
        "name",
        "key_prefix",
        "scopes",
        "status",
        "api_key",
    }
    if not isinstance(issue, dict) or set(issue.keys()) != required:
        raise CheckError("issue-key-fields-mismatch")
    api_key = issue.get("api_key")
    if not isinstance(api_key, str) or not re.fullmatch(r"cairn_ak_[A-Za-z0-9_-]+", api_key):
        raise CheckError("invalid-api-key-format")
    if issue.get("status") != "ACTIVE":
        raise CheckError("api-key-not-active")
    scopes = issue.get("scopes")
    expected = sorted(
        scope.strip() for scope in expected_scopes_csv.split(",") if scope.strip()
    )
    if (
        not isinstance(scopes, list)
        or not all(isinstance(scope, str) for scope in scopes)
        or sorted(scopes) != expected
        or len(scopes) != len(set(scopes))
    ):
        raise CheckError("api-key-scopes-mismatch")
    if not isinstance(issue.get("key_prefix"), str) or not issue.get("key_prefix"):
        raise CheckError("api-key-prefix-invalid")
    write_private(curl_cfg, 'header = "X-API-Key: %s"\n' % api_key)
    append_secret(secrets_tsv, "api_key", api_key)
    return "key-registered"


def cmd_token_exchange(status, body_path, header_path, secrets_tsv, curl_cfg, expected_scopes_csv):
    code = parse_status(status)
    if code != 200:
        raise CheckError("status=%d expected=200" % code)
    raw = read_text(body_path)
    try:
        body = json.loads(raw)
    except ValueError:
        raise CheckError("invalid-token-response-json")
    required = {"access_token", "token_type", "expires_in", "scopes"}
    if not isinstance(body, dict) or set(body.keys()) != required:
        raise CheckError("token-response-fields-mismatch")
    if body.get("token_type") != "Bearer":
        raise CheckError("token-type-not-bearer")
    expires_in = body.get("expires_in")
    if not isinstance(expires_in, int) or isinstance(expires_in, bool) or expires_in <= 0:
        raise CheckError("token-expires-in-invalid")
    token = body.get("access_token")
    if not isinstance(token, str) or not re.fullmatch(r"[A-Za-z0-9._~+/=-]+", token):
        raise CheckError("access-token-format-invalid")
    scopes = body.get("scopes")
    expected = sorted(
        scope.strip() for scope in expected_scopes_csv.split(",") if scope.strip()
    )
    if (
        not isinstance(scopes, list)
        or not all(isinstance(scope, str) for scope in scopes)
        or sorted(scopes) != expected
        or len(scopes) != len(set(scopes))
    ):
        raise CheckError("token-scopes-mismatch")
    if not header_has_no_store(header_path):
        raise CheckError("cache-control-no-store-missing")
    hits = {}
    for category, value in load_secrets(secrets_tsv):
        if category == "access_token":
            continue
        if value in raw:
            hits[category] = hits.get(category, 0) + 1
    if hits:
        raise CheckError(
            "token-response-leaked " + " ".join("%s=%d" % (k, hits[k]) for k in sorted(hits))
        )
    write_private(curl_cfg, 'header = "Authorization: Bearer %s"\n' % token)
    append_secret(secrets_tsv, "access_token", token)
    return "status=200 token-issued"


def cmd_assert_error(status, body_path, header_path, expected_status, expected_code, expected_retryable, check_no_store):
    code = parse_status(status)
    want = parse_status(expected_status)
    if code != want:
        raise CheckError("status=%d expected=%d" % (code, want))
    body = load_json(body_path)
    allowed = {"code", "message", "request_id", "retryable", "details"}
    required = {"code", "message", "request_id", "retryable"}
    if not isinstance(body, dict) or not required.issubset(body.keys()):
        raise CheckError("error-envelope-fields-missing")
    if not set(body.keys()).issubset(allowed):
        raise CheckError("error-envelope-has-unknown-fields")
    if body.get("code") != expected_code:
        raise CheckError("error-code-mismatch")
    if not isinstance(body.get("message"), str) or not body.get("message"):
        raise CheckError("error-message-invalid")
    if not isinstance(body.get("request_id"), str) or not body.get("request_id"):
        raise CheckError("error-request-id-invalid")
    retryable = body.get("retryable")
    if not isinstance(retryable, bool) or retryable != parse_bool(expected_retryable):
        raise CheckError("error-retryable-mismatch")
    if "details" in body and not isinstance(body["details"], dict):
        raise CheckError("error-details-invalid")
    if check_no_store == "1" and not header_has_no_store(header_path):
        raise CheckError("cache-control-no-store-missing")
    return "status=%d code=%s retryable=%s" % (
        code,
        expected_code,
        "true" if retryable else "false",
    )


def assert_probe_body(kind, status, body_path):
    code = parse_status(status)
    if code != 200:
        raise CheckError("%s status=%d expected=200" % (kind, code))
    body = load_json(body_path)
    if not isinstance(body, dict) or set(body.keys()) != {"status", "service", "version"}:
        raise CheckError("%s response-fields-mismatch" % kind)
    want_status = "ok" if kind == "health" else "ready"
    if body.get("status") != want_status:
        raise CheckError("%s status-field-mismatch" % kind)
    if body.get("service") != "gateway":
        raise CheckError("%s service-mismatch" % kind)
    if body.get("version") != "0.1.0":
        raise CheckError("%s version-mismatch" % kind)


def cmd_assert_probes(h_status, h_body, r_status, r_body):
    assert_probe_body("health", h_status, h_body)
    assert_probe_body("ready", r_status, r_body)
    return "health=200 ready=200"


ACTOR_TYPES = ["HUMAN", "BOT", "AGENT", "OPERATOR", "SERVICE"]


def baseline_features():
    return {
        "im.message.send": {
            "default_effect": "ALLOW",
            "allowed_actor_types": list(ACTOR_TYPES),
            "rules": [],
        },
        "im.conversation.create": {
            "default_effect": "ALLOW",
            "allowed_actor_types": list(ACTOR_TYPES),
            "rules": [],
        },
        "im.voice.call": {
            "default_effect": "DENY",
            "allowed_actor_types": ["HUMAN"],
            "rules": [],
        },
    }


def load_policy_body(status, body_path, expected_version):
    code = parse_status(status)
    if code != 200:
        raise CheckError("status=%d expected=200" % code)
    body = load_json(body_path)
    if not isinstance(body, dict) or set(body.keys()) != {
        "version",
        "schema_version",
        "features",
    }:
        raise CheckError("policy-response-fields-mismatch")
    version = body.get("version")
    if not isinstance(version, int) or isinstance(version, bool) or version != expected_version:
        raise CheckError("policy-version-mismatch")
    if body.get("schema_version") != 1:
        raise CheckError("policy-schema-version-mismatch")
    features = body.get("features")
    if not isinstance(features, dict) or set(features.keys()) != set(baseline_features().keys()):
        raise CheckError("policy-feature-set-mismatch")
    for name, feature in features.items():
        if not isinstance(feature, dict) or set(feature.keys()) != {
            "default_effect",
            "allowed_actor_types",
            "rules",
        }:
            raise CheckError("policy-feature-fields-mismatch")
        if feature["default_effect"] not in ("ALLOW", "DENY"):
            raise CheckError("policy-default-effect-invalid")
        actors = feature["allowed_actor_types"]
        if not isinstance(actors, list) or not all(isinstance(a, str) for a in actors):
            raise CheckError("policy-allowed-actor-types-invalid")
        rules = feature["rules"]
        if not isinstance(rules, list):
            raise CheckError("policy-rules-invalid")
        for rule in rules:
            if not isinstance(rule, dict) or not set(rule.keys()).issubset(
                {"role", "conversation_type", "effect"}
            ):
                raise CheckError("policy-rule-fields-mismatch")
            if rule.get("effect") not in ("ALLOW", "DENY"):
                raise CheckError("policy-rule-effect-invalid")
    return body


def normalized_features(features):
    normalized = {}
    for name, feature in features.items():
        item = copy.deepcopy(feature)
        item["allowed_actor_types"] = sorted(item.get("allowed_actor_types", []))
        item["rules"] = sorted(
            item.get("rules", []), key=lambda rule: json.dumps(rule, sort_keys=True)
        )
        normalized[name] = item
    return normalized


def describe_feature_mismatch(actual, expected):
    actual_norm = normalized_features(actual)
    expected_norm = normalized_features(expected)
    for name in sorted(expected_norm):
        feature = actual_norm.get(name, {})
        wanted = expected_norm[name]
        if feature == wanted:
            continue
        labels = (("default_effect", "default"), ("allowed_actor_types", "actors"), ("rules", "rules"))
        for field, label in labels:
            if feature.get(field) != wanted.get(field):
                return "%s.%s" % (name, label)
        return name
    return "features"


def cmd_assert_policy_baseline(status, body_path, expected_version_text):
    body = load_policy_body(status, body_path, int(expected_version_text))
    expected = baseline_features()
    if normalized_features(body["features"]) != normalized_features(expected):
        raise CheckError(
            "policy-baseline-features-mismatch:" + describe_feature_mismatch(body["features"], expected)
        )
    return "version=%d schema=1 features=3" % int(expected_version_text)


def expected_updated_features():
    features = baseline_features()
    features["im.message.send"]["rules"] = [
        {"role": "OWNER", "conversation_type": "GROUP", "effect": "DENY"}
    ]
    return features


def cmd_assert_policy_updated(status, body_path, expected_version_text):
    body = load_policy_body(status, body_path, int(expected_version_text))
    expected = expected_updated_features()
    if normalized_features(body["features"]) != normalized_features(expected):
        raise CheckError(
            "policy-updated-features-mismatch:" + describe_feature_mismatch(body["features"], expected)
        )
    return "version=%d schema=1 rules=1" % int(expected_version_text)


def cmd_build_update(mode, source_path, out_path):
    source = load_json(source_path)
    if not isinstance(source, dict) or not isinstance(source.get("features"), dict):
        raise CheckError("policy-source-invalid")
    features = copy.deepcopy(source["features"])
    send_feature = features.get("im.message.send")
    if not isinstance(send_feature, dict) or not isinstance(send_feature.get("rules"), list):
        raise CheckError("policy-source-invalid")

    if mode in ("deny", "stale"):
        if source.get("version") != 0:
            raise CheckError("policy-source-version-mismatch")
        if mode == "deny":
            send_feature["rules"] = [
                {"role": "OWNER", "conversation_type": "GROUP", "effect": "DENY"}
            ]
        else:
            send_feature["rules"] = [
                {"role": "OWNER", "conversation_type": "GROUP", "effect": "DENY"},
                {"role": "MEMBER", "conversation_type": "GROUP", "effect": "ALLOW"},
            ]
        payload = {
            "expected_version": 0,
            "schema_version": 1,
            "features": features,
        }
        write_private(
            out_path,
            json.dumps(payload, separators=(",", ":"), ensure_ascii=False) + "\n",
        )
        return "payload-%s" % mode

    if mode in ("unchanged", "unknown"):
        if source.get("version") != 1:
            raise CheckError("policy-source-version-mismatch")
        payload = {
            "expected_version": 1,
            "schema_version": 1,
            "features": features,
        }
        if mode == "unknown":
            payload["unexpected_field"] = True
        write_private(
            out_path,
            json.dumps(payload, separators=(",", ":"), ensure_ascii=False) + "\n",
        )
        return "payload-%s" % mode

    if mode == "oversize":
        payload = {
            "expected_version": 1,
            "schema_version": 1,
            "features": features,
            "padding": "a" * 1100000,
        }
        write_private(
            out_path,
            json.dumps(payload, separators=(",", ":"), ensure_ascii=False) + "\n",
        )
        return "payload-oversize"

    raise CheckError("unknown-payload-mode")


def cmd_assert_conversation(status, body_path, out_id_file):
    code = parse_status(status)
    if code != 201:
        raise CheckError("status=%d expected=201" % code)
    body = load_json(body_path)
    expected_keys = {
        "id",
        "type",
        "status",
        "name",
        "external_ref",
        "direct_a_participant_id",
        "direct_b_participant_id",
        "is_mute_all",
        "created_by_participant_id",
        "created_at",
        "updated_at",
    }
    if not isinstance(body, dict) or set(body.keys()) != expected_keys:
        raise CheckError("conversation-response-fields-mismatch")
    if not is_uuid(body.get("id")):
        raise CheckError("conversation-id-invalid")
    if body.get("type") != "GROUP":
        raise CheckError("conversation-type-mismatch")
    if body.get("status") != "ACTIVE":
        raise CheckError("conversation-status-mismatch")
    if body.get("name") != "Smoke Group":
        raise CheckError("conversation-name-mismatch")
    if body.get("external_ref") is not None:
        raise CheckError("conversation-external-ref-not-null")
    if body.get("direct_a_participant_id") is not None or body.get("direct_b_participant_id") is not None:
        raise CheckError("conversation-direct-fields-not-null")
    if body.get("is_mute_all") is not False:
        raise CheckError("conversation-mute-all-mismatch")
    if not is_uuid(body.get("created_by_participant_id")):
        raise CheckError("conversation-creator-invalid")
    for key in ("created_at", "updated_at"):
        if not isinstance(body.get(key), str) or not body.get(key):
            raise CheckError("conversation-timestamps-invalid")
    write_private(out_id_file, body["id"] + "\n")
    return "status=201 type=GROUP"


def validate_message_body(status, body_path, expected_http, expected_seq, expected_content):
    code = parse_status(status)
    want = parse_status(str(expected_http))
    if code != want:
        raise CheckError("status=%d expected=%d" % (code, want))
    body = load_json(body_path)
    expected_keys = {
        "id",
        "conversation_id",
        "seq",
        "sender_participant_id",
        "type",
        "content",
        "meta",
        "created_at",
        "is_self",
    }
    if not isinstance(body, dict) or set(body.keys()) != expected_keys:
        raise CheckError("message-response-fields-mismatch")
    if not is_uuid(body.get("id")):
        raise CheckError("message-id-invalid")
    if not is_uuid(body.get("conversation_id")):
        raise CheckError("message-conversation-id-invalid")
    seq = body.get("seq")
    if not isinstance(seq, int) or isinstance(seq, bool) or seq != expected_seq:
        raise CheckError("message-seq-mismatch")
    sender = body.get("sender_participant_id")
    if not is_uuid(sender):
        raise CheckError("message-sender-invalid")
    if body.get("type") != "TEXT":
        raise CheckError("message-type-mismatch")
    if body.get("content") != expected_content:
        raise CheckError("message-content-mismatch")
    if body.get("meta") != {}:
        raise CheckError("message-meta-mismatch")
    if not isinstance(body.get("created_at"), str) or not body.get("created_at"):
        raise CheckError("message-timestamp-invalid")
    if body.get("is_self") is not True:
        raise CheckError("message-is-self-mismatch")
    return body


def cmd_assert_message(status, body_path, expected_http, expected_seq, expected_id_file, out_id_file, fixtures_path, content_key):
    fixtures = load_json(fixtures_path)
    if content_key not in fixtures:
        raise CheckError("fixture-key-missing")
    body = validate_message_body(
        status,
        body_path,
        int(expected_http),
        int(expected_seq),
        fixtures[content_key],
    )
    if expected_id_file != "-":
        expected_id = read_text(expected_id_file).strip()
        if body["id"] != expected_id:
            raise CheckError("message-id-mismatch")
    if out_id_file != "-":
        write_private(out_id_file, body["id"] + "\n")
    return "status=%s seq=%s" % (expected_http, expected_seq)


def cmd_assert_history(status, body_path, expected_count, expected_message_id_file, fixtures_path):
    code = parse_status(status)
    if code != 200:
        raise CheckError("status=%d expected=200" % code)
    body = load_json(body_path)
    if not isinstance(body, dict) or set(body.keys()) != {"items", "has_more"}:
        raise CheckError("history-response-fields-mismatch")
    if body.get("has_more") is not False:
        raise CheckError("history-has-more-mismatch")
    items = body.get("items")
    want_count = int(expected_count)
    if not isinstance(items, list) or len(items) != want_count:
        raise CheckError("history-item-count-mismatch")
    expected_id = read_text(expected_message_id_file).strip()
    fixtures = load_json(fixtures_path)
    expected_keys = {
        "id",
        "conversation_id",
        "seq",
        "sender_participant_id",
        "type",
        "content",
        "meta",
        "created_at",
        "is_self",
    }
    for item in items:
        if not isinstance(item, dict) or set(item.keys()) != expected_keys:
            raise CheckError("history-item-fields-mismatch")
        if item.get("id") != expected_id:
            raise CheckError("history-item-id-mismatch")
        if item.get("seq") != 1:
            raise CheckError("history-item-seq-mismatch")
        if item.get("type") != "TEXT":
            raise CheckError("history-item-type-mismatch")
        if item.get("content") != fixtures["message_content"]:
            raise CheckError("history-item-content-mismatch")
        if item.get("meta") != {}:
            raise CheckError("history-item-meta-mismatch")
        if item.get("is_self") is not True:
            raise CheckError("history-item-is-self-mismatch")
    return "status=200 items=%d" % want_count


def cmd_assert_audit(audit_path, fixtures_path, secrets_tsv):
    data = load_json(audit_path)
    if not isinstance(data, dict):
        raise CheckError("audit-query-result-invalid")
    count = data.get("count")
    if not isinstance(count, int) or isinstance(count, bool) or count != 1:
        raise CheckError("audit-count-mismatch")
    if data.get("event_type") != "im_capability_policy_updated":
        raise CheckError("audit-event-type-mismatch")
    if data.get("resource_type") != "im_capability_policy":
        raise CheckError("audit-resource-type-mismatch")
    if data.get("resource_matches_app") is not True:
        raise CheckError("audit-resource-mismatch")
    if data.get("actor_present") is not True:
        raise CheckError("audit-actor-missing")
    if data.get("actor_type") != "OPERATOR":
        raise CheckError("audit-actor-type-mismatch")
    if data.get("request_id_present") is not True:
        raise CheckError("audit-request-id-missing")
    metadata_text = data.get("metadata")
    if not isinstance(metadata_text, str):
        raise CheckError("audit-metadata-missing")
    try:
        metadata = json.loads(metadata_text)
    except ValueError:
        raise CheckError("audit-metadata-invalid-json")
    expected_keys = {
        "previous_version",
        "version",
        "previous_snapshot_hash",
        "snapshot_hash",
        "changed_features",
    }
    if not isinstance(metadata, dict) or set(metadata.keys()) != expected_keys:
        raise CheckError("audit-metadata-fields-mismatch")
    if metadata.get("previous_version") != 0 or metadata.get("version") != 1:
        raise CheckError("audit-metadata-version-mismatch")
    hashes = []
    for key in ("previous_snapshot_hash", "snapshot_hash"):
        value = metadata.get(key)
        if not isinstance(value, str) or not re.fullmatch(r"[0-9a-f]{64}", value):
            raise CheckError("audit-metadata-hash-invalid")
        hashes.append(value)
    if hashes[0] == hashes[1]:
        raise CheckError("audit-metadata-hashes-equal")
    if metadata.get("changed_features") != ["im.message.send"]:
        raise CheckError("audit-metadata-changed-features-mismatch")
    lowered = metadata_text.lower()
    for token in (
        "default_effect",
        "allowed_actor_types",
        "conversation_type",
        '"effect"',
        '"rules"',
        '"role"',
        "owner",
        "human",
    ):
        if token in lowered:
            raise CheckError("audit-metadata-leaked-policy-detail")
    hits = {}
    fixtures = load_json(fixtures_path)
    for key in ("message_content", "denied_content"):
        if fixtures[key] in metadata_text:
            hits["message_content"] = hits.get("message_content", 0) + 1
    for category, value in load_secrets(secrets_tsv):
        if value in metadata_text:
            hits[category] = hits.get(category, 0) + 1
    if hits:
        raise CheckError(
            "audit-metadata-leaked " + " ".join("%s=%d" % (k, hits[k]) for k in sorted(hits))
        )
    return "events=1 metadata_keys=5"


def cmd_scan(mode, secrets_tsv, paths):
    if mode == "tolerant":
        db_url = re.compile(r"postgres(?:ql)?://(?!\[REDACTED\])")
        password = re.compile(r"(?i)\bpassword\s*=(?!\[REDACTED\])")
    else:
        db_url = re.compile(r"postgres(?:ql)?://")
        password = re.compile(r"(?i)\bpassword\s*=")
    patterns = [
        ("db_url", db_url),
        ("password_assignment", password),
        ("bearer_token", re.compile(r"(?i)\bbearer\s+(?!\[REDACTED\])\S+")),
        ("goroutine_dump", re.compile(r"\bgoroutine\b")),
        ("go_stack_frame", re.compile(r"\.go:\d+")),
        (
            "policy_snapshot_field",
            re.compile(r"\b(?:default_effect|allowed_actor_types|conversation_type)\b"),
        ),
        ("policy_rule_field", re.compile(r"(?i)\beffect\"?\s*[=:]")),
    ]
    files = []
    for path in paths:
        if os.path.isdir(path):
            for root, dirs, names in os.walk(path):
                dirs.sort()
                names.sort()
                for name in names:
                    files.append(os.path.join(root, name))
        elif os.path.isfile(path):
            files.append(path)
    secret_items = load_secrets(secrets_tsv)
    hits = {}
    scanned = 0
    for path in files:
        try:
            with open(path, "rb") as handle:
                text = handle.read().decode("utf-8", errors="replace")
        except OSError:
            continue
        scanned += 1
        for category, value in secret_items:
            count = text.count(value)
            if count:
                hits[category] = hits.get(category, 0) + count
        for name, pattern in patterns:
            count = sum(1 for _ in pattern.finditer(text))
            if count:
                hits[name] = hits.get(name, 0) + count
    if hits:
        raise CheckError(
            "hits " + " ".join("%s=%d" % (k, hits[k]) for k in sorted(hits))
        )
    return "clean files=%d" % scanned


def cmd_port_closed(port_text):
    if not re.fullmatch(r"[0-9]+", port_text):
        raise CheckError("port-invalid")
    port = int(port_text)
    try:
        sock = socket.create_connection(("127.0.0.1", port), timeout=0.5)
    except OSError:
        return "connection-refused"
    sock.close()
    raise CheckError("port-still-open")


def main():
    if len(sys.argv) < 2:
        die("missing-command")
    command = sys.argv[1]
    args = sys.argv[2:]
    try:
        if command == "urls" and len(args) == 1:
            result = cmd_urls(args[0])
        elif command == "fixtures" and len(args) == 1:
            result = cmd_fixtures(args[0])
        elif command == "port" and len(args) == 0:
            result = cmd_port()
        elif command == "env-files" and len(args) == 2:
            result = cmd_env_files(args[0], args[1])
        elif command == "register-key" and len(args) == 4:
            result = cmd_register_key(args[0], args[1], args[2], args[3])
        elif command == "token-exchange" and len(args) == 6:
            result = cmd_token_exchange(args[0], args[1], args[2], args[3], args[4], args[5])
        elif command == "assert-error" and len(args) == 7:
            result = cmd_assert_error(
                args[0], args[1], args[2], args[3], args[4], args[5], args[6]
            )
        elif command == "assert-probes" and len(args) == 4:
            result = cmd_assert_probes(args[0], args[1], args[2], args[3])
        elif command == "assert-policy-baseline" and len(args) == 3:
            result = cmd_assert_policy_baseline(args[0], args[1], args[2])
        elif command == "assert-policy-updated" and len(args) == 3:
            result = cmd_assert_policy_updated(args[0], args[1], args[2])
        elif command == "build-update" and len(args) == 3:
            result = cmd_build_update(args[0], args[1], args[2])
        elif command == "assert-conversation" and len(args) == 3:
            result = cmd_assert_conversation(args[0], args[1], args[2])
        elif command == "assert-message" and len(args) == 8:
            result = cmd_assert_message(
                args[0], args[1], args[2], args[3], args[4], args[5], args[6], args[7]
            )
        elif command == "assert-history" and len(args) == 5:
            result = cmd_assert_history(args[0], args[1], args[2], args[3], args[4])
        elif command == "assert-audit" and len(args) == 3:
            result = cmd_assert_audit(args[0], args[1], args[2])
        elif command == "scan" and len(args) >= 3:
            result = cmd_scan(args[0], args[1], args[2:])
        elif command == "port-closed" and len(args) == 1:
            result = cmd_port_closed(args[0])
        else:
            die("invalid-command-arguments")
        print(result)
    except CheckError as exc:
        die(str(exc))
    except SystemExit:
        raise
    except Exception:
        die("helper-internal-error")


if __name__ == "__main__":
    main()
PYEOF
chmod 600 "$CHECK_PY"

if reason=$(run_helper urls "$TMP"); then
  :
else
  guard_fail SETUP_CONFIG "${reason:-invalid-database-url}"
fi
. "$TMP/urls.env"
TEMP_DB="$SMOKE_TEMP_DB"

if role_count=$(psql_maint "SELECT count(*) FROM pg_roles WHERE rolname = 'cairn_runtime'"); then
  if [ "$role_count" != "1" ]; then
    guard_fail SETUP_CONFIG "role cairn_runtime missing; run deploy/docker/postgres/init/01-create-runtime-role.sh"
  fi
else
  guard_fail SETUP_CONFIG "cannot connect to TEST_DATABASE_URL"
fi
pass SETUP_CONFIG "environment validated"

if (cd "$ROOT/go" && go build -o "$TMP/bin/migrate" ./cmd/migrate \
  && go build -o "$TMP/bin/identityctl" ./cmd/identityctl \
  && go build -o "$TMP/bin/gateway" ./cmd/gateway) >"$TMP/build.out" 2>"$TMP/build.log"; then
  pass SETUP_BUILD "built migrate, identityctl, gateway binaries"
else
  fail SETUP_BUILD "go build failed"
  emit "SMOKE FAILED"
  exit 1
fi

DB_CREATE_ATTEMPTED=1
if psql_maint "CREATE DATABASE \"$TEMP_DB\"" >"$TMP/db-create.out" 2>>"$TMP/psql.err"; then
  DB_CREATED=1
else
  fail SETUP_DB_CREATE "create database failed (TEST_DATABASE_URL must allow CREATEDB)"
  emit "SMOKE FAILED"
  exit 1
fi
if ! psql_maint "GRANT CONNECT ON DATABASE \"$TEMP_DB\" TO cairn_runtime" >"$TMP/db-grant.out" 2>>"$TMP/psql.err"; then
  fail SETUP_DB_CREATE "grant connect on temporary database failed"
  emit "SMOKE FAILED"
  exit 1
fi
pass SETUP_DB_CREATE "temporary database created"

run_migrate() {
  (
    ADMIN_URL="$SMOKE_ADMIN_URL"
    export GATEWAY_MIGRATION_DATABASE_URL="$ADMIN_URL"
    unset ADMIN_URL
    export APP_ENV=dev
    export SERVICE_NAME=smoke-migrate
    export LOG_LEVEL=info
    exec "$TMP/bin/migrate"
  ) >"$TMP/migrate.out" 2>"$TMP/migrate.err"
}

run_identityctl() {
  local out="$1"
  shift
  (
    ADMIN_URL="$SMOKE_ADMIN_URL"
    export GATEWAY_MIGRATION_DATABASE_URL="$ADMIN_URL"
    unset ADMIN_URL
    export APP_ENV=dev
    export SERVICE_NAME=smoke-identityctl
    export LOG_LEVEL=info
    exec "$TMP/bin/identityctl" "$@"
  ) >"$out" 2>>"$TMP/identity/stderr.log"
}

if run_migrate; then
  expected_migrations=$(find "$ROOT/go/migrations/gateway" -maxdepth 1 -name '*.up.sql' | wc -l | tr -d '[:space:]')
  if mig_out=$(psql_admin "SELECT version::text || '|' || dirty::text FROM schema_migrations LIMIT 1") \
    && psql_admin "GRANT USAGE ON SCHEMA public TO cairn_runtime; REVOKE CREATE ON SCHEMA public FROM cairn_runtime; GRANT SELECT ON TABLE public.schema_migrations TO cairn_runtime" >"$TMP/runtime-grant.out" 2>>"$TMP/psql.err"; then
    if [ "$mig_out" = "${expected_migrations}|false" ]; then
      pass SETUP_MIGRATE "schema_version=${expected_migrations} dirty=false"
    else
      fail SETUP_MIGRATE "schema_migrations state mismatch"
      emit "SMOKE FAILED"
      exit 1
    fi
  else
    fail SETUP_MIGRATE "schema_migrations query or runtime grants failed"
    emit "SMOKE FAILED"
    exit 1
  fi
else
  fail SETUP_MIGRATE "migrate command failed"
  emit "SMOKE FAILED"
  exit 1
fi

identity_error=""
if ! run_identityctl "$TMP/identity/create-app.json" create-app --code smoke-app --name "Smoke App"; then
  identity_error="create-app failed"
fi
if [ -z "$identity_error" ]; then
  if ! run_identityctl "$TMP/identity/source-user.json" add-source --app smoke-app --provider joymini --issuer user; then
    identity_error="add-source user failed"
  fi
fi
if [ -z "$identity_error" ]; then
  if ! run_identityctl "$TMP/identity/source-admin.json" add-source --app smoke-app --provider joymini --issuer admin; then
    identity_error="add-source admin failed"
  fi
fi
if [ -z "$identity_error" ]; then
  if ! run_identityctl "$TMP/identity/key-user.json" issue-key --app smoke-app --name smoke-user-key --scopes im; then
    identity_error="issue-key user failed"
  fi
fi
if [ -z "$identity_error" ]; then
  if ! run_identityctl "$TMP/identity/key-admin.json" issue-key --app smoke-app --name smoke-admin-key --scopes im,im_admin; then
    identity_error="issue-key admin failed"
  fi
fi
if [ -z "$identity_error" ]; then
  if ! reason=$(run_helper register-key "$TMP/identity/key-user.json" "$TMP/secrets.tsv" "$TMP/curl/key-user.cfg" "im"); then
    identity_error="user-key-${reason:-invalid}"
  fi
fi
if [ -z "$identity_error" ]; then
  if ! reason=$(run_helper register-key "$TMP/identity/key-admin.json" "$TMP/secrets.tsv" "$TMP/curl/key-admin.cfg" "im,im_admin"); then
    identity_error="admin-key-${reason:-invalid}"
  fi
fi
if [ -z "$identity_error" ]; then
  if ! reason=$(run_helper fixtures "$TMP"); then
    identity_error="fixtures-${reason:-invalid}"
  fi
fi
if [ -z "$identity_error" ]; then
  pass SETUP_IDENTITY "synthetic app, sources, and api keys ready"
else
  fail SETUP_IDENTITY "$identity_error"
  emit "SMOKE FAILED"
  exit 1
fi

if ! PORT=$(run_helper port) || ! [[ "$PORT" =~ ^[0-9]+$ ]]; then
  fail SETUP_GATEWAY_START "ephemeral port allocation failed"
  emit "SMOKE FAILED"
  exit 1
fi
if ! reason=$(run_helper env-files "$TMP" "$PORT"); then
  fail SETUP_GATEWAY_START "gateway environment setup failed (${reason:-invalid})"
  emit "SMOKE FAILED"
  exit 1
fi

LOG="$TMP/gateway.log"
touch "$LOG"
chmod 600 "$LOG"
(
  unset GATEWAY_MIGRATION_DATABASE_URL TEST_DATABASE_URL POSTGRES_PASSWORD POSTGRES_RUNTIME_PASSWORD POSTGRES_USER PGPASSWORD PGPASSFILE DATABASE_URL GATEWAY_DATABASE_URL AUTH_TOKEN_SIGNING_KEY AUTH_TOKEN_SIGNING_KEY_ID AUTH_TOKEN_PREVIOUS_VERIFY_KEYS AUTH_TOKEN_TTL_SECONDS AUTH_MOCK_IDENTITY_ENABLED GATEWAY_HTTP_ADDR GATEWAY_HTTP_RATE_LIMIT_RPS GATEWAY_HTTP_RATE_LIMIT_BURST GATEWAY_HTTP_MAX_BODY_BYTES GATEWAY_SHUTDOWN_TIMEOUT_SECONDS GATEWAY_CORS_ALLOWED_ORIGINS APP_ENV SERVICE_NAME VERSION LOG_LEVEL SMOKE_ADMIN_URL SMOKE_RUNTIME_URL SMOKE_TEMP_DB 2>/dev/null || true
  set -a
  . "$TMP/gateway-env.sh"
  set +a
  exec "$TMP/bin/gateway"
) >>"$LOG" 2>&1 &
GATEWAY_PID=$!

BASE="http://127.0.0.1:${PORT}"

do_curl() {
  local name="$1"
  shift
  local out="$TMP/bodies/${name}.json"
  local hdr="$TMP/headers/${name}.hdr"
  local max_time="${CURL_MAX_TIME:-10}"
  local status
  status=$(curl -sS --max-time "$max_time" -o "$out" -D "$hdr" -w '%{http_code}' "$@" 2>>"$TMP/curl.err" || true)
  case "$status" in
    [0-9][0-9][0-9]) HTTP_STATUS="$status" ;;
    *) HTTP_STATUS="000" ;;
  esac
  if [ ! -f "$out" ]; then
    : > "$out"
  fi
  if [ ! -f "$hdr" ]; then
    : > "$hdr"
  fi
  if [ "$HTTP_STATUS" -lt 200 ] || [ "$HTTP_STATUS" -ge 300 ]; then
    cp "$out" "$TMP/errors/${name}.json"
  fi
}

print_gateway_log_tail() {
  if [ ! -f "$LOG" ]; then
    return 0
  fi
  if reason=$(run_helper scan tolerant "$TMP/secrets.tsv" "$LOG"); then
    printf 'gateway-log tail (sanitized):\n'
    tail -n 25 "$LOG" | sed 's/^/  /'
  else
    printf 'gateway-log tail withheld: redaction scan failed (%s)\n' "${reason:-unknown}"
  fi
}

ready_ok=0
exited_early=0
attempt=0
ready_deadline=$((SECONDS + 30))
CURL_MAX_TIME=2
while [ "$attempt" -lt 150 ] && [ "$SECONDS" -lt "$ready_deadline" ]; do
  if pid_exited "$GATEWAY_PID"; then
    exited_early=1
    break
  fi
  do_curl poll-health "$BASE/health"
  h_status="$HTTP_STATUS"
  do_curl poll-ready "$BASE/ready"
  r_status="$HTTP_STATUS"
  if [ "$h_status" = "200" ] && [ "$r_status" = "200" ]; then
    ready_ok=1
    break
  fi
  sleep 0.1
  attempt=$((attempt + 1))
done
CURL_MAX_TIME=10

if [ "$ready_ok" -ne 1 ]; then
  print_gateway_log_tail
  if [ "$exited_early" -eq 1 ]; then
    fail SETUP_GATEWAY_START "gateway exited before becoming ready"
  else
    fail SETUP_GATEWAY_START "gateway readiness timeout"
  fi
  emit "SMOKE FAILED"
  exit 1
fi
pass SETUP_GATEWAY_START "gateway ready on 127.0.0.1:${PORT}"

# B1: health/readiness and identity token exchange.
do_curl b1-health "$BASE/health"
B1_HEALTH_STATUS="$HTTP_STATUS"
do_curl b1-ready "$BASE/ready"
B1_READY_STATUS="$HTTP_STATUS"
if reason=$(run_helper assert-probes "$B1_HEALTH_STATUS" "$TMP/bodies/b1-health.json" "$B1_READY_STATUS" "$TMP/bodies/b1-ready.json"); then
  pass B1_HEALTH_READY "$reason"
else
  fail B1_HEALTH_READY "${reason:-probe-check-failed}"
fi

do_curl token-user -X POST -H 'Content-Type: application/json' \
  --config "$TMP/curl/key-user.cfg" \
  --data-binary @"$TMP/payloads/token-user.json" \
  "$BASE/v1/auth/token"
if reason=$(run_helper token-exchange "$HTTP_STATUS" "$TMP/bodies/token-user.json" "$TMP/headers/token-user.hdr" "$TMP/secrets.tsv" "$TMP/curl/token-user.cfg" "im"); then
  pass B1_TOKEN_USER "$reason"
else
  fail B1_TOKEN_USER "${reason:-token-exchange-failed}"
fi

do_curl token-admin -X POST -H 'Content-Type: application/json' \
  --config "$TMP/curl/key-admin.cfg" \
  --data-binary @"$TMP/payloads/token-admin.json" \
  "$BASE/v1/auth/token"
if reason=$(run_helper token-exchange "$HTTP_STATUS" "$TMP/bodies/token-admin.json" "$TMP/headers/token-admin.hdr" "$TMP/secrets.tsv" "$TMP/curl/token-admin.cfg" "im,im_admin"); then
  pass B1_TOKEN_ADMIN "$reason"
else
  fail B1_TOKEN_ADMIN "${reason:-token-exchange-failed}"
fi

do_curl token-missing-key -X POST -H 'Content-Type: application/json' \
  --data-binary @"$TMP/payloads/token-user.json" \
  "$BASE/v1/auth/token"
if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/token-missing-key.json" "$TMP/headers/token-missing-key.hdr" 401 UNAUTHORIZED false 1); then
  pass B1_TOKEN_MISSING_KEY "$reason"
else
  fail B1_TOKEN_MISSING_KEY "${reason:-missing-key-check-failed}"
fi

do_curl token-unknown-issuer -X POST -H 'Content-Type: application/json' \
  --config "$TMP/curl/key-user.cfg" \
  --data-binary @"$TMP/payloads/token-unknown.json" \
  "$BASE/v1/auth/token"
if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/token-unknown-issuer.json" "$TMP/headers/token-unknown-issuer.hdr" 403 FORBIDDEN false 1); then
  pass B1_TOKEN_UNKNOWN_ISSUER "$reason"
else
  fail B1_TOKEN_UNKNOWN_ISSUER "${reason:-unknown-issuer-check-failed}"
fi

do_curl token-operator -X POST -H 'Content-Type: application/json' \
  --config "$TMP/curl/key-user.cfg" \
  --data-binary @"$TMP/payloads/token-operator.json" \
  "$BASE/v1/auth/token"
if reason=$(run_helper token-exchange "$HTTP_STATUS" "$TMP/bodies/token-operator.json" "$TMP/headers/token-operator.hdr" "$TMP/secrets.tsv" "$TMP/curl/token-operator.cfg" "im"); then
  pass B1_OPERATOR_TOKEN "$reason"
else
  fail B1_OPERATOR_TOKEN "${reason:-operator-token-failed}"
fi

# B3: policy read permissions and admin baseline.
do_curl policy-get-no-token "$BASE/v1/im/capability-policy"
if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/policy-get-no-token.json" "$TMP/headers/policy-get-no-token.hdr" 401 UNAUTHORIZED false 0); then
  pass B3_POLICY_GET_NO_TOKEN "$reason"
else
  fail B3_POLICY_GET_NO_TOKEN "${reason:-policy-no-token-check-failed}"
fi

do_curl policy-get-normal --config "$TMP/curl/token-user.cfg" "$BASE/v1/im/capability-policy"
if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/policy-get-normal.json" "$TMP/headers/policy-get-normal.hdr" 403 FORBIDDEN false 0); then
  pass B3_POLICY_GET_NORMAL_SCOPE "$reason"
else
  fail B3_POLICY_GET_NORMAL_SCOPE "${reason:-policy-normal-scope-check-failed}"
fi

do_curl policy-get-operator --config "$TMP/curl/token-operator.cfg" "$BASE/v1/im/capability-policy"
if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/policy-get-operator.json" "$TMP/headers/policy-get-operator.hdr" 403 FORBIDDEN false 0); then
  pass B3_POLICY_GET_OPERATOR_WITHOUT_ADMIN "$reason"
else
  fail B3_POLICY_GET_OPERATOR_WITHOUT_ADMIN "${reason:-policy-operator-scope-check-failed}"
fi

do_curl policy-get-admin --config "$TMP/curl/token-admin.cfg" "$BASE/v1/im/capability-policy"
if reason=$(run_helper assert-policy-baseline "$HTTP_STATUS" "$TMP/bodies/policy-get-admin.json" 0); then
  pass B3_POLICY_GET_ADMIN_BASELINE "$reason"
else
  fail B3_POLICY_GET_ADMIN_BASELINE "${reason:-policy-baseline-check-failed}"
fi

# B2: conversation, message send, idempotent replay, history.
CONV_ID=""
do_curl conversation-create -X POST -H 'Content-Type: application/json' \
  --config "$TMP/curl/token-user.cfg" \
  --data-binary @"$TMP/payloads/conversation-create.json" \
  "$BASE/v1/im/conversations"
if reason=$(run_helper assert-conversation "$HTTP_STATUS" "$TMP/bodies/conversation-create.json" "$TMP/conversation-id.txt"); then
  pass B2_CONVERSATION_CREATE "$reason"
  CONV_ID=$(cat "$TMP/conversation-id.txt")
else
  fail B2_CONVERSATION_CREATE "${reason:-conversation-create-failed}"
fi

MSG_ID=""
if [ -n "$CONV_ID" ]; then
  do_curl message-send -X POST -H 'Content-Type: application/json' \
    -H 'Idempotency-Key: smoke-send-1' \
    --config "$TMP/curl/token-user.cfg" \
    --data-binary @"$TMP/payloads/message-send.json" \
    "$BASE/v1/im/conversations/${CONV_ID}/messages"
  if reason=$(run_helper assert-message "$HTTP_STATUS" "$TMP/bodies/message-send.json" 201 1 "-" "$TMP/message-id.txt" "$TMP/fixtures.json" "message_content"); then
    pass B2_MESSAGE_SEND "$reason"
    MSG_ID=$(cat "$TMP/message-id.txt")
  else
    fail B2_MESSAGE_SEND "${reason:-message-send-failed}"
  fi
else
  fail B2_MESSAGE_SEND "conversation-unavailable"
fi

if [ -n "$CONV_ID" ] && [ -n "$MSG_ID" ]; then
  do_curl message-replay -X POST -H 'Content-Type: application/json' \
    -H 'Idempotency-Key: smoke-send-1' \
    --config "$TMP/curl/token-user.cfg" \
    --data-binary @"$TMP/payloads/message-send.json" \
    "$BASE/v1/im/conversations/${CONV_ID}/messages"
  if reason=$(run_helper assert-message "$HTTP_STATUS" "$TMP/bodies/message-replay.json" 200 1 "$TMP/message-id.txt" "-" "$TMP/fixtures.json" "message_content"); then
    pass B2_MESSAGE_REPLAY "$reason"
  else
    fail B2_MESSAGE_REPLAY "${reason:-message-replay-failed}"
  fi
else
  fail B2_MESSAGE_REPLAY "message-id-unavailable"
fi

if [ -n "$CONV_ID" ] && [ -n "$MSG_ID" ]; then
  do_curl history-single --config "$TMP/curl/token-user.cfg" \
    "$BASE/v1/im/conversations/${CONV_ID}/messages"
  if reason=$(run_helper assert-history "$HTTP_STATUS" "$TMP/bodies/history-single.json" 1 "$TMP/message-id.txt" "$TMP/fixtures.json"); then
    pass B2_HISTORY_SINGLE "$reason"
  else
    fail B2_HISTORY_SINGLE "${reason:-history-check-failed}"
  fi
else
  fail B2_HISTORY_SINGLE "message-id-unavailable"
fi

# B3: policy update, conflicts, validation, oversize.
if reason=$(run_helper build-update deny "$TMP/bodies/policy-get-admin.json" "$TMP/payloads/policy-update-deny.json"); then
  do_curl policy-put-deny -X PUT -H 'Content-Type: application/json' \
    --config "$TMP/curl/token-admin.cfg" \
    --data-binary @"$TMP/payloads/policy-update-deny.json" \
    "$BASE/v1/im/capability-policy"
  if reason=$(run_helper assert-policy-updated "$HTTP_STATUS" "$TMP/bodies/policy-put-deny.json" 1); then
    pass B3_POLICY_UPDATE "$reason"
  else
    fail B3_POLICY_UPDATE "${reason:-policy-update-check-failed}"
  fi
else
  fail B3_POLICY_UPDATE "baseline-${reason:-unavailable}"
fi

do_curl policy-get-after-update --config "$TMP/curl/token-admin.cfg" "$BASE/v1/im/capability-policy"
if reason=$(run_helper assert-policy-updated "$HTTP_STATUS" "$TMP/bodies/policy-get-after-update.json" 1); then
  pass B3_POLICY_GET_AFTER_UPDATE "$reason"
else
  fail B3_POLICY_GET_AFTER_UPDATE "${reason:-policy-after-update-check-failed}"
fi

if reason=$(run_helper build-update stale "$TMP/bodies/policy-get-admin.json" "$TMP/payloads/policy-update-stale.json"); then
  do_curl policy-put-stale -X PUT -H 'Content-Type: application/json' \
    --config "$TMP/curl/token-admin.cfg" \
    --data-binary @"$TMP/payloads/policy-update-stale.json" \
    "$BASE/v1/im/capability-policy"
  if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/policy-put-stale.json" "$TMP/headers/policy-put-stale.hdr" 409 CONFLICT false 0); then
    pass B3_POLICY_STALE_VERSION "$reason"
  else
    fail B3_POLICY_STALE_VERSION "${reason:-stale-version-check-failed}"
  fi
else
  fail B3_POLICY_STALE_VERSION "baseline-${reason:-unavailable}"
fi

if reason=$(run_helper build-update unchanged "$TMP/bodies/policy-get-after-update.json" "$TMP/payloads/policy-update-unchanged.json"); then
  do_curl policy-put-unchanged -X PUT -H 'Content-Type: application/json' \
    --config "$TMP/curl/token-admin.cfg" \
    --data-binary @"$TMP/payloads/policy-update-unchanged.json" \
    "$BASE/v1/im/capability-policy"
  if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/policy-put-unchanged.json" "$TMP/headers/policy-put-unchanged.hdr" 400 INVALID_REQUEST false 0); then
    pass B3_POLICY_UNCHANGED "$reason"
  else
    fail B3_POLICY_UNCHANGED "${reason:-unchanged-policy-check-failed}"
  fi
else
  fail B3_POLICY_UNCHANGED "current-${reason:-unavailable}"
fi

if reason=$(run_helper build-update unknown "$TMP/bodies/policy-get-after-update.json" "$TMP/payloads/policy-update-unknown.json"); then
  do_curl policy-put-unknown -X PUT -H 'Content-Type: application/json' \
    --config "$TMP/curl/token-admin.cfg" \
    --data-binary @"$TMP/payloads/policy-update-unknown.json" \
    "$BASE/v1/im/capability-policy"
  if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/policy-put-unknown.json" "$TMP/headers/policy-put-unknown.hdr" 400 INVALID_REQUEST false 0); then
    pass B3_POLICY_UNKNOWN_FIELD "$reason"
  else
    fail B3_POLICY_UNKNOWN_FIELD "${reason:-unknown-field-check-failed}"
  fi
else
  fail B3_POLICY_UNKNOWN_FIELD "current-${reason:-unavailable}"
fi

if reason=$(run_helper build-update oversize "$TMP/bodies/policy-get-after-update.json" "$TMP/payloads/policy-update-oversize.json"); then
  do_curl policy-put-oversize -X PUT -H 'Content-Type: application/json' \
    --config "$TMP/curl/token-admin.cfg" \
    --data-binary @"$TMP/payloads/policy-update-oversize.json" \
    "$BASE/v1/im/capability-policy"
  if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/policy-put-oversize.json" "$TMP/headers/policy-put-oversize.hdr" 413 PAYLOAD_TOO_LARGE false 0); then
    pass B3_POLICY_OVERSIZE "$reason"
  else
    fail B3_POLICY_OVERSIZE "${reason:-oversize-policy-check-failed}"
  fi
else
  fail B3_POLICY_OVERSIZE "current-${reason:-unavailable}"
fi

# B3: denied send leaves no message, idempotency, or sequence residue.
if [ -n "$CONV_ID" ]; then
  do_curl message-denied -X POST -H 'Content-Type: application/json' \
    -H 'Idempotency-Key: smoke-denied-1' \
    --config "$TMP/curl/token-user.cfg" \
    --data-binary @"$TMP/payloads/message-denied.json" \
    "$BASE/v1/im/conversations/${CONV_ID}/messages"
  if reason=$(run_helper assert-error "$HTTP_STATUS" "$TMP/bodies/message-denied.json" "$TMP/headers/message-denied.hdr" 403 FORBIDDEN false 0); then
    pass B3_SEND_DENIED "$reason"
  else
    fail B3_SEND_DENIED "${reason:-denied-send-check-failed}"
  fi
else
  fail B3_SEND_DENIED "conversation-unavailable"
fi

if [ -n "$CONV_ID" ] && [ -n "$MSG_ID" ]; then
  do_curl history-after-deny --config "$TMP/curl/token-user.cfg" \
    "$BASE/v1/im/conversations/${CONV_ID}/messages"
  if reason=$(run_helper assert-history "$HTTP_STATUS" "$TMP/bodies/history-after-deny.json" 1 "$TMP/message-id.txt" "$TMP/fixtures.json"); then
    pass B3_HISTORY_AFTER_DENY "$reason"
  else
    fail B3_HISTORY_AFTER_DENY "${reason:-history-after-deny-check-failed}"
  fi
else
  fail B3_HISTORY_AFTER_DENY "message-id-unavailable"
fi

# DB residue, policy versions, and audit assertions on the temporary database.
if out=$(psql_admin "SELECT count(*)::text || '|' || COALESCE(max(id::text), '') FROM messages"); then
  if [ "$out" = "1|$MSG_ID" ]; then
    pass DB_RESIDUE_MESSAGES "rows=1"
  else
    fail DB_RESIDUE_MESSAGES "message-rows-mismatch"
  fi
else
  fail DB_RESIDUE_MESSAGES "query-failed"
fi

if out=$(psql_admin "SELECT count(*)::text || '|' || COALESCE(max(message_id::text), '') FROM message_idempotency"); then
  if [ "$out" = "1|$MSG_ID" ]; then
    pass DB_RESIDUE_IDEMPOTENCY "rows=1"
  else
    fail DB_RESIDUE_IDEMPOTENCY "idempotency-rows-mismatch"
  fi
else
  fail DB_RESIDUE_IDEMPOTENCY "query-failed"
fi

if out=$(psql_admin "SELECT count(*)::text || '|' || COALESCE(max(last_seq)::text, '-1') FROM conversation_sequences"); then
  if [ "$out" = "1|1" ]; then
    pass DB_RESIDUE_SEQUENCE "rows=1 last_seq=1"
  else
    fail DB_RESIDUE_SEQUENCE "sequence-mismatch"
  fi
else
  fail DB_RESIDUE_SEQUENCE "query-failed"
fi

if out=$(psql_admin "SELECT COALESCE(string_agg(version::text, ',' ORDER BY version), '') || '|' || count(*)::text || '|' || count(*) FILTER (WHERE octet_length(snapshot_hash) = 32)::text FROM im_capability_policy_versions"); then
  if [ "$out" = "0,1|2|2" ]; then
    pass DB_POLICY_VERSIONS "versions=0,1 hashes=2"
  else
    fail DB_POLICY_VERSIONS "policy-versions-mismatch"
  fi
else
  fail DB_POLICY_VERSIONS "query-failed"
fi

if out=$(psql_admin "SELECT count(*)::text || '|' || COALESCE(max(current_version)::text, '-1') FROM im_capability_policy_heads"); then
  if [ "$out" = "1|1" ]; then
    pass DB_POLICY_HEAD "rows=1 current_version=1"
  else
    fail DB_POLICY_HEAD "policy-head-mismatch"
  fi
else
  fail DB_POLICY_HEAD "query-failed"
fi

audit_sql="SELECT jsonb_build_object('count', (SELECT count(*) FROM audit_events), 'event_type', COALESCE((SELECT max(event_type) FROM audit_events), ''), 'resource_type', COALESCE((SELECT max(resource_type) FROM audit_events), ''), 'resource_matches_app', COALESCE((SELECT bool_and(resource_id = app_id) FROM audit_events), false), 'actor_present', COALESCE((SELECT bool_and(actor_principal_id IS NOT NULL) FROM audit_events), false), 'actor_type', COALESCE((SELECT max(actor_principal_type) FROM audit_events), ''), 'request_id_present', COALESCE((SELECT bool_and(request_id IS NOT NULL AND char_length(request_id) > 0) FROM audit_events), false), 'metadata', COALESCE((SELECT max(metadata::text) FROM audit_events), '{}'))::text"
if out=$(psql_admin "$audit_sql"); then
  printf '%s\n' "$out" > "$TMP/bodies/audit-query.json"
  chmod 600 "$TMP/bodies/audit-query.json"
  if reason=$(run_helper assert-audit "$TMP/bodies/audit-query.json" "$TMP/fixtures.json" "$TMP/secrets.tsv"); then
    pass DB_AUDIT "$reason"
  else
    fail DB_AUDIT "${reason:-audit-check-failed}"
  fi
else
  fail DB_AUDIT "query-failed"
fi

# Lifecycle: real SIGTERM shutdown, log marker, and port release.
if [ -n "$GATEWAY_PID" ]; then
  gw_pid="$GATEWAY_PID"
  kill -TERM "$gw_pid" 2>/dev/null || true
  if wait_pid_exit "$gw_pid" 150; then
    if wait "$gw_pid"; then
      exit_code=0
    else
      exit_code=$?
    fi
    GATEWAY_PID=""
    if [ "$exit_code" -eq 0 ]; then
      pass LIFECYCLE_SIGTERM "SIGTERM exit_code=0"
    else
      fail LIFECYCLE_SIGTERM "SIGTERM exit_code=${exit_code}"
    fi
  else
    fail LIFECYCLE_SIGTERM "SIGTERM shutdown timeout"
    stop_gateway_quiet
  fi
else
  fail LIFECYCLE_SIGTERM "gateway process not running"
fi

if grep -Eq 'msg="?server_stopped"?' "$LOG"; then
  pass LIFECYCLE_SERVER_STOPPED "server_stopped logged"
else
  fail LIFECYCLE_SERVER_STOPPED "server_stopped log missing"
fi

if reason=$(run_helper port-closed "$PORT"); then
  pass LIFECYCLE_PORT_RELEASED "$reason"
else
  fail LIFECYCLE_PORT_RELEASED "${reason:-port-check-failed}"
fi

# Security: scan the complete gateway log, captured error bodies, and summary.
SEC_LOG_OK=0
if reason=$(run_helper scan strict "$TMP/secrets.tsv" "$LOG"); then
  pass SEC_LOG_REDACTION "$reason"
  SEC_LOG_OK=1
else
  fail SEC_LOG_REDACTION "${reason:-log-scan-failed}"
fi
if reason=$(run_helper scan strict "$TMP/secrets.tsv" "$TMP/errors" "$TMP/check-results.txt"); then
  pass SEC_ERROR_RESPONSES_REDACTED "$reason"
  if [ "$SEC_LOG_OK" -eq 1 ]; then
    SEC_SCAN_OK=1
  fi
else
  fail SEC_ERROR_RESPONSES_REDACTED "${reason:-error-scan-failed}"
fi

# Cleanup: drop the temporary database and confirm it is gone, then finalize.
if drop_temp_db && temp_db_absent; then
  DB_CREATED=0
  DB_CREATE_ATTEMPTED=0
  pass CLEANUP_DB_DROPPED "temporary database removed"
else
  DB_CLEANUP_REPORTED=1
  fail CLEANUP_DB_DROPPED "temporary database removal failed"
fi

finalize_tmp
if [ "$FAILED" -gt 0 ]; then
  emit "SMOKE FAILED"
  exit 1
fi
emit "SMOKE PASSED"
exit 0
