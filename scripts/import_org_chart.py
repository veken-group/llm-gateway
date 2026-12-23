#!/usr/bin/env python3
"""Import an OA org-chart HTML export into llm-gateway teams and users.

Pure Python standard library only.

Hard rules:
- Never create or modify Virtual Keys (the /keys API is never called).
- Never bind model packages to imported teams (packageIds is always []).
- Never modify pre-existing non-OA teams or users.
- Never print employee names/titles in dry-run summaries.
"""

from __future__ import annotations

import argparse
import concurrent.futures
import hashlib
import json
import os
import re
import socket
import sys
import time
import urllib.error
import urllib.request
from collections import defaultdict
from dataclasses import dataclass, field
from html.parser import HTMLParser
from typing import Any, Dict, Iterable, List, Optional, Sequence, Set, Tuple

DEFAULT_API_URL = "http://127.0.0.1:18080/api/v1"
DEFAULT_TIMEOUT = 30
DEFAULT_RETRIES = 3
DEFAULT_TEAM_WORKERS = 4
DEFAULT_USER_WORKERS = 8

MAX_TEAM_CODE_LEN = 100
MAX_TEAM_NAME_LEN = 150
MAX_USERNAME_LEN = 120
MAX_DISPLAY_NAME_LEN = 150

# Retry backoff base (seconds); tests may patch this.
RETRY_BASE_DELAY = 0.25
RETRY_MAX_DELAY = 5.0

ENV_USERNAME = "LLM_GATEWAY_ADMIN_USERNAME"
ENV_PASSWORD = "LLM_GATEWAY_ADMIN_PASSWORD"
LEGACY_ENV_USERNAME = "CLOSEAI_ADMIN_USERNAME"
LEGACY_ENV_PASSWORD = "CLOSEAI_ADMIN_PASSWORD"

ASCII_ID_RE = re.compile(r"^[A-Za-z0-9_-]+$")
GENDER_PREFIX_RE = re.compile(r"^[♀♂]\s*")


class OrgChartError(Exception):
    """Raised for invalid input, validation failures, or missing config."""


class ApiError(Exception):
    """Raised for llm-gateway API failures."""

    def __init__(self, message: str, status: Optional[int] = None):
        super().__init__(message)
        self.status = status


# ---------------------------------------------------------------------------
# Parsing: embedded JS variables and employee HTML tables
# ---------------------------------------------------------------------------


def _clean_text(value: Any) -> str:
    if value is None:
        return ""
    text = str(value).replace("\u00a0", " ")
    # Collapse any run of whitespace, including full-width spaces, to one space.
    text = re.sub(r"\s+", " ", text)
    return text.strip()


def _clean_name(value: Any) -> str:
    text = _clean_text(value)
    text = GENDER_PREFIX_RE.sub("", text)
    return text.strip()


def _load_js_variables(html_text: str, names: Sequence[str]) -> Dict[str, Any]:
    """Extract `var <NAME> = <json literal>` from inline script blocks."""
    blocks = re.findall(r"<script\b[^>]*>(.*?)</script\s*>", html_text, flags=re.I | re.S)
    haystacks = [b for b in blocks if b.strip()] or [html_text]
    result: Dict[str, Any] = {}
    decoder = json.JSONDecoder()
    for name in names:
        pattern = re.compile(r"(?<![A-Za-z0-9_$.])(?:" + re.escape(name) + r")\s*=\s*")
        for haystack in haystacks:
            match = pattern.search(haystack)
            if not match:
                continue
            try:
                value, _ = decoder.raw_decode(haystack, match.end())
            except json.JSONDecodeError as exc:
                raise OrgChartError(f"Unable to parse embedded variable {name}: {exc}") from exc
            result[name] = value
            break
    return result


class _EmpTableParser(HTMLParser):
    """Parse the OA employee table markup into raw rows."""

    FIELDS = {
        "emp-col-name": "name",
        "emp-col-dept": "dept",
        "emp-col-job": "job",
    }

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.rows: List[Dict[str, str]] = []
        self._in_row = False
        self._row_depth = 0
        self._row: Optional[Dict[str, str]] = None
        self._data_name = ""
        self._field: Optional[str] = None
        self._field_buf: List[str] = []

    def handle_starttag(self, tag: str, attrs: List[Tuple[str, Optional[str]]]) -> None:
        attr_map = {k: (v or "") for k, v in attrs}
        classes = set(attr_map.get("class", "").split())
        tag = tag.lower()
        if tag == "div":
            if self._in_row:
                self._row_depth += 1
                return
            if "emp-row" in classes:
                self._in_row = True
                self._row_depth = 1
                self._row = {"name": "", "dept": "", "job": ""}
                self._data_name = attr_map.get("data-name", "")
                self._field = None
                self._field_buf = []
            return
        if self._in_row and tag == "span" and self._field is None:
            for cls, field_name in self.FIELDS.items():
                if cls in classes:
                    self._field = field_name
                    self._field_buf = []
                    break

    def handle_data(self, data: str) -> None:
        if self._in_row and self._field is not None:
            self._field_buf.append(data)

    def handle_endtag(self, tag: str) -> None:
        tag = tag.lower()
        if not self._in_row:
            return
        if tag == "span" and self._field is not None:
            assert self._row is not None
            self._row[self._field] = "".join(self._field_buf)
            self._field = None
            self._field_buf = []
            return
        if tag == "div":
            assert self._row is not None
            self._row_depth -= 1
            if self._row_depth <= 0:
                if not _clean_name(self._row.get("name", "")) and self._data_name:
                    self._row["name"] = self._data_name
                name = _clean_name(self._row.get("name", ""))
                if name:
                    self.rows.append(
                        {
                            "name": name,
                            "dept": _clean_text(self._row.get("dept", "")),
                            "job": _clean_text(self._row.get("job", "")),
                        }
                    )
                self._in_row = False
                self._row = None
                self._data_name = ""
                self._row_depth = 0


