#!/usr/bin/env python3
"""Zero-cost mock upstream LLM service for llm-gateway end-to-end verification.

Uses only the Python standard library (no third-party pip dependencies).
Listens on 0.0.0.0:18091 (override with MOCK_LLM_HOST / MOCK_LLM_PORT).

Supported endpoints:
  GET  /health
  GET  /v1/models
  POST /v1/chat/completions   (OpenAI Chat Completions, stream + non-stream)
  POST /v1/responses          (OpenAI Responses API, stream + non-stream)
  POST /v1/messages           (Anthropic Messages API, stream + non-stream)
"""

from __future__ import annotations

import json
import os
import sys
import time
import traceback
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

HOST = os.environ.get("MOCK_LLM_HOST", "0.0.0.0")
PORT = int(os.environ.get("MOCK_LLM_PORT", "18091"))

MODELS = ["model-a", "model-b", "model-c", "model-d"]


# ---------------------------------------------------------------------------
# Token accounting helpers
# ---------------------------------------------------------------------------

def estimate_tokens(text):
    """Rough but realistic token estimate (~4 chars per token)."""
    if not text:
        return 0
    return max(1, (len(text) + 3) // 4)


def content_to_text(content):
    """Flatten string / list-of-blocks / dict content into plain text."""
    if content is None:
        return ""
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        parts = []
        for item in content:
            if isinstance(item, str):
                parts.append(item)
            elif isinstance(item, dict):
                text = item.get("text")
                if not isinstance(text, str):
                    text = item.get("content")
                if isinstance(text, str):
                    parts.append(text)
                else:
                    parts.append(json.dumps(item, ensure_ascii=False))
            else:
                parts.append(str(item))
        return "\n".join(parts)
    if isinstance(content, dict):
        for key in ("text", "content", "input_text", "output_text"):
            value = content.get(key)
            if isinstance(value, str):
                return value
        return json.dumps(content, ensure_ascii=False)
    return str(content)


def _responses_input_text(body):
    """Extract user text from OpenAI Responses API `input` field."""
    inp = body.get("input")
    if isinstance(inp, str):
        return inp
    if not isinstance(inp, list):
        return ""
    texts = []
    for item in inp:
        if isinstance(item, str):
            texts.append(item)
        elif isinstance(item, dict):
            role = str(item.get("role") or "").lower()
            if role == "user":
                texts.append(content_to_text(item.get("content")))
            elif item.get("type") in ("input_text", "text"):
                texts.append(content_to_text(item.get("text") or item.get("content")))
    return "\n".join(t for t in texts if t)


def _tool_name(tools):
    if not isinstance(tools, list):
        return "mock_tool"
    for tool in tools:
        if not isinstance(tool, dict):
            continue
        fn = tool.get("function")
        if isinstance(fn, dict) and fn.get("name"):
            return str(fn["name"])
        if tool.get("name"):
            return str(tool["name"])
    return "mock_tool"


def analyze_request(body, kind):
    """Collect prompt metadata, detect tool intent, and compute token estimates."""
    model = str(body.get("model") or "model-a")
    messages = body.get("messages")
    if not isinstance(messages, list):
        messages = []

    system_texts = []
    for msg in messages:
        if isinstance(msg, dict) and str(msg.get("role") or "").lower() in ("system", "developer"):
            system_texts.append(content_to_text(msg.get("content")))

    if kind == "anthropic":
        sys_val = body.get("system")
        if sys_val:
            system_texts.append(content_to_text(sys_val))
    if body.get("instructions"):
        system_texts.append(content_to_text(body.get("instructions")))
    if kind == "responses":
        inp = body.get("input")
        if isinstance(inp, list):
            for item in inp:
                if isinstance(item, dict) and str(item.get("role") or "").lower() in ("system", "developer"):
                    system_texts.append(content_to_text(item.get("content")))

    system_text = "\n".join(t for t in system_texts if t)

    last_user = ""
    for msg in reversed(messages):
        if isinstance(msg, dict) and str(msg.get("role") or "").lower() == "user":
            last_user = content_to_text(msg.get("content"))
            break
    if not last_user and kind == "responses":
        last_user = _responses_input_text(body)

    tools = body.get("tools")
    if not isinstance(tools, list):
        tools = []

    tool_intent = bool(tools) and "tool" in last_user.lower()

    prompt_parts = []
    if system_text:
        prompt_parts.append(system_text)
    for msg in messages:
        prompt_parts.append(json.dumps(msg, ensure_ascii=False))
    if kind == "responses" and body.get("input") is not None:
        prompt_parts.append(json.dumps(body.get("input"), ensure_ascii=False))
    if body.get("instructions"):
        prompt_parts.append(str(body.get("instructions")))
    if tools:
        prompt_parts.append(json.dumps(tools, ensure_ascii=False))

    prompt_tokens = max(
        1,
        estimate_tokens("\n".join(prompt_parts)) + 3 * len(messages) + 2 * len(tools),
    )

    raw_body = json.dumps(body, ensure_ascii=False)
    cache_marker = (
        "cache_control" in raw_body
        or body.get("cache") is True
        or "cache" in str(body.get("metadata") or "").lower()
    )
    if len(system_text) >= 300 or cache_marker:
        cached_ratio = 0.8
    elif prompt_tokens >= 64:
        cached_ratio = 0.2
    else:
        cached_ratio = 0.0

    if cached_ratio > 0:
        cached_tokens = max(1, int(prompt_tokens * cached_ratio))
        cached_tokens = min(cached_tokens, prompt_tokens)
    else:
        cached_tokens = 0

    last_clean = " ".join(last_user.split())[:160]
    answer = (
        f"[mock-llm:{model}] OK. Received {len(messages) or 1} message(s). "
        f"Echo: {last_clean or 'hello'}"
    )
    tool_args = {"query": (last_user or "mock tool invocation")[:200], "model": model}

    return {
        "kind": kind,
        "model": model,
        "messages": messages,
        "last_user": last_user,
        "system_text": system_text,
        "tools": tools,
        "tool_intent": tool_intent,
        "tool_name": _tool_name(tools),
        "tool_args": tool_args,
        "answer": answer,
        "prompt_tokens": prompt_tokens,
        "cached_tokens": cached_tokens,
    }


def openai_usage(prompt_tokens, cached_tokens, completion_tokens):
    return {
        "prompt_tokens": prompt_tokens,
        "completion_tokens": completion_tokens,
        "total_tokens": prompt_tokens + completion_tokens,
        "prompt_tokens_details": {"cached_tokens": cached_tokens},
        "completion_tokens_details": {"reasoning_tokens": 0},
    }


def responses_usage(prompt_tokens, cached_tokens, completion_tokens):
    return {
        "input_tokens": prompt_tokens,
        "input_tokens_details": {"cached_tokens": cached_tokens},
        "output_tokens": completion_tokens,
        "output_tokens_details": {"reasoning_tokens": 0},
        "total_tokens": prompt_tokens + completion_tokens,
    }


def anthropic_usage(prompt_tokens, cached_tokens, completion_tokens):
    # Anthropic semantics: input_tokens excludes cache_read tokens.
    return {
        "input_tokens": max(prompt_tokens - cached_tokens, 0),
        "cache_creation_input_tokens": 0,
        "cache_read_input_tokens": cached_tokens,
        "output_tokens": completion_tokens,
    }


def split_text(text, parts=3):
    if not text:
        return [""]
    size = max(1, (len(text) + parts - 1) // parts)
    return [text[i:i + size] for i in range(0, len(text), size)]


# ---------------------------------------------------------------------------
# HTTP handler
# ---------------------------------------------------------------------------

class MockLLMHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "LLMGatewayMockLLM/1.0"

    # -- low-level I/O ---------------------------------------------------

    def log_message(self, fmt, *args):
        sys.stdout.write("[mock-llm] %s - %s\n" % (self.address_string(), fmt % args))
        sys.stdout.flush()

    def _read_body(self):
        transfer_encoding = (self.headers.get("Transfer-Encoding") or "").lower()
        if "chunked" in transfer_encoding:
            chunks = []
            while True:
                line = self.rfile.readline().strip()
                if not line:
                    break
                try:
                    size = int(line.split(b";")[0], 16)
                except ValueError:
                    break
                if size == 0:
                    # Consume trailing CRLF after the terminating chunk.
                    self.rfile.readline()
                    break
                chunks.append(self.rfile.read(size))
                self.rfile.read(2)
            return b"".join(chunks)
        length = int(self.headers.get("Content-Length") or 0)
        if length <= 0:
            return b""
        return self.rfile.read(length)

    def _read_json(self):
        raw = self._read_body()
        if not raw:
            return {}
        return json.loads(raw.decode("utf-8"))

    def _send_json(self, status, obj):
        body = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Access-Control-Allow-Origin", "*")
        self.end_headers()
        self.wfile.write(body)
        self.wfile.flush()

    def _send_error_json(self, status, message, err_type="invalid_request_error"):
        self._send_json(status, {"error": {"message": message, "type": err_type, "code": status}})

    def _start_sse(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-cache, no-transform")
        self.send_header("X-Accel-Buffering", "no")
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Connection", "close")
        self.end_headers()
        self.close_connection = True

    def _write_sse_data(self, obj):
        payload = b"data: " + json.dumps(obj, ensure_ascii=False).encode("utf-8") + b"\n\n"
        self.wfile.write(payload)
        self.wfile.flush()

    def _write_sse_raw(self, text):
        self.wfile.write(text.encode("utf-8"))
        self.wfile.flush()

    def _write_sse_event(self, event, obj):
        payload = "event: %s\ndata: %s\n\n" % (event, json.dumps(obj, ensure_ascii=False))
        self._write_sse_raw(payload)

    # -- routing ---------------------------------------------------------

    def do_OPTIONS(self):
        self.send_response(204)
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Content-Type, Authorization, x-api-key, anthropic-version")
        self.send_header("Content-Length", "0")
        self.end_headers()

    def do_GET(self):
        path = urlsplit(self.path).path.rstrip("/") or "/"
        try:
            if path in ("/health", "/healthz"):
                self._send_json(200, {"status": "ok"})
            elif path == "/v1/models":
                now = int(time.time())
                self._send_json(
                    200,
                    {
                        "object": "list",
                        "data": [
                            {
                                "id": model_id,
                                "object": "model",
                                "created": now,
                                "owned_by": "mock-llm",
                            }
                            for model_id in MODELS
                        ],
                    },
                )
            else:
                self._send_error_json(404, "Not found: %s" % path, "not_found_error")
        except Exception as exc:  # pragma: no cover - defensive
            traceback.print_exc()
            try:
                self._send_error_json(500, str(exc), "server_error")
            except Exception:
                pass

    def do_POST(self):
        path = urlsplit(self.path).path.rstrip("/") or "/"
        try:
            body = self._read_json()
            if path == "/v1/chat/completions":
                self._handle_chat_completions(body)
            elif path == "/v1/responses":
                self._handle_responses(body)
            elif path == "/v1/messages":
                self._handle_anthropic_messages(body)
            else:
                self._send_error_json(404, "Not found: %s" % path, "not_found_error")
        except BrokenPipeError:
            pass
        except Exception as exc:
            traceback.print_exc()
            try:
                self._send_error_json(500, str(exc), "server_error")
            except Exception:
                pass

    # -- OpenAI Chat Completions ----------------------------------------

    def _handle_chat_completions(self, body):
        analysis = analyze_request(body, "chat")
        stream = bool(body.get("stream"))
        model = analysis["model"]
        chat_id = "chatcmpl-" + uuid.uuid4().hex[:24]
        created = int(time.time())

        if analysis["tool_intent"]:
            tool_call_id = "call_" + uuid.uuid4().hex[:24]
            arguments = json.dumps(analysis["tool_args"], ensure_ascii=False)
            completion_tokens = max(1, estimate_tokens(analysis["tool_name"] + arguments))
            usage = openai_usage(
                analysis["prompt_tokens"], analysis["cached_tokens"], completion_tokens
            )
            if not stream:
                self._send_json(
                    200,
                    {
                        "id": chat_id,
                        "object": "chat.completion",
                        "created": created,
                        "model": model,
                        "system_fingerprint": "fp_mock_llm",
                        "choices": [
                            {
                                "index": 0,
                                "message": {
                                    "role": "assistant",
                                    "content": None,
                                    "tool_calls": [
                                        {
                                            "id": tool_call_id,
                                            "type": "function",
                                            "function": {
                                                "name": analysis["tool_name"],
                                                "arguments": arguments,
                                            },
                                        }
                                    ],
                                },
                                "logprobs": None,
                                "finish_reason": "tool_calls",
                            }
                        ],
                        "usage": usage,
                    },
                )
                return

            self._start_sse()

            def chunk(delta, finish_reason=None):
                return {
                    "id": chat_id,
                    "object": "chat.completion.chunk",
                    "created": created,
                    "model": model,
                    "system_fingerprint": "fp_mock_llm",
                    "choices": [
                        {"index": 0, "delta": delta, "logprobs": None, "finish_reason": finish_reason}
                    ],
                }

            self._write_sse_data(chunk({"role": "assistant", "content": ""}))
            self._write_sse_data(
                chunk(
                    {
                        "tool_calls": [
                            {
                                "index": 0,
                                "id": tool_call_id,
                                "type": "function",
                                "function": {
                                    "name": analysis["tool_name"],
                                    "arguments": arguments,
                                },
                            }
                        ]
                    }
                )
            )
            self._write_sse_data(chunk({}, "tool_calls"))
            if self._include_usage(body):
                self._write_sse_data(
                    {
                        "id": chat_id,
                        "object": "chat.completion.chunk",
                        "created": created,
                        "model": model,
                        "system_fingerprint": "fp_mock_llm",
                        "choices": [],
                        "usage": usage,
                    }
                )
            self._write_sse_raw("data: [DONE]\n\n")
            return

        answer = analysis["answer"]
        completion_tokens = max(1, estimate_tokens(answer))
        usage = openai_usage(
            analysis["prompt_tokens"], analysis["cached_tokens"], completion_tokens
        )

        if not stream:
            self._send_json(
                200,
                {
                    "id": chat_id,
                    "object": "chat.completion",
                    "created": created,
                    "model": model,
                    "system_fingerprint": "fp_mock_llm",
                    "choices": [
                        {
                            "index": 0,
                            "message": {"role": "assistant", "content": answer},
                            "logprobs": None,
                            "finish_reason": "stop",
                        }
                    ],
                    "usage": usage,
                },
            )
            return

        self._start_sse()

        def chunk(delta, finish_reason=None):
            return {
                "id": chat_id,
                "object": "chat.completion.chunk",
                "created": created,
                "model": model,
                "system_fingerprint": "fp_mock_llm",
                "choices": [
                    {"index": 0, "delta": delta, "logprobs": None, "finish_reason": finish_reason}
                ],
            }

        self._write_sse_data(chunk({"role": "assistant", "content": ""}))
        for piece in split_text(answer):
            self._write_sse_data(chunk({"content": piece}))
        self._write_sse_data(chunk({}, "stop"))
        if self._include_usage(body):
            self._write_sse_data(
                {
                    "id": chat_id,
                    "object": "chat.completion.chunk",
                    "created": created,
                    "model": model,
                    "system_fingerprint": "fp_mock_llm",
                    "choices": [],
                    "usage": usage,
                }
            )
        self._write_sse_raw("data: [DONE]\n\n")

    @staticmethod
    def _include_usage(body):
        opts = body.get("stream_options")
        if isinstance(opts, dict):
            return bool(opts.get("include_usage"))
        return False

    # -- OpenAI Responses API -------------------------------------------

    def _handle_responses(self, body):
        analysis = analyze_request(body, "responses")
        stream = bool(body.get("stream"))
        model = analysis["model"]
        created = int(time.time())
        resp_id = "resp_" + uuid.uuid4().hex[:24]

        if analysis["tool_intent"]:
            call_id = "call_" + uuid.uuid4().hex[:24]
            item_id = "fc_" + uuid.uuid4().hex[:24]
            arguments = json.dumps(analysis["tool_args"], ensure_ascii=False)
            completion_tokens = max(1, estimate_tokens(analysis["tool_name"] + arguments))
            usage = responses_usage(
                analysis["prompt_tokens"], analysis["cached_tokens"], completion_tokens
            )
            output_item = {
                "id": item_id,
                "type": "function_call",
                "status": "completed",
                "arguments": arguments,
                "call_id": call_id,
                "name": analysis["tool_name"],
            }
            final_response = {
                "id": resp_id,
                "object": "response",
                "created_at": created,
                "status": "completed",
                "model": model,
                "output": [output_item],
                "output_text": "",
                "usage": usage,
            }
            if not stream:
                self._send_json(200, final_response)
                return

            self._start_sse()
            seq = 0
            skeleton = {
                "id": resp_id,
                "object": "response",
                "created_at": created,
                "status": "in_progress",
                "model": model,
                "output": [],
                "usage": None,
            }
            self._write_sse_event(
                "response.created",
                {"type": "response.created", "sequence_number": seq, "response": skeleton},
            )
            seq += 1
            self._write_sse_event(
                "response.output_item.added",
                {
                    "type": "response.output_item.added",
                    "sequence_number": seq,
                    "output_index": 0,
                    "item": {
                        "id": item_id,
                        "type": "function_call",
                        "status": "in_progress",
                        "arguments": "",
                        "call_id": call_id,
                        "name": analysis["tool_name"],
                    },
                },
            )
            seq += 1
            self._write_sse_event(
                "response.function_call_arguments.delta",
                {
                    "type": "response.function_call_arguments.delta",
                    "sequence_number": seq,
                    "item_id": item_id,
                    "output_index": 0,
                    "delta": arguments,
                },
            )
            seq += 1
            self._write_sse_event(
                "response.function_call_arguments.done",
                {
                    "type": "response.function_call_arguments.done",
                    "sequence_number": seq,
                    "item_id": item_id,
                    "output_index": 0,
                    "arguments": arguments,
                },
            )
            seq += 1
            self._write_sse_event(
                "response.output_item.done",
                {
                    "type": "response.output_item.done",
                    "sequence_number": seq,
                    "output_index": 0,
                    "item": output_item,
                },
            )
            seq += 1
            self._write_sse_event(
                "response.completed",
                {
                    "type": "response.completed",
                    "sequence_number": seq,
                    "response": final_response,
                },
            )
            return

        answer = analysis["answer"]
        completion_tokens = max(1, estimate_tokens(answer))
        usage = responses_usage(
            analysis["prompt_tokens"], analysis["cached_tokens"], completion_tokens
        )
        item_id = "msg_" + uuid.uuid4().hex[:24]
        output_item = {
            "id": item_id,
            "type": "message",
            "status": "completed",
            "role": "assistant",
            "content": [{"type": "output_text", "text": answer, "annotations": []}],
        }
        final_response = {
            "id": resp_id,
            "object": "response",
            "created_at": created,
            "status": "completed",
            "model": model,
            "output": [output_item],
            "output_text": answer,
            "usage": usage,
        }

        if not stream:
            self._send_json(200, final_response)
            return

        self._start_sse()
        seq = 0
        skeleton = {
            "id": resp_id,
            "object": "response",
            "created_at": created,
            "status": "in_progress",
            "model": model,
            "output": [],
            "usage": None,
        }
        self._write_sse_event(
            "response.created",
            {"type": "response.created", "sequence_number": seq, "response": skeleton},
        )
        seq += 1
        self._write_sse_event(
            "response.output_item.added",
            {
                "type": "response.output_item.added",
                "sequence_number": seq,
                "output_index": 0,
                "item": {
                    "id": item_id,
                    "type": "message",
                    "status": "in_progress",
                    "role": "assistant",
                    "content": [],
                },
            },
        )
        seq += 1
        empty_part = {"type": "output_text", "text": "", "annotations": []}
        self._write_sse_event(
            "response.content_part.added",
            {
                "type": "response.content_part.added",
                "sequence_number": seq,
                "item_id": item_id,
                "output_index": 0,
                "content_index": 0,
                "part": empty_part,
            },
        )
        seq += 1
        for piece in split_text(answer):
            self._write_sse_event(
                "response.output_text.delta",
                {
                    "type": "response.output_text.delta",
                    "sequence_number": seq,
                    "item_id": item_id,
                    "output_index": 0,
                    "content_index": 0,
                    "delta": piece,
                },
            )
            seq += 1
        final_part = {"type": "output_text", "text": answer, "annotations": []}
        self._write_sse_event(
            "response.output_text.done",
            {
                "type": "response.output_text.done",
                "sequence_number": seq,
                "item_id": item_id,
                "output_index": 0,
                "content_index": 0,
                "text": answer,
            },
        )
        seq += 1
        self._write_sse_event(
            "response.content_part.done",
            {
                "type": "response.content_part.done",
                "sequence_number": seq,
                "item_id": item_id,
                "output_index": 0,
                "content_index": 0,
                "part": final_part,
            },
        )
        seq += 1
        self._write_sse_event(
            "response.output_item.done",
            {
                "type": "response.output_item.done",
                "sequence_number": seq,
                "output_index": 0,
                "item": output_item,
            },
        )
        seq += 1
        self._write_sse_event(
            "response.completed",
            {
                "type": "response.completed",
                "sequence_number": seq,
                "response": final_response,
            },
        )

    # -- Anthropic Messages API ------------------------------------------

    def _handle_anthropic_messages(self, body):
        analysis = analyze_request(body, "anthropic")
        stream = bool(body.get("stream"))
        model = analysis["model"]
        msg_id = "msg_" + uuid.uuid4().hex[:24]

        if analysis["tool_intent"]:
            tool_id = "toolu_" + uuid.uuid4().hex[:24]
            arguments = json.dumps(analysis["tool_args"], ensure_ascii=False)
            completion_tokens = max(1, estimate_tokens(analysis["tool_name"] + arguments))
            usage = anthropic_usage(
                analysis["prompt_tokens"], analysis["cached_tokens"], completion_tokens
            )
            content_block = {
                "type": "tool_use",
                "id": tool_id,
                "name": analysis["tool_name"],
                "input": analysis["tool_args"],
            }
            if not stream:
                self._send_json(
                    200,
                    {
                        "id": msg_id,
                        "type": "message",
                        "role": "assistant",
                        "model": model,
                        "content": [content_block],
                        "stop_reason": "tool_use",
                        "stop_sequence": None,
                        "usage": usage,
                    },
                )
                return

            self._start_sse()
            self._write_sse_event(
                "message_start",
                {
                    "type": "message_start",
                    "message": {
                        "id": msg_id,
                        "type": "message",
                        "role": "assistant",
                        "model": model,
                        "content": [],
                        "stop_reason": None,
                        "stop_sequence": None,
                        "usage": {
                            "input_tokens": max(analysis["prompt_tokens"] - analysis["cached_tokens"], 0),
                            "cache_creation_input_tokens": 0,
                            "cache_read_input_tokens": analysis["cached_tokens"],
                            "output_tokens": 0,
                        },
                    },
                },
            )
            self._write_sse_event(
                "content_block_start",
                {
                    "type": "content_block_start",
                    "index": 0,
                    "content_block": {
                        "type": "tool_use",
                        "id": tool_id,
                        "name": analysis["tool_name"],
                        "input": {},
                    },
                },
            )
            self._write_sse_event(
                "content_block_delta",
                {
                    "type": "content_block_delta",
                    "index": 0,
                    "delta": {"type": "input_json_delta", "partial_json": arguments},
                },
            )
            self._write_sse_event(
                "content_block_stop", {"type": "content_block_stop", "index": 0}
            )
            self._write_sse_event(
                "message_delta",
                {
                    "type": "message_delta",
                    "delta": {"stop_reason": "tool_use", "stop_sequence": None},
                    "usage": {"output_tokens": completion_tokens},
                },
            )
            self._write_sse_event("message_stop", {"type": "message_stop"})
            return

        answer = analysis["answer"]
        completion_tokens = max(1, estimate_tokens(answer))
        usage = anthropic_usage(
            analysis["prompt_tokens"], analysis["cached_tokens"], completion_tokens
        )

        if not stream:
            self._send_json(
                200,
                {
                    "id": msg_id,
                    "type": "message",
                    "role": "assistant",
                    "model": model,
                    "content": [{"type": "text", "text": answer}],
                    "stop_reason": "end_turn",
                    "stop_sequence": None,
                    "usage": usage,
                },
            )
            return

        self._start_sse()
        self._write_sse_event(
            "message_start",
            {
                "type": "message_start",
                "message": {
                    "id": msg_id,
                    "type": "message",
                    "role": "assistant",
                    "model": model,
                    "content": [],
                    "stop_reason": None,
                    "stop_sequence": None,
                    "usage": {
                        "input_tokens": max(analysis["prompt_tokens"] - analysis["cached_tokens"], 0),
                        "cache_creation_input_tokens": 0,
                        "cache_read_input_tokens": analysis["cached_tokens"],
                        "output_tokens": 0,
                    },
                },
            },
        )
        self._write_sse_event(
            "content_block_start",
            {
                "type": "content_block_start",
                "index": 0,
                "content_block": {"type": "text", "text": ""},
            },
        )
        for piece in split_text(answer):
            self._write_sse_event(
                "content_block_delta",
                {
                    "type": "content_block_delta",
                    "index": 0,
                    "delta": {"type": "text_delta", "text": piece},
                },
            )
        self._write_sse_event(
            "content_block_stop", {"type": "content_block_stop", "index": 0}
        )
        self._write_sse_event(
            "message_delta",
            {
                "type": "message_delta",
                "delta": {"stop_reason": "end_turn", "stop_sequence": None},
                "usage": {"output_tokens": completion_tokens},
            },
        )
        self._write_sse_event("message_stop", {"type": "message_stop"})


class ReusableThreadingHTTPServer(ThreadingHTTPServer):
    allow_reuse_address = True
    daemon_threads = True


def main():
    server = ReusableThreadingHTTPServer((HOST, PORT), MockLLMHandler)
    sys.stdout.write("[mock-llm] listening on http://%s:%d\n" % (HOST, PORT))
    sys.stdout.flush()
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
