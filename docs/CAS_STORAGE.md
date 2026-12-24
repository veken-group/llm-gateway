# Scheme C: Pre-DB Message-Level CAS Log Storage Architecture (10,000-User Scale)

## 1. Objective

Eliminate $O(N^2)$ multi-turn Agent conversation log duplication, Base64 multimodal image repetition, and PostgreSQL WAL/TOAST write amplification **before records ever reach PostgreSQL**.

Target scale: **10,000 enterprise users** (single-node `/data/llm-gateway/blobs` today; drop-in S3/MinIO multi-node tomorrow via the same `BlobStore` interface).

---

## 2. Module & Directory Layout

| Directory | Go Module | Role |
| :--- | :--- | :--- |
| `logcas/` | `github.com/llm-gateway/logcas` (`go 1.26`) | Shared CAS codec, Base64 image extractor, sharded in-memory LRU dedup cache, `BlobStore` interface (`LocalFSStore` + pure-Go SigV4 `S3Store`), retention sweeper. |
| `gateway/` | `github.com/llm-gateway/gateway` (`go 1.27.4`) | Custom Bifrost OSS `v2.9.2` binary (`llm-gateway-bifrost`) wrapping `framework/logstore.LogStore` with `CASLogStore` BEFORE every PostgreSQL `INSERT`/`UPDATE`. |
| `backend/` | `github.com/llm-gateway/backend` (`go 1.26.12`) | Control-plane API hydrating `_cas_v1` manifests on `GET /api/v1/logs/{id}`, O(1) `export` fingerprint, retention GC (`PruneLogBodies` + `SweepExpired`), and `-backfill-cas` CLI for legacy rows. |

Both `backend/go.mod` and `gateway/go.mod` reference `github.com/llm-gateway/logcas` via `replace github.com/llm-gateway/logcas => ../logcas`.

---

## 3. Environment Variables Contract

All variables follow `LLM_GATEWAY_CAS_*` (consumed identically by both `gateway` and `backend`):

| Variable | Default | Description |
| :--- | :--- | :--- |
| `LLM_GATEWAY_CAS_BACKEND` | `""` (disabled if neither `BACKEND` nor `DIR` set; defaults to `fs` when `LLM_GATEWAY_CAS_DIR` is set) | `fs`, `s3`, or `off`/`disabled`. |
| `LLM_GATEWAY_CAS_DIR` | `""` (Compose sets `/app/blobs`) | Root directory for `LocalFSStore` (e.g. `/data/llm-gateway/blobs` bind-mounted at `/app/blobs`). |
| `LLM_GATEWAY_CAS_LRU_SIZE` | `262144` | Sharded in-memory LRU capacity (number of SHA-256 hashes cached per process; 16 shards). |
| `LLM_GATEWAY_CAS_TOUCH_INTERVAL_HOURS` | `12` | Minimum interval before re-touching an already-cached blob's `mtime` (avoids repeated disk/S3 metadata writes during active Agent loops). |
| `LLM_GATEWAY_CAS_INLINE_THRESHOLD_BYTES` | `4096` | Single-blob fields (`output_message`, `responses_output`, `tool_calls`, `raw_request`, `raw_response`) smaller than this stay inline in PostgreSQL; `tools` threshold is `512` bytes; `input_history` & `responses_input_history` arrays ALWAYS use message-level CAS when non-empty. |
| `LLM_GATEWAY_CAS_IMAGE_MIN_BYTES` | `8192` | Minimum Base64 string length extracted as an independent binary blob before hashing its enclosing message. |
| `LLM_GATEWAY_CAS_S3_ENDPOINT` | `""` | S3/MinIO endpoint URL (e.g. `http://minio:9000` or `https://s3.internal`). |
| `LLM_GATEWAY_CAS_S3_BUCKET` | `""` | Target bucket name. |
| `LLM_GATEWAY_CAS_S3_REGION` | `us-east-1` | Signing region for AWS SigV4. |
| `LLM_GATEWAY_CAS_S3_PREFIX` | `log-blobs` | Key prefix inside bucket. |
| `LLM_GATEWAY_CAS_S3_ACCESS_KEY` | `""` | S3 access key ID. |
| `LLM_GATEWAY_CAS_S3_SECRET_KEY` | `""` | S3 secret access key. |
| `LLM_GATEWAY_CAS_S3_PATH_STYLE` | `true` | Use path-style addressing (`<endpoint>/<bucket>/<key>`) for MinIO/self-hosted S3 compatibility. |

---

## 4. Wire Format (`_cas_v1`) & Blob Framing