def _parse_emp_table(html_fragment: str) -> Set[Tuple[str, str, str]]:
    if not html_fragment or "emp-row" not in html_fragment:
        return set()
    parser = _EmpTableParser()
    try:
        parser.feed(html_fragment)
        parser.close()
    except Exception as exc:  # pragma: no cover - HTMLParser is very permissive
        raise OrgChartError(f"Unable to parse employee table HTML: {exc}") from exc
    return {(row["name"], row["dept"], row["job"]) for row in parser.rows}


# ---------------------------------------------------------------------------
# Org model
# ---------------------------------------------------------------------------


@dataclass
class OrgNode:
    node_id: str
    name: str
    count: int
    parent: Optional[str]
    children: List[str] = field(default_factory=list)
    depth: int = 0
    path_names: List[str] = field(default_factory=list)


@dataclass
class RawOccurrence:
    node_id: str
    name: str
    dept: str
    job: str
    detail_missing: bool = False


@dataclass
class OrgModel:
    nodes: Dict[str, OrgNode]
    top_segments: List[Dict[str, Any]]
    occurrences_by_node: Dict[str, List[RawOccurrence]]
    raw_nodes_with_staff: Dict[str, int]
    deduped_occurrences: int
    dedupe_node_pairs: List[Tuple[str, str]]
    have_employee_search: bool


def _normalize_kids(kids: Any) -> Dict[str, List[Dict[str, Any]]]:
    if not isinstance(kids, dict):
        raise OrgChartError("KIDS variable is missing or not an object")
    normalized: Dict[str, List[Dict[str, Any]]] = {}
    for parent_id, children in kids.items():
        if not isinstance(children, list):
            continue
        items: List[Dict[str, Any]] = []
        for child in children:
            if not isinstance(child, dict):
                continue
            child_id = _clean_text(child.get("id"))
            if not child_id:
                continue
            name = _clean_text(child.get("name"))
            try:
                count = int(child.get("count", 0) or 0)
            except (TypeError, ValueError):
                count = 0
            items.append({"id": child_id, "name": name, "count": count})
        normalized[str(parent_id)] = items
    if "root" not in normalized:
        raise OrgChartError("KIDS variable has no 'root' entry")
    return normalized


def _build_tree(
    kids: Dict[str, List[Dict[str, Any]]]
) -> Tuple[Dict[str, OrgNode], List[Dict[str, Any]]]:
    nodes: Dict[str, OrgNode] = {}
    top_segments: List[Dict[str, Any]] = []
    for child in kids.get("root", []):
        top_segments.append({"id": child["id"], "name": child["name"], "declared": child["count"]})

    for entries in kids.values():
        for entry in entries:
            node_id = entry["id"]
            if node_id == "root":
                continue
            node = nodes.get(node_id)
            if node is None:
                nodes[node_id] = OrgNode(
                    node_id=node_id,
                    name=entry["name"],
                    count=entry["count"],
                    parent=None,
                )
            elif not node.name:
                node.name = entry["name"]

    for parent_id, entries in kids.items():
        for entry in entries:
            node = nodes.get(entry["id"])
            if node is None:
                continue
            node.parent = parent_id if parent_id != "root" else None
            parent_node = nodes.get(parent_id)
            if parent_node is not None and node.node_id not in parent_node.children:
                parent_node.children.append(node.node_id)

    # Depth and full path.
    for node in nodes.values():
        path: List[str] = []
        cursor: Optional[OrgNode] = node
        seen: Set[str] = set()
        while cursor is not None and cursor.node_id not in seen:
            seen.add(cursor.node_id)
            path.append(cursor.name)
            cursor = nodes.get(cursor.parent) if cursor.parent else None
        node.path_names = list(reversed(path))
        node.depth = len(node.path_names)

    return nodes, top_segments


def _strict_ancestor_map(nodes: Dict[str, OrgNode]) -> Dict[str, Set[str]]:
    ancestors: Dict[str, Set[str]] = {}
    for node_id, node in nodes.items():
        chain: Set[str] = set()
        cursor = nodes.get(node.parent) if node.parent else None
        while cursor is not None and cursor.node_id not in chain:
            chain.add(cursor.node_id)
            cursor = nodes.get(cursor.parent) if cursor.parent else None
        ancestors[node_id] = chain
    return ancestors


