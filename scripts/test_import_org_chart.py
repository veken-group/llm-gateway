#!/usr/bin/env python3
"""Unit tests for scripts/import_org_chart.py (stdlib only)."""

from __future__ import annotations

import contextlib
import copy
import html
import io
import json
import os
import re
import secrets
import sys
import tempfile
import threading
import unittest
from collections import defaultdict
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest import mock
from urllib.parse import urlparse

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
if SCRIPT_DIR not in sys.path:
    sys.path.insert(0, SCRIPT_DIR)

import import_org_chart as importer  # noqa: E402


CLEAN_NAME_RE = re.compile(r"^[♀♂]\s*")

# Test-only credentials generated at runtime; no secrets are stored in this file.
TEST_ADMIN_USERNAME = "unit-test-admin"
TEST_ADMIN_PASSWORD = secrets.token_hex(12)
TEST_ACCESS_TOKEN = secrets.token_hex(16)


def _clean_test_name(raw: str) -> str:
    return CLEAN_NAME_RE.sub("", raw).strip()


def _render_emp_table(rows):
    if not rows:
        return '<div class="empty-sub">暂无人员</div>'
    parts = [
        '<div class="emp-table"><div class="emp-head">'
        '<span class="emp-col-name">姓名</span>'
        '<span class="emp-col-dept">部门</span>'
        '<span class="emp-col-job">职位</span>'
        "</div><div class=\"emp-body\">"
    ]
    for name, dept, job in sorted(rows):
        parts.append(
            f'<div class="emp-row" data-name="{html.escape(_clean_test_name(name))}">'
            f'<span class="emp-col-name">{html.escape(name)}</span>'
            f'<span class="emp-col-dept">{html.escape(dept)}</span>'
            f'<span class="emp-col-job">{html.escape(job)}</span>'
            "</div>"
        )
    parts.append("</div></div>")
    return "".join(parts)


def _build_synthetic_html(own_rows, children, names, include_search=True):
    parent = {}
    for parent_id, child_ids in children.items():
        for child_id in child_ids:
            parent[child_id] = parent_id

    counts = {}

    def count_subtree(node_id):
        total = len(own_rows.get(node_id, []))
        for child_id in children.get(node_id, []):
            total += count_subtree(child_id)
        counts[node_id] = total
        return total

    for top_id in children.get("root", []):
        count_subtree(top_id)

    kids = {
        "root": [
            {
                "id": node_id,
                "name": names[node_id],
                "count": counts[node_id],
                "hasKids": bool(children.get(node_id)),
            }
            for node_id in children["root"]
        ]
    }
    for parent_id, child_ids in children.items():
        if parent_id == "root" or not child_ids:
            continue
        kids[parent_id] = [
            {
                "id": child_id,
                "name": names[child_id],
                "count": counts[child_id],
                "hasKids": bool(children.get(child_id)),
            }
            for child_id in child_ids
        ]

    all_node_ids = set(names.keys())

    def descendants(node_id):
        result = [node_id]
        for child_id in children.get(node_id, []):
            result.extend(descendants(child_id))
        return result

    emps = {}
    for node_id in all_node_ids:
        rows = []
        for descendant_id in descendants(node_id):
            rows.extend(own_rows.get(descendant_id, []))
        emps[node_id] = _render_emp_table(list(set(rows)))

    script_parts = [
        "var KIDS = " + json.dumps(kids, ensure_ascii=False) + ";\n",
        "var BC = " + json.dumps({}, ensure_ascii=False) + ";\n",
        "var EMPS = " + json.dumps(emps, ensure_ascii=False) + ";\n",
    ]
    if include_search:
        search = defaultdict(set)
        for node_id, rows in own_rows.items():
            for raw_name, _dept, _job in rows:
                cleaned = _clean_test_name(raw_name)
                cursor = node_id
                while cursor and cursor != "root":
                    search[cleaned].add(cursor)
                    cursor = parent.get(cursor)
        emp_search = {name: sorted(ids) for name, ids in search.items()}
        script_parts.append("var EMP_SEARCH = " + json.dumps(emp_search, ensure_ascii=False) + ";\n")
    script = "".join(script_parts)
    return f"<html><head><title>org</title></head><body><script>{script}</script></body></html>"


