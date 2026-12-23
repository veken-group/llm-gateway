#!/usr/bin/env python3
"""llm-gateway end-to-end smoke test (Python 3 standard library only).

Runs against a `docker compose up -d --wait` stack and verifies the full
control-plane + Bifrost data-plane loop:

  1. Health probes (/healthz, /readyz, Bifrost /health)
  2. Admin login + /auth/me
  3. Idempotent mock-openai provider + model-a/b/c/d setup
  4. Model package pkg-rd = [model-a, model-b]
  5. Team team-rd bound to pkg-rd
  6. Users zhangsan / lisi with one-time plaintext virtual keys
  7. Data-plane allow/deny checks (403 for model-c)
  8. Per-key extra model (model-c added only to zhangsan)
  9. Package mutation [model-a, model-d]: inherited union vs extra models
 10. Long-system-prompt cached tokens, SSE streaming, usage overview/breakdown,
     lightweight audit logs, detail expansion, and NDJSON export.

Exit code 0 on success; non-zero with a diagnostic message on failure.
"""

from __future__ import annotations

import json
import os
import sys
import time
import traceback
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent


def _load_dotenv():
    env_file = REPO_ROOT / ".env"
    if not env_file.is_file():
        return
    try:
        lines = env_file.read_text(encoding="utf-8").splitlines()
    except OSError:
        return
    for raw in lines:
        line = raw.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        if line.startswith("export "):
            line = line[len("export "):].strip()
        key, value = line.split("=", 1)
        key = key.strip()
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in ("'", '"'):
            value = value[1:-1]
        if key:
            os.environ.setdefault(key, value)


_load_dotenv()

def _env(name, default=None):
    """Read LLM_GATEWAY_<name>, falling back to legacy CLOSEAI_<name>."""
    for prefix in ("LLM_GATEWAY_", "CLOSEAI_"):
        value = os.environ.get(prefix + name)
        if value:
            return value
    return default


WEB_PORT = _env("WEB_PORT", "18080")
GATEWAY_PORT = _env("GATEWAY_PORT", "18081")
API_BASE = (_env("BASE_URL") or f"http://127.0.0.1:{WEB_PORT}").rstrip("/")
GATEWAY_BASE = (
    _env("GATEWAY_URL") or f"http://127.0.0.1:{GATEWAY_PORT}"
).rstrip("/")
ADMIN_USERNAME = _env("ADMIN_USERNAME", "admin")
ADMIN_PASSWORD = _env("ADMIN_PASSWORD", "")

HEALTH_TIMEOUT = float(os.environ.get("E2E_HEALTH_TIMEOUT", "60"))
SYNC_TIMEOUT = float(os.environ.get("E2E_SYNC_TIMEOUT", "90"))
HTTP_TIMEOUT = float(os.environ.get("E2E_HTTP_TIMEOUT", "60"))

_OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))

SUCCESS_COUNTS = {"zhangsan-key": 0, "lisi-key": 0}

FORBIDDEN_LOG_SUMMARY_FIELDS = {
    "messages",
    "systemBlocks",
    "responseMessage",
    "tools",
    "toolsJson",
    "rawRequest",
    "rawResponse",
    "raw_request",
    "raw_response",
    "inputHistory",
    "input_history",
    "outputMessage",
    "output_message",
    "responsesInputHistory",
    "responses_output",
    "tokenUsage",
    "errorDetails",
}


class SmokeFailure(Exception):
    pass


def fail(message):
    raise SmokeFailure(message)


def step(title):
    print(f"[E2E] === {title} ===", flush=True)


def info(message):
    print(f"[E2E]     {message}", flush=True)


def join_url(base, path):
    return base.rstrip("/") + "/" + path.lstrip("/")


def parse_json(text, context):
    try:
        return json.loads(text)
    except Exception as exc:
        fail(f"{context}: invalid JSON ({exc}): {text[:500]!r}")


def http_call(method, url, headers=None, json_body=None, timeout=HTTP_TIMEOUT):
    hdrs = dict(headers or {})
    data = None
    if json_body is not None:
        data = json.dumps(json_body, ensure_ascii=False).encode("utf-8")
        hdrs.setdefault("Content-Type", "application/json")
    request = urllib.request.Request(url, data=data, headers=hdrs, method=method.upper())
    try:
        with _OPENER.open(request, timeout=timeout) as response:
            body = response.read().decode("utf-8", errors="replace")
            return response.status, body, dict(response.headers)
    except urllib.error.HTTPError as exc:
        body = exc.read().decode("utf-8", errors="replace")
        return exc.code, body, dict(exc.headers or {})
    except urllib.error.URLError as exc:
        fail(f"{method} {url} failed: {exc}")
    except OSError as exc:
        fail(f"{method} {url} failed: {exc}")


def api_request(method, path, token=None, json_body=None, query=None, timeout=HTTP_TIMEOUT):
    url = join_url(API_BASE, path)
    if query:
        cleaned = {k: v for k, v in query.items() if v is not None}
        if cleaned:
            url += "?" + urllib.parse.urlencode(cleaned)
    headers = {}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    status, body, resp_headers = http_call(
        method, url, headers=headers, json_body=json_body, timeout=timeout
    )
    return status, body, resp_headers