def parse_org_chart(html_path: str) -> OrgModel:
    try:
        with open(html_path, "r", encoding="utf-8", errors="replace") as handle:
            html_text = handle.read()
    except OSError as exc:
        raise OrgChartError(f"Unable to read HTML file {html_path!r}: {exc}") from exc

    variables = _load_js_variables(html_text, ["KIDS", "BC", "EMPS", "EMP_SEARCH"])
    if "KIDS" not in variables:
        raise OrgChartError("Embedded variable KIDS was not found in the HTML")
    if "EMPS" not in variables:
        raise OrgChartError("Embedded variable EMPS was not found in the HTML")

    kids = _normalize_kids(variables["KIDS"])
    nodes, top_segments = _build_tree(kids)
    if not nodes:
        raise OrgChartError("Org tree is empty")

    emps_raw = variables.get("EMPS")
    if not isinstance(emps_raw, dict):
        raise OrgChartError("EMPS variable is not an object")

    # Parse employee tables only for nodes that exist in the org tree.
    employee_tables: Dict[str, Set[Tuple[str, str, str]]] = {}
    for node_id in nodes:
        fragment = emps_raw.get(node_id, "")
        employee_tables[node_id] = _parse_emp_table(fragment if isinstance(fragment, str) else "")

    # Direct rows = own table minus all rows rolled up from immediate children.
    direct_rows: Dict[str, Set[Tuple[str, str, str]]] = {}
    for node_id, node in nodes.items():
        child_rows: Set[Tuple[str, str, str]] = set()
        for child_id in node.children:
            child_rows |= employee_tables.get(child_id, set())
        direct_rows[node_id] = employee_tables.get(node_id, set()) - child_rows

    emp_search_raw = variables.get("EMP_SEARCH")
    use_emp_search = isinstance(emp_search_raw, dict) and len(emp_search_raw) > 0

    raw_occurrences: List[RawOccurrence] = []
    es_names_by_node: Dict[str, Set[str]] = defaultdict(set)
    all_es_names: Set[str] = set()

    if use_emp_search:
        ancestors = _strict_ancestor_map(nodes)
        for raw_name, raw_ids in emp_search_raw.items():  # type: ignore[union-attr]
            name = _clean_name(raw_name)
            if not name or not isinstance(raw_ids, list):
                continue
            all_es_names.add(name)
            ids: List[str] = []
            seen_ids: Set[str] = set()
            for candidate in raw_ids:
                candidate_id = _clean_text(candidate)
                if candidate_id in nodes and candidate_id not in seen_ids:
                    seen_ids.add(candidate_id)
                    ids.append(candidate_id)
            if not ids:
                continue
            # Keep only the deepest nodes for this name: ancestors are roll-up
            # artifacts, while deepest nodes are the direct owning departments.
            deepest = [
                node_id
                for node_id in ids
                if not any(node_id in ancestors.get(other, set()) for other in ids if other != node_id)
            ]
            for node_id in deepest:
                es_names_by_node[node_id].add(name)

        for node_id in sorted(nodes):
            details_by_name: Dict[str, Set[Tuple[str, str]]] = defaultdict(set)
            for name, dept, job in direct_rows[node_id]:
                details_by_name[name].add((dept, job))

            for name in sorted(es_names_by_node.get(node_id, set())):
                details = sorted(details_by_name.get(name, set()))
                if details:
                    for dept, job in details:
                        raw_occurrences.append(RawOccurrence(node_id, name, dept, job, False))
                else:
                    fallback = sorted(
                        {(dept, job) for (row_name, dept, job) in employee_tables.get(node_id, set()) if row_name == name}
                    )
                    if fallback:
                        for dept, job in fallback:
                            raw_occurrences.append(RawOccurrence(node_id, name, dept, job, False))
                    else:
                        raw_occurrences.append(RawOccurrence(node_id, name, "", "", True))

            # Defensive fallback for partial/absent EMP_SEARCH entries: keep a
            # direct row when its name never appears in EMP_SEARCH at all.
            for name, dept, job in sorted(direct_rows[node_id]):
                if name not in all_es_names:
                    raw_occurrences.append(RawOccurrence(node_id, name, dept, job, False))
    else:
        for node_id in sorted(nodes):
            for name, dept, job in sorted(direct_rows[node_id]):
                raw_occurrences.append(RawOccurrence(node_id, name, dept, job, False))

    raw_nodes_with_staff: Dict[str, int] = defaultdict(int)
    for occurrence in raw_occurrences:
        raw_nodes_with_staff[occurrence.node_id] += 1

    # Collapse exact cross-node duplicate people (dual-role rows). The employee
    # is deterministically assigned to the shallower node (then node id).
    # Unknown-detail occurrences are keyed by node too so same-name employees in
    # different departments remain distinct.
    chosen: Dict[Tuple[str, ...], RawOccurrence] = {}
    deduped = 0
    dedupe_pairs: Set[Tuple[str, str]] = set()
    for occurrence in raw_occurrences:
        if occurrence.dept or occurrence.job:
            key: Tuple[str, ...] = (occurrence.name, occurrence.dept, occurrence.job)
        else:
            key = ("__missing__", occurrence.node_id, occurrence.name)
        previous = chosen.get(key)
        if previous is None:
            chosen[key] = occurrence
            continue
        if previous.node_id == occurrence.node_id:
            # Same node + identical row already represented.
            continue
        deduped += 1
        dedupe_pairs.add(tuple(sorted((previous.node_id, occurrence.node_id))))
        prev_rank = (nodes[previous.node_id].depth, previous.node_id)
        new_rank = (nodes[occurrence.node_id].depth, occurrence.node_id)
        if new_rank < prev_rank:
            chosen[key] = occurrence

    occurrences_by_node: Dict[str, List[RawOccurrence]] = defaultdict(list)
    for occurrence in chosen.values():
        occurrences_by_node[occurrence.node_id].append(occurrence)

    return OrgModel(
        nodes=nodes,
        top_segments=top_segments,
        occurrences_by_node=dict(occurrences_by_node),
        raw_nodes_with_staff=dict(raw_nodes_with_staff),
        deduped_occurrences=deduped,
        dedupe_node_pairs=sorted(dedupe_pairs),
        have_employee_search=use_emp_search,
    )


# ---------------------------------------------------------------------------
# Planning teams and users
# ---------------------------------------------------------------------------


@dataclass
class UserPlan:
    node_id: str
    username: str
    display_name: str
    name: str
    dept: str
    job: str
    detail_missing: bool


@dataclass
class TeamPlan:
    node_id: str
    code: str
    name: str
    description: str
    users: List[UserPlan] = field(default_factory=list)
    package_ids: List[int] = field(default_factory=list)


@dataclass
class SegmentStat:
    node_id: str
    name: str
    declared: int
    teams: int
    users: int