LONG_NODE_ID = "n" + "x" * 129
LONG_NODE_NAME = "超" * 170


def make_main_fixture():
    own_rows = {
        "t1": [("♀ 郑总", "总部", "总裁")],
        "d1": [
            ("♂ 张三", "研发部", "工程师"),
            ("♀ 李四", "研发部", "经理"),
            ("♂ 李四", "研发部", "工程师"),
        ],
        "d2": [("♂ 王五", "产品部", "产品经理")],
        "d3": [("♂ 张三", "运营部", "运营专员")],
        "dup1": [("♀ 赵六", "重复部", "专员")],
        "dup2": [("♂ 钱七", "重复部", "专员")],
        LONG_NODE_ID: [("♂ 孙八" + "名" * 160, "超长标识部门", "超长职位" + "x" * 200)],
        "d_longname": [("♀ 周九", "长部门", "经理")],
        "t2": [("♀ 王二", "业务线", "总监")],
        "d5": [("♂ 吴十", "子部门", "专员")],
    }
    children = {
        "root": ["t1", "t2", "t3"],
        "t1": ["d1", "d2", "d3", "dup1", "dup2", LONG_NODE_ID, "d_longname"],
        "t2": ["d5"],
        "t3": [],
    }
    names = {
        "t1": "总部",
        "t2": "业务线",
        "t3": "空部门",
        "d1": "研发部",
        "d2": "产品部",
        "d3": "运营部",
        "dup1": "重复部",
        "dup2": "重复部",
        LONG_NODE_ID: "超长标识部门",
        "d_longname": LONG_NODE_NAME,
        "d5": "子部门",
    }
    return own_rows, children, names


def make_overlap_fixture():
    own_rows = {
        "a": [("♂ 双岗", "甲", "总监")],
        "b": [("♂ 双岗", "甲", "总监")],
        "d": [("♀ 正常", "丁", "专员")],
    }
    children = {
        "root": ["a", "b"],
        "a": [],
        "b": ["d"],
    }
    names = {"a": "甲", "b": "乙", "d": "丁"}
    return own_rows, children, names


class _SyntheticCase(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)

    def write_html(self, content, filename="org.html"):
        path = os.path.join(self._tmp.name, filename)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(content)
        return path

    def write_main_html(self, include_search=True):
        own_rows, children, names = make_main_fixture()
        return self.write_html(_build_synthetic_html(own_rows, children, names, include_search=include_search))