def api_data(method, path, token=None, json_body=None, query=None, timeout=HTTP_TIMEOUT):
    status, body, _ = api_request(method, path, token, json_body, query, timeout)
    if status not in (200, 201):
        fail(f"{method} {path} -> HTTP {status}: {body[:600]}")
    payload = parse_json(body, f"{method} {path}")
    if not isinstance(payload, dict) or payload.get("success") is not True:
        fail(f"{method} {path} -> unexpected envelope: {body[:600]}")
    return payload.get("data")


def wait_for(description, fn, timeout, interval=0.5):
    deadline = time.time() + timeout
    last_error = None
    while time.time() < deadline:
        try:
            result = fn()
            if result:
                return result
        except Exception as exc:  # polling retries transient failures
            last_error = exc
        time.sleep(interval)
    suffix = f" (last error: {last_error})" if last_error is not None else ""
    fail(f"Timed out after {timeout:.0f}s waiting for {description}{suffix}")


# ---------------------------------------------------------------------------
# 1. Health probes
# ---------------------------------------------------------------------------

def check_health():
    step("1. Health probes")

    def probe_healthz():
        status, body, _ = http_call("GET", join_url(API_BASE, "/healthz"), timeout=5)
        if status != 200:
            raise SmokeFailure(f"GET /healthz -> HTTP {status}: {body[:200]}")
        payload = parse_json(body, "GET /healthz")
        if payload.get("status") != "ok":
            raise SmokeFailure(f"GET /healthz unexpected body: {body[:200]}")
        return True

    wait_for("Portal /healthz -> backend healthy", probe_healthz, HEALTH_TIMEOUT, 1.0)
    info("GET /healthz -> 200 status=ok")

    def probe_readyz():
        status, body, _ = http_call("GET", join_url(API_BASE, "/readyz"), timeout=5)
        if status != 200:
            raise SmokeFailure(f"GET /readyz -> HTTP {status}: {body[:200]}")
        payload = parse_json(body, "GET /readyz")
        if payload.get("status") != "ready" or payload.get("db") != "ok":
            raise SmokeFailure(f"GET /readyz not ready: {body[:300]}")
        if payload.get("bifrostLogsDb") != "ok":
            raise SmokeFailure(f"GET /readyz bifrostLogsDb not ok: {body[:300]}")
        return True

    wait_for("Portal /readyz (llm_gateway + bifrost DBs)", probe_readyz, HEALTH_TIMEOUT, 1.0)
    info("GET /readyz -> 200 db=ok bifrostLogsDb=ok")

    def probe_bifrost_health():
        status, body, _ = http_call("GET", join_url(GATEWAY_BASE, "/health"), timeout=5)
        if status != 200:
            raise SmokeFailure(f"Bifrost GET /health -> HTTP {status}: {body[:200]}")
        payload = parse_json(body, "Bifrost GET /health")
        if payload.get("status") != "ok":
            raise SmokeFailure(f"Bifrost GET /health unexpected body: {body[:200]}")
        return True

    wait_for("Bifrost /health", probe_bifrost_health, HEALTH_TIMEOUT, 1.0)
    info("Bifrost GET /health -> 200 status=ok")


# ---------------------------------------------------------------------------
# 2. Admin auth
# ---------------------------------------------------------------------------

def check_auth():
    step("2. Admin authentication")
    if not ADMIN_PASSWORD:
        fail("LLM_GATEWAY_ADMIN_PASSWORD (or legacy CLOSEAI_ADMIN_PASSWORD) is not set (provide .env or export it before running)")
    data = api_data(
        "POST",
        "/api/v1/auth/login",
        json_body={"username": ADMIN_USERNAME, "password": ADMIN_PASSWORD},
    )
    if not isinstance(data, dict):
        fail(f"login returned unexpected data: {data!r}")
    token = data.get("accessToken")
    if not token or not isinstance(token, str):
        fail(f"login response missing accessToken: {data!r}")
    if not data.get("refreshToken"):
        fail("login response missing refreshToken")
    user = data.get("user") or {}
    if user.get("username") != ADMIN_USERNAME:
        fail(f"login user mismatch: {user!r}")
    info(f"POST /api/v1/auth/login -> token issued for {ADMIN_USERNAME}")

    me = api_data("GET", "/api/v1/auth/me", token=token)
    if not isinstance(me, dict) or me.get("username") != ADMIN_USERNAME:
        fail(f"GET /api/v1/auth/me mismatch: {me!r}")
    info(f"GET /api/v1/auth/me -> id={me.get('id')} username={me.get('username')}")
    return token


# ---------------------------------------------------------------------------
# 3-6. Control-plane resources
# ---------------------------------------------------------------------------