@dataclass
class UnresolvedStat:
    node_id: str
    node_name: str
    declared_direct: int
    detected: int

    @property
    def missing(self) -> int:
        return self.declared_direct - self.detected


@dataclass
class PlanStats:
    node_count: int
    declared_total: int
    segments: List[SegmentStat]
    missing_detail_users: int
    deduped_occurrences: int
    dedupe_node_pairs: List[Tuple[str, str]]
    unresolved: List[UnresolvedStat]
    overlap_only_nodes: List[Tuple[str, int]]
    max_username_len: int
    max_display_name_len: int
    max_team_name_len: int
    max_team_code_len: int
    sample_usernames: List[str]
    validation_ok: bool = True


@dataclass
class ImportPlan:
    model: OrgModel
    teams: List[TeamPlan]
    stats: PlanStats


def _ascii_slug(value: str) -> str:
    slug = re.sub(r"[^A-Za-z0-9_-]", "_", value)
    slug = re.sub(r"_+", "_", slug).strip("_")
    return slug


def _short_ref(node_id: str) -> str:
    if len(node_id) <= 40:
        return node_id
    digest = hashlib.sha1(node_id.encode("utf-8")).hexdigest()[:8]
    slug = _ascii_slug(node_id)[:20] or "node"
    return f"{slug}-{digest}"


def _truncate_text(text: str, limit: int) -> str:
    if limit <= 0:
        return ""
    if len(text) <= limit:
        return text
    if limit == 1:
        return "…"
    return text[: limit - 1] + "…"


def _compose_team_name(base: str, suffix: str, extra: str = "") -> str:
    tail = suffix + extra
    text = base + tail
    if len(text) <= MAX_TEAM_NAME_LEN:
        return text
    room = MAX_TEAM_NAME_LEN - len(tail)
    if room <= 0:
        return _truncate_text(tail or text, MAX_TEAM_NAME_LEN)
    if room == 1:
        return "…" + tail
    return base[: room - 1] + "…" + tail


def _plan_team_code(node_id: str, used: Set[str]) -> str:
    slug = _ascii_slug(node_id) or "node"
    candidate = f"oa-{slug}"
    if len(candidate) <= MAX_TEAM_CODE_LEN and candidate not in used:
        return candidate
    digest = hashlib.sha1(node_id.encode("utf-8")).hexdigest()[:10]
    tail = f"-{digest}"
    room = MAX_TEAM_CODE_LEN - len("oa-") - len(tail)
    candidate = f"oa-{slug[:max(1, room)]}{tail}"
    counter = 2
    while candidate in used:
        suffix = f"-{counter}"
        tail2 = tail + suffix
        room = MAX_TEAM_CODE_LEN - len("oa-") - len(tail2)
        candidate = f"oa-{slug[:max(1, room)]}{tail2}"
        counter += 1
    return candidate


def _plan_username(node_id: str, sequence: int, used: Set[str]) -> str:
    slug = _ascii_slug(node_id) or "node"
    seq = f"{sequence:03d}"
    candidate = f"oa-{slug}-{seq}"
    if len(candidate) <= MAX_USERNAME_LEN and candidate not in used:
        return candidate
    digest = hashlib.sha1(node_id.encode("utf-8")).hexdigest()[:8]
    tail = f"-{digest}-{seq}"
    room = MAX_USERNAME_LEN - len("oa-") - len(tail)
    candidate = f"oa-{slug[:max(1, room)]}{tail}"
    counter = 2
    while candidate in used:
        suffix = f"-{counter}"
        tail2 = f"-{digest}-{suffix}-{seq}"
        room = MAX_USERNAME_LEN - len("oa-") - len(tail2)
        candidate = f"oa-{slug[:max(1, room)]}{tail2}"
        counter += 1
    return candidate


def _segment_for_node(node: OrgNode, nodes: Dict[str, OrgNode]) -> str:
    cursor = node
    seen: Set[str] = set()
    while cursor.parent and cursor.parent in nodes and cursor.parent not in seen:
        seen.add(cursor.parent)
        cursor = nodes[cursor.parent]
    return cursor.node_id


def _expected_direct_count(node_id: str, nodes: Dict[str, OrgNode]) -> int:
    node = nodes[node_id]
    if node.children:
        return node.count - sum(nodes[child].count for child in node.children if child in nodes)
    return node.count