class ParseAndPlanTests(_SyntheticCase):
    def test_parse_parent_child_rollup_direct_execs_and_duplicates(self):
        path = self.write_main_html()
        model = importer.parse_org_chart(path)
        plan = importer.build_plan(model)
        stats = plan.stats

        self.assertEqual(stats.node_count, 11)
        self.assertEqual(stats.declared_total, 12)
        self.assertEqual(len(plan.teams), 10)
        total_users = sum(len(team.users) for team in plan.teams)
        self.assertEqual(total_users, 12)

        # Segment breakdown reconciles with KIDS counts.
        segments = {seg.node_id: seg for seg in stats.segments}
        self.assertEqual((segments["t1"].teams, segments["t1"].users, segments["t1"].declared), (8, 10, 10))
        self.assertEqual((segments["t2"].teams, segments["t2"].users, segments["t2"].declared), (2, 2, 2))
        self.assertEqual((segments["t3"].teams, segments["t3"].users, segments["t3"].declared), (0, 0, 0))
        self.assertEqual(stats.unresolved, [])
        self.assertEqual(stats.deduped_occurrences, 0)

        teams_by_node = {team.node_id: team for team in plan.teams}
        # Non-leaf direct staff creates its own team with （直属） suffix.
        self.assertEqual(teams_by_node["t1"].name, "总部（直属）")
        self.assertEqual(teams_by_node["t1"].description, "OA 组织节点 t1（直属 1 人）")
        self.assertEqual(teams_by_node["t2"].name, "业务线（直属）")
        self.assertEqual(teams_by_node["d5"].name, "业务线 / 子部门")
        self.assertEqual(teams_by_node["d1"].name, "总部 / 研发部")
        self.assertFalse(teams_by_node["t1"].users[0].name.startswith(("♀", "♂")))

        # Duplicate names: same name in different nodes -> separate users/teams.
        self.assertEqual(teams_by_node["d1"].users[0].username, "oa-d1-001")
        self.assertEqual(teams_by_node["d3"].users[0].username, "oa-d3-001")
        # Same name in same node with different jobs -> two users, unique usernames.
        d1_users = teams_by_node["d1"].users
        self.assertEqual(len(d1_users), 3)
        self.assertEqual(sorted(u.username for u in d1_users), ["oa-d1-001", "oa-d1-002", "oa-d1-003"])
        self.assertEqual(
            sorted(u.display_name for u in d1_users),
            sorted(["张三", "李四", "李四"]),
        )
        for user in d1_users:
            self.assertNotIn("♀", user.display_name)
            self.assertNotIn("♂", user.display_name)
            self.assertNotIn("（", user.display_name)
            self.assertNotIn("(", user.display_name)

        # Duplicate sibling path disambiguated deterministically.
        self.assertEqual(teams_by_node["dup1"].name, "总部 / 重复部")
        self.assertEqual(teams_by_node["dup2"].name, "总部 / 重复部 (dup2)")

        # Length guards.
        self.assertLessEqual(len(teams_by_node[LONG_NODE_ID].code), 100)
        self.assertLessEqual(len(teams_by_node[LONG_NODE_ID].users[0].username), 120)
        self.assertLessEqual(len(teams_by_node["d_longname"].name), 150)
        long_name_display = teams_by_node[LONG_NODE_ID].users[0].display_name
        self.assertLessEqual(len(long_name_display), 150)
        self.assertTrue(long_name_display.endswith("…"))
        self.assertNotIn("超长职位", long_name_display)

        self.assertEqual(stats.max_team_code_len, 100)
        self.assertLessEqual(stats.max_team_name_len, 150)
        self.assertLessEqual(stats.max_username_len, 120)
        self.assertLessEqual(stats.max_display_name_len, 150)

        # Global uniqueness / ASCII constraints; zero package bindings.
        self.assertEqual(len({t.code for t in plan.teams}), len(plan.teams))
        self.assertEqual(len({t.name for t in plan.teams}), len(plan.teams))
        all_users = [u for t in plan.teams for u in t.users]
        self.assertEqual(len({u.username for u in all_users}), len(all_users))
        for team in plan.teams:
            self.assertRegex(team.code, r"^[A-Za-z0-9_-]+$")
            self.assertTrue(team.code.startswith("oa-"))
            self.assertEqual(team.package_ids, [])
            self.assertTrue(team.description.startswith(f"OA 组织节点 {team.node_id}（直属 "))
        for user in all_users:
            self.assertRegex(user.username, r"^[A-Za-z0-9_-]+$")
            self.assertTrue(user.display_name)
            self.assertNotIn("♀", user.display_name)
            self.assertNotIn("♂", user.display_name)

    def test_fallback_without_employee_search(self):
        path = self.write_main_html(include_search=False)
        model = importer.parse_org_chart(path)
        plan = importer.build_plan(model)
        self.assertFalse(model.have_employee_search)
        self.assertEqual(len(plan.teams), 10)
        self.assertEqual(sum(len(t.users) for t in plan.teams), 12)
        self.assertEqual(plan.stats.declared_total, 12)

    def test_cross_node_dual_role_deduplication(self):
        own_rows, children, names = make_overlap_fixture()
        path = self.write_html(_build_synthetic_html(own_rows, children, names))
        model = importer.parse_org_chart(path)
        plan = importer.build_plan(model)
        stats = plan.stats
        self.assertEqual(sum(len(t.users) for t in plan.teams), 2)
        self.assertEqual({t.node_id for t in plan.teams}, {"a", "d"})
        self.assertEqual(stats.deduped_occurrences, 1)
        self.assertEqual(stats.dedupe_node_pairs, [("a", "b")])
        self.assertEqual(stats.overlap_only_nodes, [("b", 1)])
        # Assigned deterministically to shallower/lexicographically smaller node "a".
        teams_by_node = {t.node_id: t for t in plan.teams}
        self.assertEqual(teams_by_node["a"].users[0].node_id, "a")
        self.assertEqual(len(teams_by_node["a"].users), 1)
        self.assertEqual(len(teams_by_node["d"].users), 1)

    def test_validate_plan_rejects_duplicate_names_and_long_fields(self):
        path = self.write_main_html()
        model = importer.parse_org_chart(path)
        plan = importer.build_plan(model)
        duplicate = copy.deepcopy(plan)
        duplicate.teams[1].name = duplicate.teams[0].name
        with self.assertRaises(importer.OrgChartError):
            importer.validate_plan(duplicate)

        bad_user = copy.deepcopy(plan)
        bad_user.teams[0].users[0].display_name = "x" * 151
        with self.assertRaises(importer.OrgChartError):
            importer.validate_plan(bad_user)

        bad_username = copy.deepcopy(plan)
        bad_username.teams[0].users[0].username = "bad/name"
        with self.assertRaises(importer.OrgChartError):
            importer.validate_plan(bad_username)

    def test_dry_run_makes_no_http_calls_and_prints_no_pii(self):
        path = self.write_main_html()
        out = io.StringIO()
        err = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = importer.cli(["--html", path, "--dry-run", "--api-url", "http://127.0.0.1:9"])
        self.assertEqual(rc, 0, err.getvalue())
        text = out.getvalue()
        self.assertIn("[DRY RUN] No HTTP requests were made.", text)
        self.assertIn("Teams planned: 10", text)
        self.assertIn("Users planned: 12", text)
        self.assertIn("Declared total (KIDS): 12", text)
        self.assertIn("Validation: OK", text)
        self.assertIn("model packages bound: 0", text)
        self.assertIn("Virtual Key API calls: 0", text)
        # Synthetic employee names and job titles must not be printed.
        for sensitive in ["张三", "李四", "王五", "郑总", "孙八", "王二", "吴十", "工程师", "产品经理", "总监"]:
            self.assertNotIn(sensitive, text)

    def test_env_file_and_environment_precedence(self):
        env_path = os.path.join(self._tmp.name, ".env")
        with open(env_path, "w", encoding="utf-8") as handle:
            handle.write(
                "# comment\n"
                f"LLM_GATEWAY_ADMIN_USERNAME={TEST_ADMIN_USERNAME}\n"
                f'export LLM_GATEWAY_ADMIN_PASSWORD="{TEST_ADMIN_PASSWORD}"\n'
            )
        clean_env = {
            key: value
            for key, value in os.environ.items()
            if key
            not in (
                importer.ENV_USERNAME,
                importer.ENV_PASSWORD,
                importer.LEGACY_ENV_USERNAME,
                importer.LEGACY_ENV_PASSWORD,
            )
        }
        with mock.patch.dict(os.environ, clean_env, clear=True):
            self.assertEqual(
                importer.load_credentials(env_path),
                (TEST_ADMIN_USERNAME, TEST_ADMIN_PASSWORD),
            )
            with mock.patch.dict(os.environ, {importer.ENV_USERNAME: "env-user"}):
                self.assertEqual(
                    importer.load_credentials(env_path),
                    ("env-user", TEST_ADMIN_PASSWORD),
                )
            # Legacy CLOSEAI_* env vars are still honored as a fallback, but the
            # new LLM_GATEWAY_* env vars win when both are present.
            with mock.patch.dict(
                os.environ,
                {
                    importer.ENV_USERNAME: "env-user",
                    importer.LEGACY_ENV_USERNAME: "legacy-user",
                },
            ):
                self.assertEqual(
                    importer.load_credentials(env_path),
                    ("env-user", TEST_ADMIN_PASSWORD),
                )
            with mock.patch.dict(
                os.environ,
                {
                    importer.ENV_USERNAME: "",
                    importer.LEGACY_ENV_USERNAME: "legacy-user",
                    importer.LEGACY_ENV_PASSWORD: "legacy-pass",
                },
            ):
                self.assertEqual(
                    importer.load_credentials(env_path),
                    ("legacy-user", "legacy-pass"),
                )

    def test_legacy_closeai_env_file_is_still_supported(self):
        env_path = os.path.join(self._tmp.name, "legacy.env")
        with open(env_path, "w", encoding="utf-8") as handle:
            handle.write(
                f"CLOSEAI_ADMIN_USERNAME={TEST_ADMIN_USERNAME}\n"
                f"CLOSEAI_ADMIN_PASSWORD={TEST_ADMIN_PASSWORD}\n"
            )
        clean_env = {
            key: value
            for key, value in os.environ.items()
            if key
            not in (
                importer.ENV_USERNAME,
                importer.ENV_PASSWORD,
                importer.LEGACY_ENV_USERNAME,
                importer.LEGACY_ENV_PASSWORD,
            )
        }
        with mock.patch.dict(os.environ, clean_env, clear=True):
            self.assertEqual(
                importer.load_credentials(env_path),
                (TEST_ADMIN_USERNAME, TEST_ADMIN_PASSWORD),
            )
            with mock.patch.dict(os.environ, {importer.ENV_USERNAME: "new-env-user"}):
                self.assertEqual(
                    importer.load_credentials(env_path),
                    ("new-env-user", TEST_ADMIN_PASSWORD),
                )