def ensure_provider(token):
    step("3. Provider & model catalog (idempotent)")
    providers = api_data("GET", "/api/v1/providers", token=token)
    items = providers.get("items") if isinstance(providers, dict) else providers
    if not isinstance(items, list):
        fail(f"GET /api/v1/providers unexpected data: {providers!r}")
    payload = {
        "name": "mock-openai",
        "displayName": "Mock OpenAI (E2E)",
        "providerType": "custom",
        "baseProviderType": "openai",
        "baseUrl": "http://mock-llm:18091",
        "apiKey": "sk-mock-openai-upstream-key",
        "allowPrivateNetwork": True,
        "isActive": True,
    }
    existing = next((p for p in items if isinstance(p, dict) and p.get("name") == "mock-openai"), None)
    if existing is None:
        created = api_data("POST", "/api/v1/providers", token=token, json_body=payload)
        provider = (created or {}).get("provider") or created
        info(f"Created provider mock-openai id={provider.get('id')}")
    else:
        provider = existing
        update = {k: v for k, v in payload.items() if k != "name"}
        updated = api_data(
            "PUT", f"/api/v1/providers/{existing['id']}", token=token, json_body=update
        )
        provider = (updated or {}).get("provider") or provider
        info(f"Reused provider mock-openai id={provider.get('id')}")
    provider_id = provider.get("id")
    if provider_id is None:
        fail(f"provider id missing: {provider!r}")
    api_data("POST", f"/api/v1/providers/{provider_id}/sync", token=token, json_body={})

    models_data = api_data("GET", "/api/v1/models", token=token, query={"providerId": provider_id})
    model_items = models_data.get("items") if isinstance(models_data, dict) else models_data
    if not isinstance(model_items, list):
        fail(f"GET /api/v1/models unexpected data: {models_data!r}")
    existing_models = {
        m.get("modelKey"): m for m in model_items if isinstance(m, dict) and m.get("modelKey")
    }

    model_ids = {}
    for model_key in ("model-a", "model-b", "model-c", "model-d"):
        create_payload = {
            "providerId": provider_id,
            "modelKey": model_key,
            "displayName": f"Mock {model_key}",
            "upstreamModel": model_key,
            "contextWindow": 128000,
            "inputPricePer1m": 1.0,
            "cachedPricePer1m": 0.1,
            "outputPricePer1m": 2.0,
            "isActive": True,
        }
        current = existing_models.get(model_key)
        if current is None:
            created_model = api_data("POST", "/api/v1/models", token=token, json_body=create_payload)
            model_ids[model_key] = created_model["id"]
            info(f"Created model {model_key} id={created_model['id']}")
        else:
            update_payload = {
                k: v for k, v in create_payload.items() if k not in ("providerId", "modelKey")
            }
            updated_model = api_data(
                "PUT", f"/api/v1/models/{current['id']}", token=token, json_body=update_payload
            )
            model_ids[model_key] = (updated_model or current).get("id", current.get("id"))
            info(f"Reused model {model_key} id={model_ids[model_key]}")
    return provider_id, model_ids


def ensure_package(token, model_ids):
    step("4. Model package pkg-rd = [model-a, model-b]")
    packages = api_data("GET", "/api/v1/packages", token=token)
    items = packages.get("items") if isinstance(packages, dict) else packages
    if not isinstance(items, list):
        fail(f"GET /api/v1/packages unexpected data: {packages!r}")
    existing = next((p for p in items if isinstance(p, dict) and p.get("code") == "pkg-rd"), None)
    wanted_ids = [model_ids["model-a"], model_ids["model-b"]]
    if existing is None:
        pkg = api_data(
            "POST",
            "/api/v1/packages",
            token=token,
            json_body={
                "code": "pkg-rd",
                "name": "R&D Package",
                "description": "E2E verification package",
                "modelIds": wanted_ids,
                "isActive": True,
            },
        )
        package_id = pkg["id"]
        info(f"Created package pkg-rd id={package_id}")
    else:
        package_id = existing["id"]
        updated = api_data(
            "PUT",
            f"/api/v1/packages/{package_id}/models",
            token=token,
            json_body={"modelIds": wanted_ids},
        )
        pkg = (updated or {}).get("package") or existing
        info(f"Reused package pkg-rd id={package_id} and reset models=[model-a, model-b]")
    model_keys = set()
    if isinstance(pkg, dict) and isinstance(pkg.get("models"), list):
        model_keys = {m.get("modelKey") for m in pkg["models"] if isinstance(m, dict)}
        if model_keys and model_keys != {"model-a", "model-b"}:
            fail(f"pkg-rd models mismatch after setup: {sorted(model_keys)}")
    return package_id