def build_plan(model: OrgModel, reserved_names: Optional[Set[str]] = None) -> ImportPlan:
    reserved = reserved_names or set()
    nodes = model.nodes
    team_nodes = sorted(
        [node_id for node_id, occs in model.occurrences_by_node.items() if occs],
        key=lambda nid: (" / ".join(nodes[nid].path_names), nid),
    )

    used_team_names: Set[str] = set()
    used_team_codes: Set[str] = set()
    used_usernames: Set[str] = set()
    planned: Dict[str, TeamPlan] = {}

    for node_id in team_nodes:
        node = nodes[node_id]
        base_path = " / ".join(node.path_names)
        suffix = "（直属）" if node.children else ""
        candidate = _compose_team_name(base_path, suffix)
        if candidate in used_team_names or candidate in reserved:
            extra = f" ({_short_ref(node_id)})"
            candidate = _compose_team_name(base_path, suffix, extra)
            counter = 2
            while candidate in used_team_names or candidate in reserved:
                extra = f" ({_short_ref(node_id)}-{counter})"
                candidate = _compose_team_name(base_path, suffix, extra)
                counter += 1
        used_team_names.add(candidate)

        code = _plan_team_code(node_id, used_team_codes)
        used_team_codes.add(code)

        occurrences = sorted(
            model.occurrences_by_node[node_id],
            key=lambda o: (o.name, o.job, o.dept, o.detail_missing),
        )
        user_plans: List[UserPlan] = []
        for seq, occurrence in enumerate(occurrences, start=1):
            username = _plan_username(node_id, seq, used_usernames)
            used_usernames.add(username)
            if occurrence.job:
                display_name = f"{occurrence.name}（{occurrence.job}）"
            else:
                display_name = occurrence.name
            display_name = _truncate_text(display_name, MAX_DISPLAY_NAME_LEN)
            user_plans.append(
                UserPlan(
                    node_id=node_id,
                    username=username,
                    display_name=display_name,
                    name=occurrence.name,
                    dept=occurrence.dept,
                    job=occurrence.job,
                    detail_missing=occurrence.detail_missing,
                )
            )

        planned[node_id] = TeamPlan(
            node_id=node_id,
            code=code,
            name=candidate,
            description=f"OA 组织节点 {node_id}（直属 {len(user_plans)} 人）",
            users=user_plans,
            package_ids=[],
        )

    teams = [planned[node_id] for node_id in team_nodes]

    # Segment-level reconciliation.
    segment_teams: Dict[str, int] = defaultdict(int)
    segment_users: Dict[str, int] = defaultdict(int)
    for team in teams:
        seg_id = _segment_for_node(nodes[team.node_id], nodes)
        segment_teams[seg_id] += 1
        segment_users[seg_id] += len(team.users)

    segments: List[SegmentStat] = []
    seen_segments: Set[str] = set()
    for segment in model.top_segments:
        seg_id = segment["id"]
        if seg_id in seen_segments:
            continue
        seen_segments.add(seg_id)
        segments.append(
            SegmentStat(
                node_id=seg_id,
                name=segment["name"],
                declared=segment["declared"],
                teams=segment_teams.get(seg_id, 0),
                users=segment_users.get(seg_id, 0),
            )
        )
    # Any personnel under a top segment missing from KIDS root info.
    for seg_id in sorted(set(segment_teams) - seen_segments):
        segments.append(
            SegmentStat(
                node_id=seg_id,
                name=nodes[seg_id].name,
                declared=0,
                teams=segment_teams.get(seg_id, 0),
                users=segment_users.get(seg_id, 0),
            )
        )

    assigned_nodes = {team.node_id for team in teams}
    overlap_only: List[Tuple[str, int]] = []
    unresolved: List[UnresolvedStat] = []
    for node_id in sorted(nodes):
        detected = model.raw_nodes_with_staff.get(node_id, 0)
        if detected and node_id not in assigned_nodes:
            overlap_only.append((node_id, detected))
        expected = _expected_direct_count(node_id, nodes)
        if expected > 0 and detected < expected:
            unresolved.append(
                UnresolvedStat(
                    node_id=node_id,
                    node_name=nodes[node_id].name,
                    declared_direct=expected,
                    detected=detected,
                )
            )

    all_users = [user for team in teams for user in team.users]
    stats = PlanStats(
        node_count=len(nodes),
        declared_total=sum(seg["declared"] for seg in model.top_segments),
        segments=segments,
        missing_detail_users=sum(1 for user in all_users if user.detail_missing),
        deduped_occurrences=model.deduped_occurrences,
        dedupe_node_pairs=model.dedupe_node_pairs,
        unresolved=unresolved,
        overlap_only_nodes=overlap_only,
        max_username_len=max((len(u.username) for u in all_users), default=0),
        max_display_name_len=max((len(u.display_name) for u in all_users), default=0),
        max_team_name_len=max((len(t.name) for t in teams), default=0),
        max_team_code_len=max((len(t.code) for t in teams), default=0),
        sample_usernames=sorted(u.username for u in all_users)[:3],
    )
    plan = ImportPlan(model=model, teams=teams, stats=stats)
    validate_plan(plan)
    return plan


def validate_plan(plan: ImportPlan) -> None:
    errors: List[str] = []
    team_codes: Set[str] = set()
    team_names: Set[str] = set()
    node_ids = set(plan.model.nodes)
    for team in plan.teams:
        if not team.code or len(team.code) > MAX_TEAM_CODE_LEN or not ASCII_ID_RE.match(team.code):
            errors.append(f"invalid team code for node {team.node_id}")
        if team.code in team_codes:
            errors.append(f"duplicate team code {team.code}")
        team_codes.add(team.code)
        if not team.name or len(team.name) > MAX_TEAM_NAME_LEN:
            errors.append(f"invalid team name length for node {team.node_id}")
        if team.name in team_names:
            errors.append(f"duplicate team name for node {team.node_id}")
        team_names.add(team.name)
        if team.package_ids:
            errors.append(f"team {team.code} must not bind model packages")
        if not team.users:
            errors.append(f"team {team.code} has no users")
        if team.node_id not in node_ids:
            errors.append(f"team {team.code} references unknown node")

    usernames: Set[str] = set()
    for team in plan.teams:
        for user in team.users:
            if not user.username or len(user.username) > MAX_USERNAME_LEN or not ASCII_ID_RE.match(user.username):
                errors.append(f"invalid username for node {user.node_id}")
            if user.username in usernames:
                errors.append(f"duplicate username {user.username}")
            usernames.add(user.username)
            if not user.display_name or len(user.display_name) > MAX_DISPLAY_NAME_LEN:
                errors.append(f"invalid displayName length for username {user.username}")

    if errors:
        raise OrgChartError("Plan validation failed: " + "; ".join(errors[:10]))