class _MockState:
    def __init__(self, fail_team_posts=0, fail_all_user_posts=False):
        self.lock = threading.Lock()
        self.admin_username = TEST_ADMIN_USERNAME
        self.admin_password = TEST_ADMIN_PASSWORD
        self.access_token = TEST_ACCESS_TOKEN
        self.teams = [
            {
                "id": 1,
                "code": "team-rd",
                "name": "研发团队",
                "description": "existing team",
                "isActive": True,
                "packageIds": [1],
            },
            {
                "id": 2,
                "code": "team-ctaigw",
                "name": "CTAIGW 团队",
                "description": "existing team 2",
                "isActive": True,
                "packageIds": [2],
            },
        ]
        self.users = [
            {
                "id": 1,
                "username": "zhangsan",
                "displayName": "张三（已有）",
                "email": "z@example.com",
                "teamId": 1,
                "isActive": True,
            },
            {
                "id": 2,
                "username": "ctaigw-bot",
                "displayName": "CTAIGW Bot",
                "email": "",
                "teamId": 2,
                "isActive": True,
            },
        ]
        self.requests = []
        self.login_requests = []
        self.keys_calls = 0
        self.next_team_id = 3
        self.next_user_id = 3
        self.fail_team_posts = fail_team_posts
        self.team_post_failures = 0
        self.fail_all_user_posts = fail_all_user_posts
        self.user_post_failures = 0
        self.team_post_payloads = []
        self.team_put_payloads = []
        self.user_post_payloads = []
        self.user_put_payloads = []