def ensure_team(token, package_id):
    step("5. Team team-rd bound to pkg-rd")
    teams = api_data("GET", "/api/v1/teams", token=token)
    items = teams.get("items") if isinstance(teams, dict) else teams
    if not isinstance(items, list):
        fail(f"GET /api/v1/teams unexpected data: {teams!r}")
    existing = next(
        (
            t
            for t in items
            if isinstance(t, dict) and (t.get("code") == "team-rd" or t.get("name") == "team-rd")
        ),
        None,
    )
    if existing is None:
        created = api_data(
            "POST",
            "/api/v1/teams",
            token=token,
            json_body={
                "code": "team-rd",
                "name": "team-rd",
                "description": "R&D team (E2E)",
                "packageIds": [package_id],
                "isActive": True,
            },
        )
        team = (created or {}).get("team") or created
        team_id = team["id"]
        info(f"Created team team-rd id={team_id}")
    else:
        team_id = existing["id"]
        api_data(
            "PUT",
            f"/api/v1/teams/{team_id}",
            token=token,
            json_body={"name": "team-rd", "description": "R&D team (E2E)", "isActive": True},
        )
        updated = api_data(
            "PUT",
            f"/api/v1/teams/{team_id}/packages",
            token=token,
            json_body={"packageIds": [package_id]},
        )
        team = (updated or {}).get("team") or existing
        info(f"Reused team team-rd id={team_id} and bound pkg-rd")
    if team.get("id") is None:
        fail(f"team id missing: {team!r}")
    return team_id


def ensure_user(token, username, display_name, email, team_id):
    users = api_data("GET", "/api/v1/users", token=token)
    items = users.get("items") if isinstance(users, dict) else users
    if not isinstance(items, list):
        fail(f"GET /api/v1/users unexpected data: {users!r}")
    existing = next((u for u in items if isinstance(u, dict) and u.get("username") == username), None)
    if existing is None:
        created = api_data(
            "POST",
            "/api/v1/users",
            token=token,
            json_body={
                "username": username,
                "displayName": display_name,
                "email": email,
                "teamId": team_id,
                "isActive": True,
            },
        )
        user_id = created["id"]
        info(f"Created user {username} id={user_id}")
    else:
        updated = api_data(
            "PUT",
            f"/api/v1/users/{existing['id']}",
            token=token,
            json_body={
                "displayName": display_name,
                "email": email,
                "teamId": team_id,
                "isActive": True,
            },
        )
        user_id = (updated or existing).get("id", existing["id"])
        info(f"Reused user {username} id={user_id}")
    return user_id


def ensure_key(token, alias, user_id, team_id, description):
    keys_data = api_data("GET", "/api/v1/keys", token=token)
    items = keys_data.get("items") if isinstance(keys_data, dict) else keys_data
    if not isinstance(items, list):
        fail(f"GET /api/v1/keys unexpected data: {keys_data!r}")
    existing = next((k for k in items if isinstance(k, dict) and k.get("alias") == alias), None)
    if existing is None:
        created = api_data(
            "POST",
            "/api/v1/keys",
            token=token,
            json_body={
                "userId": user_id,
                "teamId": team_id,
                "alias": alias,
                "description": description,
                "extraModelIds": [],
            },
        )
        key_obj = (created or {}).get("key") or {}
        key_id = key_obj.get("id")
        plaintext = (created or {}).get("plaintextKey")
        info(f"Created virtual key {alias} id={key_id}")
    else:
        key_id = existing["id"]
        api_data(
            "PUT",
            f"/api/v1/keys/{key_id}",
            token=token,
            json_body={
                "alias": alias,
                "description": description,
                "teamId": team_id,
                "isActive": True,
            },
        )
        api_data(
            "PUT",
            f"/api/v1/keys/{key_id}/extra-models",
            token=token,
            json_body={"modelIds": []},
        )
        rotated = api_data("POST", f"/api/v1/keys/{key_id}/rotate", token=token)
        plaintext = (rotated or {}).get("plaintextKey")
        info(f"Reused virtual key {alias} id={key_id} and rotated to obtain plaintext")

    if key_id is None:
        fail(f"virtual key id missing for {alias}")
    if not isinstance(plaintext, str) or not plaintext.startswith("sk-bf-") or len(plaintext) < 16:
        fail(f"{alias}: creation/rotate did not return a valid one-time plaintextKey: {plaintext!r}")

    dto = api_data("GET", f"/api/v1/keys/{key_id}", token=token)
    dto_text = json.dumps(dto, ensure_ascii=False)
    if "plaintextKey" in dto_text or plaintext in dto_text:
        fail(f"{alias}: GET /api/v1/keys/{key_id} leaked plaintext key material")
    if not dto.get("keyPrefix") or dto.get("keyPrefix") == plaintext:
        fail(f"{alias}: keyPrefix missing or equals plaintext: {dto!r}")
    info(f"GET /api/v1/keys/{key_id} verified masked prefix={dto.get('keyPrefix')}")
    return key_id, plaintext


# ---------------------------------------------------------------------------
# Data plane helpers
# ---------------------------------------------------------------------------

def expect_chat_status(vk, full_model, expected, timeout, description):
    """Poll the Bifrost data plane until the expected allow/deny status settles."""
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        status, body, _ = http_call(
            "POST",
            join_url(GATEWAY_BASE, "/v1/chat/completions"),
            headers={"Authorization": f"Bearer {vk}"},
            json_body={
                "model": full_model,
                "messages": [{"role": "user", "content": "permission check"}],
                "stream": False,
            },
            timeout=30,
        )
        last = (status, body[:300])
        if status == expected:
            if expected == 200:
                obj = parse_json(body, f"{description} chat completion")
                if isinstance(obj, dict) and obj.get("choices"):
                    return obj
            else:
                return body
        time.sleep(0.5)
    fail(
        f"{description}: expected HTTP {expected} for {full_model}, "
        f"last response was HTTP {last[0] if last else 'none'}: {last[1] if last else ''}"
    )