def format_dry_run(plan: ImportPlan) -> str:
    stats = plan.stats
    total_users = sum(len(team.users) for team in plan.teams)
    delta = total_users - stats.declared_total
    lines: List[str] = []
    lines.append("[DRY RUN] No HTTP requests were made.")
    lines.append(f"Org nodes parsed: {stats.node_count}")
    lines.append(f"Teams planned: {len(plan.teams)}")
    lines.append(f"Users planned: {total_users}")
    lines.append(f"Declared total (KIDS): {stats.declared_total}")
    lines.append(f"Extracted unique: {total_users} (delta {delta:+d})")
    lines.append("Per top-level segment:")
    for seg in stats.segments:
        seg_delta = seg.users - seg.declared
        lines.append(
            f"  - {seg.name} ({seg.node_id}): teams={seg.teams}, users={seg.users}, "
            f"declared={seg.declared}, delta={seg_delta:+d}"
        )
    lines.append("Reconciliation / anomalies:")
    if stats.deduped_occurrences:
        pairs = ", ".join(f"{a}<->{b}" for a, b in stats.dedupe_node_pairs)
        lines.append(
            f"  - cross-node duplicate (dual-role) occurrences collapsed: "
            f"{stats.deduped_occurrences} ({pairs}); assigned to shallower node"
        )
    if stats.overlap_only_nodes:
        detail = ", ".join(f"{node_id} ({count})" for node_id, count in stats.overlap_only_nodes)
        lines.append(f"  - nodes whose staff fully overlap another node (no empty team created): {detail}")
    if stats.unresolved:
        detail = ", ".join(
            f"{item.node_id} ({item.node_name}): declared direct={item.declared_direct}, "
            f"unique detected={item.detected}, missing={item.missing}"
            for item in stats.unresolved
        )
        lines.append(
            f"  - same-node duplicate-name deficit (EMP_SEARCH is name-keyed and EMPS tables "
            f"may be truncated at 80 rows): {detail}"
        )
    if not stats.deduped_occurrences and not stats.overlap_only_nodes and not stats.unresolved:
        lines.append("  - none")
    lines.append("Structural stats (no employee PII):")
    lines.append(
        f"  - max lengths: username={stats.max_username_len}/{MAX_USERNAME_LEN}, "
        f"displayName={stats.max_display_name_len}/{MAX_DISPLAY_NAME_LEN}, "
        f"teamName={stats.max_team_name_len}/{MAX_TEAM_NAME_LEN}, "
        f"teamCode={stats.max_team_code_len}/{MAX_TEAM_CODE_LEN}"
    )
    lines.append(
        f"  - users recovered via EMP_SEARCH without job detail: {stats.missing_detail_users}"
    )
    if stats.sample_usernames:
        lines.append("  - sample usernames: " + ", ".join(stats.sample_usernames))
    lines.append("  - model packages bound: 0 (packageIds=[] on every team)")
    lines.append("  - Virtual Key API calls: 0")
    lines.append("Validation: OK (unique/ASCII team codes, unique team names, unique usernames, all length limits satisfied)")
    return "\n".join(lines)


# ---------------------------------------------------------------------------
# HTTP client
# ---------------------------------------------------------------------------


def _strip_env_value(value: str) -> str:
    value = value.strip()
    if len(value) >= 2 and value[0] == value[-1] and value[0] in ("'", '"'):
        return value[1:-1]
    return value


def read_env_file(path: Optional[str]) -> Dict[str, str]:
    values: Dict[str, str] = {}
    if not path:
        return values
    try:
        with open(path, "r", encoding="utf-8", errors="replace") as handle:
            for raw_line in handle:
                line = raw_line.strip()
                if not line or line.startswith("#"):
                    continue
                if line.startswith("export "):
                    line = line[len("export ") :].strip()
                if "=" not in line:
                    continue
                key, value = line.split("=", 1)
                key = key.strip()
                if key:
                    values[key] = _strip_env_value(value)
    except OSError as exc:
        raise OrgChartError(f"Unable to read env file {path!r}: {exc}") from exc
    return values


def _resolve_setting(env_file: Dict[str, str], primary: str, legacy: str) -> str:
    if os.environ.get(primary):
        return os.environ[primary]
    if os.environ.get(legacy):
        return os.environ[legacy]
    if env_file.get(primary):
        return env_file[primary]
    return env_file.get(legacy, "")


def load_credentials(env_file: Optional[str]) -> Tuple[str, str]:
    file_values = read_env_file(env_file)
    username = _resolve_setting(file_values, ENV_USERNAME, LEGACY_ENV_USERNAME)
    password = _resolve_setting(file_values, ENV_PASSWORD, LEGACY_ENV_PASSWORD)
    return username, password


def _unwrap_envelope(payload: Any) -> Any:
    if isinstance(payload, dict) and "success" in payload:
        if payload.get("success") is not True:
            message = payload.get("message") or payload.get("error") or "API returned success=false"
            raise ApiError(str(message))
        return payload.get("data")
    return payload