class _MockHandler(BaseHTTPRequestHandler):
    def log_message(self, format, *args):  # noqa: A002
        return

    def _send_json(self, status, payload):
        body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        try:
            self.wfile.write(body)
        except BrokenPipeError:
            pass

    def _read_json(self):
        length = int(self.headers.get("Content-Length", "0") or 0)
        raw = self.rfile.read(length) if length else b"{}"
        return json.loads(raw.decode("utf-8"))

    def _handle(self, method):
        state = self.server.state  # type: ignore[attr-defined]
        path = urlparse(self.path).path
        with state.lock:
            state.requests.append((method, path))
            if "/keys" in path or path.rstrip("/").endswith("keys"):
                state.keys_calls += 1
                self._send_json(500, {"success": False, "error": "keys forbidden"})
                return

        if method == "POST" and path == "/api/v1/auth/login":
            body = self._read_json()
            with state.lock:
                state.login_requests.append(body)
            if (
                body.get("username") != state.admin_username
                or body.get("password") != state.admin_password
            ):
                self._send_json(401, {"success": False, "error": "bad credentials"})
                return
            self._send_json(
                200,
                {"success": True, "data": {"accessToken": state.access_token}},
            )
            return

        if self.headers.get("Authorization") != f"Bearer {state.access_token}":
            self._send_json(401, {"success": False, "error": "unauthorized"})
            return

        if method == "GET" and path == "/api/v1/teams":
            with state.lock:
                items = copy.deepcopy(state.teams)
            self._send_json(200, {"success": True, "data": {"items": items}})
            return

        if method == "POST" and path == "/api/v1/teams":
            body = self._read_json()
            with state.lock:
                if state.fail_team_posts > 0:
                    state.fail_team_posts -= 1
                    state.team_post_failures += 1
                    self._send_json(500, {"success": False, "error": "transient"})
                    return
                state.team_post_payloads.append(body)
                team = {
                    "id": state.next_team_id,
                    "code": body.get("code"),
                    "name": body.get("name"),
                    "description": body.get("description", ""),
                    "isActive": body.get("isActive", True),
                    "packageIds": body.get("packageIds", []),
                }
                state.next_team_id += 1
                state.teams.append(team)
                response = copy.deepcopy(team)
            self._send_json(
                200,
                {"success": True, "data": {"team": response, "syncSummary": {"errors": []}}},
            )
            return

        team_put = re.match(r"^/api/v1/teams/(\d+)$", path)
        if method == "PUT" and team_put:
            team_id = int(team_put.group(1))
            body = self._read_json()
            with state.lock:
                state.team_put_payloads.append(body)
                for team in state.teams:
                    if team["id"] == team_id:
                        team["name"] = body.get("name", team["name"])
                        team["description"] = body.get("description", team["description"])
                        team["isActive"] = body.get("isActive", team["isActive"])
                        response = copy.deepcopy(team)
                        break
                else:
                    self._send_json(404, {"success": False, "error": "not found"})
                    return
            self._send_json(
                200,
                {"success": True, "data": {"team": response, "syncSummary": {"errors": []}}},
            )
            return

        if method == "GET" and path == "/api/v1/users":
            with state.lock:
                items = copy.deepcopy(state.users)
            self._send_json(200, {"success": True, "data": {"items": items}})
            return

        if method == "POST" and path == "/api/v1/users":
            body = self._read_json()
            with state.lock:
                if state.fail_all_user_posts:
                    state.user_post_failures += 1
                    self._send_json(500, {"success": False, "error": "persistent"})
                    return
                state.user_post_payloads.append(body)
                user = {
                    "id": state.next_user_id,
                    "username": body.get("username"),
                    "displayName": body.get("displayName"),
                    "email": body.get("email", ""),
                    "teamId": body.get("teamId"),
                    "isActive": body.get("isActive", True),
                }
                state.next_user_id += 1
                state.users.append(user)
                response = copy.deepcopy(user)
            self._send_json(200, {"success": True, "data": response})
            return

        user_put = re.match(r"^/api/v1/users/(\d+)$", path)
        if method == "PUT" and user_put:
            user_id = int(user_put.group(1))
            body = self._read_json()
            with state.lock:
                state.user_put_payloads.append(body)
                for user in state.users:
                    if user["id"] == user_id:
                        user["displayName"] = body.get("displayName", user["displayName"])
                        user["email"] = body.get("email", user.get("email", ""))
                        user["teamId"] = body.get("teamId", user["teamId"])
                        user["isActive"] = body.get("isActive", user["isActive"])
                        response = copy.deepcopy(user)
                        break
                else:
                    self._send_json(404, {"success": False, "error": "not found"})
                    return
            self._send_json(200, {"success": True, "data": response})
            return

        self._send_json(404, {"success": False, "error": "not found"})

    def do_GET(self):
        self._handle("GET")

    def do_POST(self):
        self._handle("POST")

    def do_PUT(self):
        self._handle("PUT")

    def do_DELETE(self):
        self._handle("DELETE")