def call_allowed(alias, vk, full_model, description):
    result = expect_chat_status(vk, full_model, 200, SYNC_TIMEOUT, description)
    SUCCESS_COUNTS[alias] += 1
    info(f"{alias} -> {full_model}: HTTP 200")
    return result


def call_blocked(vk, full_model, description):
    expect_chat_status(vk, full_model, 403, SYNC_TIMEOUT, description)
    info(f"{description} -> {full_model}: HTTP 403 (blocked as expected)")


def sse_chat(url, vk, payload):
    data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    request = urllib.request.Request(
        url,
        data=data,
        headers={
            "Authorization": f"Bearer {vk}",
            "Content-Type": "application/json",
            "Accept": "text/event-stream",
        },
        method="POST",
    )
    try:
        response = _OPENER.open(request, timeout=HTTP_TIMEOUT)
    except urllib.error.HTTPError as exc:
        fail(f"SSE POST {url} -> HTTP {exc.code}: {exc.read().decode('utf-8', 'replace')[:500]}")
    except urllib.error.URLError as exc:
        fail(f"SSE POST {url} failed: {exc}")

    saw_done = False
    usage = None
    content_parts = []
    chunk_count = 0
    try:
        while True:
            raw_line = response.readline()
            if not raw_line:
                break
            line = raw_line.decode("utf-8", errors="replace").rstrip("\r\n")
            if not line or line.startswith(":"):
                continue
            if not line.startswith("data:"):
                continue
            payload_text = line[len("data:"):].strip()
            if payload_text == "[DONE]":
                saw_done = True
                break
            try:
                obj = json.loads(payload_text)
            except Exception as exc:
                fail(f"SSE returned invalid JSON chunk ({exc}): {payload_text[:300]!r}")
            chunk_count += 1
            if isinstance(obj, dict):
                if obj.get("usage"):
                    usage = obj["usage"]
                for choice in obj.get("choices") or []:
                    if not isinstance(choice, dict):
                        continue
                    delta = choice.get("delta") or {}
                    if isinstance(delta, dict) and isinstance(delta.get("content"), str):
                        content_parts.append(delta["content"])
    finally:
        response.close()
    return {
        "done": saw_done,
        "usage": usage,
        "content": "".join(content_parts),
        "chunks": chunk_count,
    }


# ---------------------------------------------------------------------------
# 7-10. Data-plane behavior + observability
# ---------------------------------------------------------------------------

def check_initial_permissions(zhang_vk, lisi_vk):
    step("7. Data-plane permissions before extra models")
    for model_key in ("model-a", "model-b"):
        call_allowed("zhangsan-key", zhang_vk, f"mock-openai/{model_key}", "zhangsan")
        call_allowed("lisi-key", lisi_vk, f"mock-openai/{model_key}", "lisi")
    call_blocked(zhang_vk, "mock-openai/model-c", "zhangsan")
    call_blocked(lisi_vk, "mock-openai/model-c", "lisi")


def add_extra_model(token, zhang_key_id, model_c_id, zhangsan_vk, lisi_vk):
    step("8. Add per-key extra model model-c to zhangsan-key only")
    result = api_data(
        "POST",
        f"/api/v1/keys/{zhang_key_id}/extra-models/{model_c_id}",
        token=token,
    )
    key_obj = (result or {}).get("key") or {}
    extra_models = key_obj.get("extraModels") if isinstance(key_obj, dict) else None
    if isinstance(extra_models, list):
        extra_keys = {m.get("modelKey") for m in extra_models if isinstance(m, dict)}
        if "model-c" not in extra_keys:
            fail(f"extraModels did not include model-c: {extra_models!r}")
    info("zhangsan-key extraModels now include model-c")

    for model_key in ("model-a", "model-b", "model-c"):
        call_allowed(
            "zhangsan-key", zhangsan_vk, f"mock-openai/{model_key}", "zhangsan"
        )
    call_blocked(lisi_vk, "mock-openai/model-c", "lisi")


def update_package_and_verify(token, package_id, model_ids, zhangsan_vk, lisi_vk):
    step("9. Mutate pkg-rd to [model-a, model-d] and verify permission union")
    result = api_data(
        "PUT",
        f"/api/v1/packages/{package_id}/models",
        token=token,
        json_body={"modelIds": [model_ids["model-a"], model_ids["model-d"]]},
    )
    pkg = (result or {}).get("package") if isinstance(result, dict) else None
    if isinstance(pkg, dict) and isinstance(pkg.get("models"), list):
        keys = {m.get("modelKey") for m in pkg["models"] if isinstance(m, dict)}
        if "model-d" not in keys or "model-b" in keys:
            fail(f"pkg-rd update not reflected: {sorted(keys)}")
    info("PUT /api/v1/packages/{id}/models -> [model-a, model-d]")

    call_allowed("lisi-key", lisi_vk, "mock-openai/model-a", "lisi")
    call_allowed("lisi-key", lisi_vk, "mock-openai/model-d", "lisi")
    call_blocked(lisi_vk, "mock-openai/model-b", "lisi")
    call_blocked(lisi_vk, "mock-openai/model-c", "lisi")

    call_allowed("zhangsan-key", zhangsan_vk, "mock-openai/model-a", "zhangsan")
    call_allowed("zhangsan-key", zhangsan_vk, "mock-openai/model-d", "zhangsan")
    # Personal extra model must survive the package mutation.
    call_allowed("zhangsan-key", zhangsan_vk, "mock-openai/model-c", "zhangsan")
    call_blocked(zhangsan_vk, "mock-openai/model-b", "zhangsan")