### 4.1 Blob Framing on Disk / S3
- Key layout: `<sha256[0:2]>/<sha256[2:4]>/<sha256>.blob` (hex lowercase 64-char SHA-256 of the **uncompressed** payload).
- File contents start with a 1-byte codec tag:
  - `0x00` + raw bytes (used for already-compressed payloads such as decoded PNG/JPEG/PDF image binaries, or whenever zstd output is not smaller than raw).
  - `0x01` + zstd-compressed bytes (`klauspost/compress/zstd`, speed `SpeedDefault`).
- Writes on `LocalFSStore` are **atomic**: write to temporary file in same directory (`0664`), `Close`, `os.Rename` to target path (ignoring races where another writer created the identical immutable hash first). Directories are created `0775`.

### 4.2 Embedded Base64 Image / Binary Extraction
Before hashing each message in `input_history` or `responses_input_history`:
1. Any JSON string field `>= LLM_GATEWAY_CAS_IMAGE_MIN_BYTES` matching `^data:([a-zA-Z0-9/+.-]+);base64,([A-Za-z0-9+/=\r\n]+)$`:
   - Base64-decode to raw bytes (if valid), compute SHA-256 of raw bytes, store via `BlobStore` (typically `0x00` raw binary — saves 25% immediately!).
   - Replace the JSON string with: `cas+b64://v1/<sha256>?mime=<url-escaped-mime>&bytes=<rawLen>`.
2. Any JSON object with `"type": "base64"` and string `"data"` `>= LLM_GATEWAY_CAS_IMAGE_MIN_BYTES` (Anthropic image/document block):
   - Base64-decode `"data"` to raw bytes, compute SHA-256, store via `BlobStore`.
   - Replace `"data"` with: `cas+b64raw://v1/<sha256>?bytes=<rawLen>`.
3. On hydration:
   - `cas+b64://v1/<sha256>?mime=<mime>&bytes=<n>` → fetch blob, Base64-encode, restore `data:<mime>;base64,<b64>`.
   - `cas+b64raw://v1/<sha256>?bytes=<n>` → fetch blob, Base64-encode, restore raw Base64 string.
   - If a blob has expired or is missing: degrade gracefully to `[expired blob: <sha256[:12]>, <n> bytes]` without failing the API response.

### 4.3 PostgreSQL Column Manifests (`_cas_v1`)
Because raw `input_history` / `responses_input_history` / `tools` are JSON arrays (`[...]`), storing a JSON object containing `"_cas_v1": 1` is 100% unambiguous and backward-compatible with legacy uncompacted rows.

1. **Message Array Manifest** (`input_history`, `responses_input_history`):
   ```json
   {
     "_cas_v1": 1,
     "kind": "array",
     "refs": ["<sha256_msg0>", "<sha256_msg1>"],
     "rawBytes": 5242880,
     "fp": "<sha256_fingerprint>"
   }
   ```
   - Each element is compact canonical JSON (after Base64 image extraction), hashed by SHA-256, deduplicated via sharded LRU + `BlobStore`.
   - `fp` is the SHA-256 hex digest of the compact JSON of the original uncompacted message array (matching `backend/internal/service/logs.go` `history()` fingerprint), enabling O(1) `GET /api/v1/logs/export` with **zero blob reads**.

2. **Single-Blob Manifest** (`tools`, `output_message`, `responses_output`, `tool_calls`, `raw_request`, `raw_response`):
   ```json
   {
     "_cas_v1": 1,
     "kind": "blob",
     "ref": "<sha256>",
     "rawBytes": 107200
   }
   ```

3. **`content_summary` Pre-DB Cap**:
   - Capped strictly to `<= 300` runes BEFORE PostgreSQL INSERT so Bifrost's `BeforeCreate` never regenerates or persists a 180 KB summary.

---

## 5. Retention & Garbage Collection

- Metadata rows in `bifrost.logs` (tokens, costs, latency, status, model, key/team IDs) are **never deleted**.
- `PruneLogBodies` (runs hourly in `backend` when `LLM_GATEWAY_LOG_BODY_RETENTION_DAYS > 0`):
  1. Clears expired payload columns & `_cas_v1` manifests on rows older than `retentionDays`.
  2. Calls `BlobStore.SweepExpired(ctx, cutoff)` (removing blobs whose `mtime < cutoff`; safe because every active reference touches `mtime` at least once per `LLM_GATEWAY_CAS_TOUCH_INTERVAL_HOURS`).

---

## 6. Container Runtime Permissions

Both `llm-gateway-bifrost` and `llm-gateway-backend` run as numeric **`USER 1000:0`** so both containers share seamless read/write/GC access to `/data/llm-gateway/blobs` (bind-mounted at `/app/blobs`, owned `1000:0`, mode `0775`).