class _MockServer:
    def __init__(self, state):
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), _MockHandler)
        self.server.daemon_threads = True
        self.server.state = state  # type: ignore[attr-defined]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)

    @property
    def base_url(self):
        host, port = self.server.server_address[:2]
        return f"http://{host}:{port}/api/v1"

    def __enter__(self):
        self.thread.start()
        return self

    def __exit__(self, exc_type, exc, tb):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=5)
        return False


class _ServerCase(_SyntheticCase):
    def setUp(self):
        super().setUp()
        self.html_path = self.write_main_html()
        self.env_path = os.path.join(self._tmp.name, ".env")
        with open(self.env_path, "w", encoding="utf-8") as handle:
            handle.write(
                f"LLM_GATEWAY_ADMIN_USERNAME={TEST_ADMIN_USERNAME}\n"
                f"LLM_GATEWAY_ADMIN_PASSWORD={TEST_ADMIN_PASSWORD}\n"
            )

    def run_cli(self, base_url, *extra):
        out = io.StringIO()
        err = io.StringIO()
        args = [
            "--html",
            self.html_path,
            "--api-url",
            base_url,
            "--env-file",
            self.env_path,
        ]
        args.extend(extra)
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = importer.cli(args)
        return rc, out.getvalue(), err.getvalue()