def check_cached_streaming_and_observability(
    token, zhangsan_vk, lisi_vk, zhangsan_key_id, lisi_key_id, team_id
):
    step("10. Long system prompt, SSE streaming, usage, logs, and NDJSON export")

    long_system = (
        "You are the llm-gateway end-to-end verification assistant. "
        "Follow instructions carefully, preserve determinism, and keep answers concise. "
    ) * 60
    if len(long_system) < 1000:
        raise SmokeFailure("internal error: long system prompt too short")

    # Long system prompt -> high cached token ratio (non-streaming, direct Bifrost).
    messages = [
        {"role": "system", "content": long_system},
        {"role": "user", "content": "Summarize the guidance briefly."},
    ]
    status, body, _ = http_call(
        "POST",
        join_url(GATEWAY_BASE, "/v1/chat/completions"),
        headers={"Authorization": f"Bearer {zhangsan_vk}"},
        json_body={
            "model": "mock-openai/model-a",
            "messages": messages,
            "stream": False,
        },
    )
    if status != 200:
        fail(f"long-system chat completion -> HTTP {status}: {body[:500]}")
    completion = parse_json(body, "long-system chat completion")
    usage = completion.get("usage") or {}
    prompt_tokens = usage.get("prompt_tokens", 0)
    cached_tokens = (usage.get("prompt_tokens_details") or {}).get("cached_tokens", 0)
    completion_tokens = usage.get("completion_tokens", 0)
    if prompt_tokens <= 0 or cached_tokens <= 0 or completion_tokens <= 0:
        fail(
            "long-system completion returned unusable usage: "
            f"prompt_tokens={prompt_tokens} cached_tokens={cached_tokens} "
            f"completion_tokens={completion_tokens} usage={usage!r}"
        )
    SUCCESS_COUNTS["zhangsan-key"] += 1
    info(
        f"long-system non-stream 200: prompt={prompt_tokens} "
        f"cached={cached_tokens} completion={completion_tokens}"
    )

    # SSE streaming through the portal Nginx proxy + Bifrost + mock-llm.
    sse_payload = {
        "model": "mock-openai/model-d",
        "messages": [
            {"role": "system", "content": long_system},
            {"role": "user", "content": "Stream a short confirmation."},
        ],
        "stream": True,
        "stream_options": {"include_usage": True},
    }
    stream_result = sse_chat(
        join_url(API_BASE, "/v1/chat/completions"), lisi_vk, sse_payload
    )
    if not stream_result["done"]:
        fail(f"SSE stream did not terminate with [DONE]: {stream_result!r}")
    if not stream_result["content"]:
        fail(f"SSE stream returned no assistant content: {stream_result!r}")
    sse_usage = stream_result["usage"] or {}
    sse_prompt = sse_usage.get("prompt_tokens", 0)
    sse_cached = (sse_usage.get("prompt_tokens_details") or {}).get("cached_tokens", 0)
    sse_completion = sse_usage.get("completion_tokens", 0)
    if sse_prompt <= 0 or sse_cached <= 0 or sse_completion <= 0:
        fail(f"SSE final usage chunk missing token details: {sse_usage!r}")
    SUCCESS_COUNTS["lisi-key"] += 1
    info(
        f"SSE stream 200 via portal: chunks={stream_result['chunks']} "
        f"prompt={sse_prompt} cached={sse_cached} completion={sse_completion} done=true"
    )

    # Bifrost logs_store flushes asynchronously (batch_interval=500ms).
    time.sleep(2.0)

    def verify_usage_with_keys():
        overview = api_data("GET", "/api/v1/usage/overview", token=token)
        breakdown = api_data(
            "GET",
            "/api/v1/usage/breakdown",
            token=token,
            query={"groupBy": "key", "limit": 50},
        )
        summary = (overview or {}).get("summary") or {}
        items = (breakdown or {}).get("items") if isinstance(breakdown, dict) else breakdown
        if not isinstance(items, list) or not items:
            raise SmokeFailure(f"usage breakdown empty: {breakdown!r}")
        total_expected = sum(SUCCESS_COUNTS.values())
        if summary.get("totalRequests", 0) < total_expected:
            raise SmokeFailure(
                f"usage overview totalRequests={summary.get('totalRequests')} < expected >= {total_expected}; summary={summary!r}"
            )
        if summary.get("successRequests", 0) < total_expected:
            raise SmokeFailure(
                f"usage overview successRequests={summary.get('successRequests')} < expected >= {total_expected}; summary={summary!r}"
            )
        for field in ("inputTokens", "cachedTokens", "outputTokens", "totalTokens"):
            value = summary.get(field)
            if not isinstance(value, (int, float)) or value <= 0:
                raise SmokeFailure(
                    f"usage overview summary.{field} missing/zero: {summary!r}"
                )

        alias_key_ids = {
            "zhangsan-key": zhangsan_key_id,
            "lisi-key": lisi_key_id,
        }
        rows = {}
        for alias, key_id in alias_key_ids.items():
            row = None
            for item in items:
                if not isinstance(item, dict):
                    continue
                if item.get("label") == alias or str(item.get("key")) == str(key_id):
                    row = item
                    break
            if row is None:
                raise SmokeFailure(
                    f"usage breakdown missing row for {alias} (key_id={key_id}); items={items!r}"
                )
            expected = SUCCESS_COUNTS[alias]
            if row.get("requests", 0) < expected:
                raise SmokeFailure(
                    f"usage breakdown {alias} requests={row.get('requests')} < expected >= {expected}; row={row!r}"
                )
            if row.get("successRequests", 0) < expected:
                raise SmokeFailure(
                    f"usage breakdown {alias} successRequests={row.get('successRequests')} < expected >= {expected}; row={row!r}"
                )
            for field in ("inputTokens", "cachedTokens", "outputTokens"):
                value = row.get(field)
                if not isinstance(value, (int, float)) or value <= 0:
                    raise SmokeFailure(
                        f"usage breakdown {alias}.{field} missing/zero: {row!r}"
                    )
            rows[alias] = row
        return overview, breakdown, rows

    overview, breakdown, rows = wait_for(
        "usage overview & breakdown aggregation", verify_usage_with_keys, 30.0, 1.0
    )
    summary = overview["summary"]
    info(
        "usage overview: totalRequests={} successRequests={} inputTokens={} "
        "cachedTokens={} outputTokens={} totalTokens={}".format(
            summary.get("totalRequests"),
            summary.get("successRequests"),
            summary.get("inputTokens"),
            summary.get("cachedTokens"),
            summary.get("outputTokens"),
            summary.get("totalTokens"),
        )
    )
    for alias in ("zhangsan-key", "lisi-key"):
        row = rows[alias]
        info(
            f"usage breakdown {alias}: requests={row.get('requests')} "
            f"inputTokens={row.get('inputTokens')} cachedTokens={row.get('cachedTokens')} "
            f"outputTokens={row.get('outputTokens')}"
        )

    # --- Lightweight logs list, filtered by keyId ---------------------------
    logs_data = api_data(
        "GET",
        "/api/v1/logs",
        token=token,
        query={"keyId": zhangsan_key_id, "page": 1, "pageSize": 50},
    )
    log_items = logs_data.get("items") if isinstance(logs_data, dict) else None
    if not isinstance(log_items, list) or not log_items:
        fail(f"GET /api/v1/logs?keyId={zhangsan_key_id} returned no items: {logs_data!r}")
    if (logs_data.get("total") or 0) <= 0:
        fail(f"GET /api/v1/logs total missing: {logs_data!r}")
    for item in log_items:
        if not isinstance(item, dict):
            fail(f"audit log item is not an object: {item!r}")
        if item.get("virtualKeyId") != zhangsan_key_id:
            fail(
                f"GET /api/v1/logs?keyId={zhangsan_key_id} filter leak: item virtualKeyId={item.get('virtualKeyId')}"
            )
        if item.get("keyAlias") != "zhangsan-key":
            fail(f"audit log keyAlias mismatch: {item.get('keyAlias')!r}")
        leaked = FORBIDDEN_LOG_SUMMARY_FIELDS.intersection(item.keys())
        if leaked:
            fail(f"GET /api/v1/logs summary leaks heavy fields: {sorted(leaked)}")
        serialized = json.dumps(item, ensure_ascii=False)
        for forbidden in ('"messages"', '"rawRequest"', '"rawResponse"', '"input_history"', '"output_message"'):
            if forbidden in serialized:
                fail(f"GET /api/v1/logs summary contains forbidden payload {forbidden}")
    info(
        f"GET /api/v1/logs?keyId={zhangsan_key_id} -> {len(log_items)} summary rows, "
        "no heavy fields, filter accurate"
    )

    # --- Log detail on demand ------------------------------------------------
    target = max(log_items, key=lambda it: it.get("inputTokens") or 0)
    log_id = target.get("id")
    if log_id is None:
        fail(f"audit log summary missing id: {target!r}")
    detail = api_data(
        "GET", f"/api/v1/logs/{urllib.parse.quote(str(log_id), safe='')}", token=token
    )
    if not isinstance(detail, dict):
        fail(f"GET /api/v1/logs/{log_id} unexpected detail: {detail!r}")
    if not isinstance(detail.get("systemBlocks"), list) or not detail.get("systemBlocks"):
        fail(f"log detail missing/empty systemBlocks: keys={sorted(detail.keys())}")
    if not isinstance(detail.get("messages"), list) or not detail.get("messages"):
        fail(f"log detail missing/empty messages: keys={sorted(detail.keys())}")
    response_message = detail.get("responseMessage")
    if response_message in (None, "", {}, []):
        fail(f"log detail missing responseMessage: {detail!r}")
    info(
        f"GET /api/v1/logs/{log_id} -> systemBlocks={len(detail['systemBlocks'])} "
        f"messages={len(detail['messages'])} responseMessage=present"
    )

    # --- Streaming NDJSON export --------------------------------------------
    export_url = join_url(API_BASE, "/api/v1/logs/export") + "?" + urllib.parse.urlencode(
        {"format": "ndjson", "keyId": zhangsan_key_id}
    )
    status, export_body, _ = http_call(
        "GET",
        export_url,
        headers={"Authorization": f"Bearer {token}"},
        timeout=HTTP_TIMEOUT,
    )
    if status != 200:
        fail(f"GET /api/v1/logs/export?format=ndjson -> HTTP {status}: {export_body[:500]}")
    lines = [line for line in export_body.splitlines() if line.strip()]
    if not lines:
        fail("GET /api/v1/logs/export?format=ndjson returned an empty body")
    required_export_fields = (
        "log_id",
        "timestamp",
        "key_id",
        "key_alias",
        "team_id",
        "team_name",
        "provider",
        "model",
        "status",
        "input_tokens",
        "cached_tokens",
        "output_tokens",
        "cost_usd",
        "latency_ms",
        "message_fingerprint",
    )
    for idx, line in enumerate(lines):
        try:
            record = json.loads(line)
        except Exception as exc:
            fail(f"export line {idx + 1} is not valid JSON ({exc}): {line[:300]!r}")
        if not isinstance(record, dict):
            fail(f"export line {idx + 1} is not a JSON object")
        missing = [field for field in required_export_fields if field not in record]
        if missing:
            fail(f"export line {idx + 1} missing fields {missing}: {record!r}")
        if record.get("key_alias") != "zhangsan-key":
            fail(f"export line {idx + 1} key_alias mismatch: {record.get('key_alias')!r}")
        if not str(record.get("message_fingerprint") or "").strip():
            fail(f"export line {idx + 1} empty message_fingerprint: {record!r}")
        if record.get("team_id") is None:
            fail(f"export line {idx + 1} missing team_id value: {record!r}")
        if str(record.get("team_id")).strip() == "":
            fail(f"export line {idx + 1} empty team_id value: {record!r}")
    info(
        f"GET /api/v1/logs/export?format=ndjson -> {len(lines)} valid NDJSON rows "
        "(key_alias, team_id, message_fingerprint present)"
    )


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def run():
    print(
        f"[E2E] target portal={API_BASE} gateway={GATEWAY_BASE} admin={ADMIN_USERNAME}",
        flush=True,
    )
    check_health()
    token = check_auth()

    provider_id, model_ids = ensure_provider(token)
    package_id = ensure_package(token, model_ids)
    team_id = ensure_team(token, package_id)

    step("6. Users zhangsan / lisi + one-time plaintext virtual keys")
    zhangsan_id = ensure_user(
        token, "zhangsan", "Zhang San", "zhangsan@example.com", team_id
    )
    lisi_id = ensure_user(token, "lisi", "Li Si", "lisi@example.com", team_id)
    zhangsan_key_id, zhangsan_vk = ensure_key(
        token, "zhangsan-key", zhangsan_id, team_id, "RD Engineer Key"
    )
    lisi_key_id, lisi_vk = ensure_key(token, "lisi-key", lisi_id, team_id, "RD Engineer Key")
    info(f"zhangsan key id={zhangsan_key_id} prefix={zhangsan_vk[:12]}...")
    info(f"lisi key id={lisi_key_id} prefix={lisi_vk[:12]}...")

    check_initial_permissions(zhangsan_vk, lisi_vk)
    add_extra_model(token, zhangsan_key_id, model_ids["model-c"], zhangsan_vk, lisi_vk)
    update_package_and_verify(token, package_id, model_ids, zhangsan_vk, lisi_vk)
    check_cached_streaming_and_observability(
        token, zhangsan_vk, lisi_vk, zhangsan_key_id, lisi_key_id, team_id
    )

    print("[E2E] ALL CHECKS PASSED", flush=True)
    print(
        "[E2E] successful inference counts: "
        + ", ".join(f"{k}={v}" for k, v in SUCCESS_COUNTS.items()),
        flush=True,
    )


def main():
    try:
        run()
    except SmokeFailure as exc:
        print(f"\n[E2E] FAILED: {exc}", file=sys.stderr, flush=True)
        return 1
    except KeyboardInterrupt:
        print("\n[E2E] interrupted", file=sys.stderr, flush=True)
        return 130
    except Exception as exc:  # pragma: no cover - unexpected runtime error
        print(f"\n[E2E] FAILED (unexpected): {exc}", file=sys.stderr, flush=True)
        traceback.print_exc()
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