class ApiClient:
    def __init__(self, base_url: str, timeout: int, retries: int) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout
        self.retries = max(0, retries)
        self.token: str = ""

    def _sleep_backoff(self, attempt: int) -> None:
        delay = min(RETRY_BASE_DELAY * (2 ** attempt), RETRY_MAX_DELAY)
        time.sleep(delay)

    def request(
        self,
        method: str,
        path: str,
        body: Optional[Dict[str, Any]] = None,
        auth: bool = True,
    ) -> Any:
        lowered = path.lower()
        if "/keys" in lowered or lowered.endswith("keys"):
            raise RuntimeError("Virtual Key endpoints are forbidden for this importer")
        url = self.base_url + path
        data: Optional[bytes] = None
        headers = {"Accept": "application/json"}
        if body is not None:
            data = json.dumps(body, ensure_ascii=False).encode("utf-8")
            headers["Content-Type"] = "application/json"
        if auth and self.token:
            headers["Authorization"] = f"Bearer {self.token}"

        attempts = self.retries + 1
        last_error: Optional[Exception] = None
        for attempt in range(attempts):
            request = urllib.request.Request(url, data=data, headers=headers, method=method)
            try:
                with urllib.request.urlopen(request, timeout=self.timeout) as response:
                    raw = response.read()
                    if not raw:
                        return None
                    try:
                        return json.loads(raw.decode("utf-8"))
                    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
                        raise ApiError(f"Invalid JSON response from {method} {path}") from exc
            except urllib.error.HTTPError as exc:
                status = exc.code
                try:
                    exc.read()
                except Exception:
                    pass
                retryable = status >= 500 or status == 429
                if retryable and attempt < attempts - 1:
                    self._sleep_backoff(attempt)
                    continue
                raise ApiError(f"{method} {path} failed with HTTP {status}", status=status) from exc
            except (urllib.error.URLError, socket.timeout, TimeoutError, ConnectionError, OSError) as exc:
                last_error = exc
                if attempt < attempts - 1:
                    self._sleep_backoff(attempt)
                    continue
                raise ApiError(f"{method} {path} failed after {attempts} attempts: {exc}") from exc
        raise ApiError(f"{method} {path} failed: {last_error}")

    def login(self, username: str, password: str) -> None:
        payload = _unwrap_envelope(
            self.request(
                "POST",
                "/auth/login",
                {"username": username, "password": password},
                auth=False,
            )
        )
        if not isinstance(payload, dict):
            raise ApiError("Login response missing data")
        token = payload.get("accessToken") or payload.get("access_token")
        if not isinstance(token, str) or not token:
            raise ApiError("Login response missing accessToken")
        self.token = token

    def list_items(self, resource: str) -> List[Dict[str, Any]]:
        if resource not in ("teams", "users"):
            raise RuntimeError("Unsupported resource")
        payload = _unwrap_envelope(self.request("GET", f"/{resource}"))
        if isinstance(payload, dict):
            items = payload.get("items")
        elif isinstance(payload, list):
            items = payload
        else:
            items = None
        if not isinstance(items, list):
            raise ApiError(f"GET /{resource} response missing data.items")
        return [item for item in items if isinstance(item, dict)]


def _extract_id(payload: Any, wrapper_key: Optional[str] = None) -> int:
    if wrapper_key and isinstance(payload, dict) and isinstance(payload.get(wrapper_key), dict):
        payload = payload[wrapper_key]
    if isinstance(payload, dict) and payload.get("id") is not None:
        try:
            return int(payload["id"])
        except (TypeError, ValueError):
            pass
    raise ApiError("API response did not include a numeric id")


def _coerce_team_id(value: Any) -> Optional[int]:
    if value is None:
        return None
    try:
        return int(value)
    except (TypeError, ValueError):
        return None


# ---------------------------------------------------------------------------
# Import execution
# ---------------------------------------------------------------------------


@dataclass
class SyncResult:
    created: int = 0
    updated: int = 0
    skipped: int = 0
    failed: int = 0
    errors: List[str] = field(default_factory=list)


def execute_import(
    client: ApiClient,
    plan: ImportPlan,
    existing_teams: List[Dict[str, Any]],
    existing_users: List[Dict[str, Any]],
    team_workers: int = DEFAULT_TEAM_WORKERS,
    user_workers: int = DEFAULT_USER_WORKERS,
) -> Tuple[SyncResult, SyncResult]:
    teams_by_code: Dict[str, Dict[str, Any]] = {}
    teams_by_name: Dict[str, Dict[str, Any]] = {}
    for team in existing_teams:
        code = str(team.get("code", ""))
        name = str(team.get("name", ""))
        if code:
            teams_by_code[code] = team
        if name:
            teams_by_name[name] = team

    users_by_username: Dict[str, Dict[str, Any]] = {}
    for user in existing_users:
        username = str(user.get("username", ""))
        if username:
            users_by_username[username] = user

    team_result = SyncResult()
    team_ids: Dict[str, int] = {}

    def sync_team(team: TeamPlan) -> Tuple[str, str, Optional[int], Optional[str]]:
        existing = teams_by_code.get(team.code)
        try:
            if existing is not None:
                team_id = int(existing.get("id"))
                if existing.get("name") == team.name and existing.get("description") == team.description:
                    return ("skipped", team.node_id, team_id, None)
                payload = _unwrap_envelope(
                    client.request(
                        "PUT",
                        f"/teams/{team_id}",
                        {"name": team.name, "description": team.description, "isActive": True},
                    )
                )
                new_id = _extract_id(payload, "team")
                return ("updated", team.node_id, new_id, None)
            conflict = teams_by_name.get(team.name)
            if conflict is not None and str(conflict.get("code", "")) != team.code:
                return (
                    "failed",
                    team.node_id,
                    None,
                    f"team name conflict for {team.code}",
                )
            payload = _unwrap_envelope(
                client.request(
                    "POST",
                    "/teams",
                    {
                        "code": team.code,
                        "name": team.name,
                        "description": team.description,
                        "packageIds": [],
                        "isActive": True,
                    },
                )
            )
            new_id = _extract_id(payload, "team")
            return ("created", team.node_id, new_id, None)
        except Exception as exc:
            return ("failed", team.node_id, None, f"team {team.code}: {exc}")

    with concurrent.futures.ThreadPoolExecutor(max_workers=max(1, team_workers)) as executor:
        futures = [executor.submit(sync_team, team) for team in plan.teams]
        for future in concurrent.futures.as_completed(futures):
            status, node_id, team_id, error = future.result()
            if status == "created":
                team_result.created += 1
            elif status == "updated":
                team_result.updated += 1
            elif status == "skipped":
                team_result.skipped += 1
            else:
                team_result.failed += 1
            if error:
                team_result.errors.append(error)
            if team_id is not None:
                team_ids[node_id] = team_id

    user_result = SyncResult()
    all_users = [(team.node_id, user) for team in plan.teams for user in team.users]

    def sync_user(node_id: str, user: UserPlan) -> Tuple[str, Optional[str]]:
        team_id = team_ids.get(node_id)
        if team_id is None:
            return ("failed", f"user {user.username}: team {node_id} unavailable")
        existing = users_by_username.get(user.username)
        try:
            if existing is not None:
                existing_id = int(existing.get("id"))
                if (
                    existing.get("displayName") == user.display_name
                    and _coerce_team_id(existing.get("teamId")) == team_id
                ):
                    return ("skipped", None)
                _unwrap_envelope(
                    client.request(
                        "PUT",
                        f"/users/{existing_id}",
                        {
                            "displayName": user.display_name,
                            "email": "",
                            "teamId": team_id,
                            "isActive": True,
                        },
                    )
                )
                return ("updated", None)
            _unwrap_envelope(
                client.request(
                    "POST",
                    "/users",
                    {
                        "username": user.username,
                        "displayName": user.display_name,
                        "email": "",
                        "teamId": team_id,
                        "isActive": True,
                    },
                )
            )
            return ("created", None)
        except Exception as exc:
            return ("failed", f"user {user.username}: {exc}")

    with concurrent.futures.ThreadPoolExecutor(max_workers=max(1, user_workers)) as executor:
        futures = [executor.submit(sync_user, node_id, user) for node_id, user in all_users]
        for future in concurrent.futures.as_completed(futures):
            status, error = future.result()
            if status == "created":
                user_result.created += 1
            elif status == "updated":
                user_result.updated += 1
            elif status == "skipped":
                user_result.skipped += 1
            else:
                user_result.failed += 1
            if error:
                user_result.errors.append(error)

    return team_result, user_result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------