class ImportIntegrationTests(_ServerCase):
    def test_two_pass_idempotent_import_preserves_existing_and_never_calls_keys(self):
        state = _MockState()
        with _MockServer(state) as server:
            rc, out, err = self.run_cli(
                server.base_url,
                "--team-workers",
                "3",
                "--user-workers",
                "4",
                "--timeout",
                "5",
                "--retries",
                "1",
            )
            self.assertEqual(rc, 0, err)
            self.assertIn("teams: created=10 updated=0 skipped=0 failed=0", out)
            self.assertIn("users: created=12 updated=0 skipped=0 failed=0", out)
            self.assertEqual(
                state.login_requests,
                [{"username": TEST_ADMIN_USERNAME, "password": TEST_ADMIN_PASSWORD}],
            )
            self.assertEqual(state.keys_calls, 0)
            for method, path in state.requests:
                self.assertNotIn("/keys", path)
                self.assertNotIn("packages", path)
            self.assertEqual(len(state.teams), 12)
            self.assertEqual(len(state.users), 14)
            self.assertEqual(state.team_put_payloads, [])
            self.assertEqual(state.user_put_payloads, [])

            # Existing non-OA records are preserved untouched.
            self.assertEqual(state.teams[0]["code"], "team-rd")
            self.assertEqual(state.teams[0]["name"], "研发团队")
            self.assertEqual(state.teams[0]["description"], "existing team")
            self.assertEqual(state.teams[0]["packageIds"], [1])
            self.assertEqual(state.teams[1]["code"], "team-ctaigw")
            self.assertEqual(state.users[0]["username"], "zhangsan")
            self.assertEqual(state.users[0]["displayName"], "张三（已有）")
            self.assertEqual(state.users[0]["teamId"], 1)
            self.assertEqual(state.users[1]["username"], "ctaigw-bot")
            self.assertEqual(state.users[1]["teamId"], 2)

            # Created teams bind no packages and are active.
            self.assertEqual(len(state.team_post_payloads), 10)
            for payload in state.team_post_payloads:
                self.assertEqual(payload["packageIds"], [])
                self.assertTrue(payload["isActive"])
                self.assertTrue(payload["code"].startswith("oa-"))
            # Created users have email "", active true, valid teamId.
            self.assertEqual(len(state.user_post_payloads), 12)
            oa_team_ids = {team["id"] for team in state.teams if team["code"].startswith("oa-")}
            for payload in state.user_post_payloads:
                self.assertTrue(payload["username"].startswith("oa-"))
                self.assertEqual(payload["email"], "")
                self.assertTrue(payload["isActive"])
                self.assertIn(payload["teamId"], oa_team_ids)
                self.assertNotIn("♀", payload["displayName"])
                self.assertNotIn("♂", payload["displayName"])

            # Second pass: zero creations and zero updates.
            before_requests = len(state.requests)
            state.requests.clear()
            rc2, out2, err2 = self.run_cli(server.base_url)
            self.assertEqual(rc2, 0, err2)
            self.assertIn("teams: created=0 updated=0 skipped=10 failed=0", out2)
            self.assertIn("users: created=0 updated=0 skipped=12 failed=0", out2)
            self.assertEqual(len(state.teams), 12)
            self.assertEqual(len(state.users), 14)
            self.assertEqual(state.team_put_payloads, [])
            self.assertEqual(state.user_put_payloads, [])
            self.assertEqual(state.keys_calls, 0)
            second_paths = [path for _method, path in state.requests]
            self.assertEqual(second_paths.count("/api/v1/teams"), 1)
            self.assertEqual(second_paths.count("/api/v1/users"), 1)
            self.assertGreater(before_requests, 0)

    def test_import_updates_drifted_oa_records_only(self):
        state = _MockState()
        with _MockServer(state) as server:
            rc, _out, err = self.run_cli(server.base_url)
            self.assertEqual(rc, 0, err)
            with state.lock:
                oa_team = next(t for t in state.teams if t["code"] == "oa-d1")
                oa_team["name"] = "旧名称"
                oa_user = next(u for u in state.users if u["username"] == "oa-d1-001")
                oa_user["displayName"] = "旧显示名"
                existing_before = {
                    "team": copy.deepcopy(state.teams[0]),
                    "user": copy.deepcopy(state.users[0]),
                }
            rc2, out2, err2 = self.run_cli(server.base_url)
            self.assertEqual(rc2, 0, err2)
            self.assertIn("teams: created=0 updated=1 skipped=9 failed=0", out2)
            self.assertIn("users: created=0 updated=1 skipped=11 failed=0", out2)
            self.assertEqual(state.teams[0], existing_before["team"])
            self.assertEqual(state.users[0], existing_before["user"])
            self.assertEqual(len(state.team_put_payloads), 1)
            self.assertEqual(len(state.user_put_payloads), 1)
            self.assertEqual(state.keys_calls, 0)

    def test_retry_with_backoff_recovers_from_transient_500(self):
        state = _MockState(fail_team_posts=2)
        with _MockServer(state) as server:
            with mock.patch.object(importer, "RETRY_BASE_DELAY", 0.005):
                rc, out, err = self.run_cli(
                    server.base_url,
                    "--team-workers",
                    "1",
                    "--user-workers",
                    "2",
                    "--retries",
                    "2",
                )
        self.assertEqual(rc, 0, err)
        self.assertEqual(state.team_post_failures, 2)
        self.assertIn("teams: created=10 updated=0 skipped=0 failed=0", out)
        self.assertIn("users: created=12 updated=0 skipped=0 failed=0", out)
        self.assertEqual(state.keys_calls, 0)

    def test_persistent_failure_exits_nonzero(self):
        state = _MockState(fail_all_user_posts=True)
        with _MockServer(state) as server:
            rc, out, err = self.run_cli(
                server.base_url,
                "--user-workers",
                "2",
                "--retries",
                "0",
            )
        self.assertEqual(rc, 1)
        self.assertIn("users: created=0 updated=0 skipped=0 failed=12", out)
        self.assertIn("failed", err)
        self.assertEqual(state.keys_calls, 0)


if __name__ == "__main__":
    unittest.main()