def _build_arg_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Import OA org-chart HTML into llm-gateway teams and users (no Virtual Keys created)."
    )
    parser.add_argument("--html", required=True, help="Path to the OA org-chart HTML export")
    parser.add_argument("--api-url", default=DEFAULT_API_URL, help=f"llm-gateway API base URL (default: {DEFAULT_API_URL})")
    parser.add_argument("--env-file", default=None, help="Optional .env file with admin credentials")
    parser.add_argument("--dry-run", action="store_true", help="Parse and validate only; make zero HTTP calls")
    parser.add_argument("--team-workers", type=int, default=DEFAULT_TEAM_WORKERS, help="Team sync worker threads")
    parser.add_argument("--user-workers", type=int, default=DEFAULT_USER_WORKERS, help="User sync worker threads")
    parser.add_argument("--timeout", type=int, default=DEFAULT_TIMEOUT, help="HTTP timeout in seconds")
    parser.add_argument("--retries", type=int, default=DEFAULT_RETRIES, help="Retry attempts for transient errors")
    return parser


def cli(argv: Optional[Sequence[str]] = None) -> int:
    parser = _build_arg_parser()
    args = parser.parse_args(argv)
    if args.team_workers < 1 or args.user_workers < 1:
        print("error: worker counts must be >= 1", file=sys.stderr)
        return 2
    if args.timeout < 1:
        print("error: timeout must be >= 1", file=sys.stderr)
        return 2
    if args.retries < 0:
        print("error: retries must be >= 0", file=sys.stderr)
        return 2

    try:
        model = parse_org_chart(args.html)
        plan = build_plan(model)

        if args.dry_run:
            print(format_dry_run(plan))
            return 0

        username, password = load_credentials(args.env_file)
        if not username or not password:
            raise OrgChartError(
                f"Missing admin credentials: set {ENV_USERNAME}/{ENV_PASSWORD} "
                f"(or legacy {LEGACY_ENV_USERNAME}/{LEGACY_ENV_PASSWORD}) or use --env-file"
            )

        client = ApiClient(args.api_url, args.timeout, args.retries)
        client.login(username, password)
        existing_teams = client.list_items("teams")
        existing_users = client.list_items("users")

        planned_codes = {team.code for team in plan.teams}
        reserved_names = {
            str(team.get("name", ""))
            for team in existing_teams
            if str(team.get("name", "")) and str(team.get("code", "")) not in planned_codes
        }
        if reserved_names:
            plan = build_plan(model, reserved_names)

        team_result, user_result = execute_import(
            client,
            plan,
            existing_teams=existing_teams,
            existing_users=existing_users,
            team_workers=args.team_workers,
            user_workers=args.user_workers,
        )

        print(
            f"[IMPORT] teams: created={team_result.created} updated={team_result.updated} "
            f"skipped={team_result.skipped} failed={team_result.failed}"
        )
        print(
            f"[IMPORT] users: created={user_result.created} updated={user_result.updated} "
            f"skipped={user_result.skipped} failed={user_result.failed}"
        )
        print("[IMPORT] model packages bound: 0; Virtual Key API calls: 0")
        errors = team_result.errors + user_result.errors
        if errors:
            for message in errors[:10]:
                print(f"[IMPORT][ERROR] {message}", file=sys.stderr)
            if len(errors) > 10:
                print(f"[IMPORT][ERROR] ... and {len(errors) - 10} more", file=sys.stderr)
            return 1
        return 0
    except OrgChartError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1
    except ApiError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1


def main() -> None:
    sys.exit(cli())


if __name__ == "__main__":
    main()
