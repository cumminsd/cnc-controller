# 360° Codebase Review

**Commit Reviewed:** `0261846`  
**Scope:** Whole-codebase review across Go backend (`cmd/`, `internal/`), C++/CGo `clipper2` shim (`internal/geometry/clipper2/`), TypeScript + Three.js frontend (`frontend/src/`), and build/deployment config (`Taskfile.yml`, `.github/workflows/`, `build/`).

---

## Executive Summary

Overall, the core mathematical and hardware packages (`internal/cam`, `internal/cam3d`, `internal/gcode`, `internal/geometry/clipper2`, `internal/sim`, `internal/updater`, and `internal/controller/lock.go`) are well-tested, clean, and adhere well to dependency injection and fail-fast principles. However, the codebase faces four systemic risks as it scales to real-world shop-floor use and complex projects on Raspberry Pi (ARM64):

1. **Complex-Project Performance & Memory Bottlenecks:** `O(N²)` geometry pipelines (DXF/SVG segment joining, polygon nesting, Waterline triangle scanning), `O(W·H·R²)` raster smoothing, single-threaded `DropCutter` with per-sample `KDTree` allocations, 10Hz full-buffer Three.js rebuilds, and multi-megabyte JSON `Heights`/`Segments` payloads can stall or OOM on large projects.
2. **Security & Shop-Floor Lock Gaps:** Unauthenticated `/api/*` and `/ws` endpoints (`InsecureSkipVerify: true`), `SessionLock` fallbacks/bypasses in remote/SD/disconnect endpoints, unvalidated file read/write paths in `/api/gcode/inspect` and `/api/projects/*`, and unescaped `innerHTML` DOM XSS in `frontend/src/main.ts`.
3. **Monoliths & Contract Drift:** `internal/server/server.go` (~2,166 lines) and `frontend/src/main.ts` (~5,100 lines) concentrate too many responsibilities, `viewer.ts` duplicates Go cutter-carving math, and untyped API calls have caused silent schema mismatches (e.g., `btn-wiz-cal-jog`, `/api/gcode/inspect` `bounds`, and a broken `isClosedLoop` predicate in `cam3d.go`).
4. **Operability & Coverage Blind Spots:** No `SIGINT`/`SIGTERM` graceful shutdown or structured `slog` logging in the daemon, zero frontend tests, and untested safety-critical controller routines (`DetectLimits`, `SafeGoToXYZero`, `CompleteToolChangeReZero`).

---

## 🔴 Critical — Address Immediately

### 1. **[PERF]** ✅ Fixed — `O(N²)` Polygon Nesting, Segment Chaining, and Waterline Triangle Scanning
- **Where:**
  - `internal/importer/dxf.go`: `joinAndDedupeSegments` (lines 299–366)
  - `internal/importer/svg.go`: `joinOpenVectorShapes` (lines 336–398)
  - `internal/cam/generator.go`: `normalizeCompoundOrientation` (lines 147–175), `emitProfile` greedy nearest-neighbor loop ordering (lines 247–271)
  - `internal/cam3d/cam3d.go`: `GenerateWaterline` → `sliceMeshAtZ` + `chainSegments` (lines 360–433)
- **Why:** On complex DXF/SVG files (10,000+ segments) or dense 3D meshes (200k+ triangles × 50 Z-slices), quadratic scans and slice prepends (`append([]Point{a}, chain...)`) cause tens of millions of `math.Hypot` / `pointInPolygon` calls and multi-minute stalls.
- **How to Fix:**
  - Quantize 2D endpoints into a spatial hash (`map[uint64][]int` checking 3×3 neighbor cells) for `O(N)` deduplication and chaining; build chains with two-ended growth + single reversal instead of prepending.
  - Precompute polygon AABBs in `normalizeCompoundOrientation` (and sort by area descending) so `pointInPolygon` is skipped whenever AABBs do not overlap.
  - In `GenerateWaterline`, sort/bucket triangles by `MinZ`..`MaxZ` (sweep-line or Z-interval buckets) so each slice only intersects overlapping triangles, then chain with the spatial hash.

### 2. **[PERF]** ✅ Fixed — Full-Scene `O(N)` Rebuild on Every 10Hz Status Tick (`O(N²)` per Job)
- **Where:** `frontend/src/viewer.ts`: `setStreamProgress` (lines 714–743), called from `advanceProgressToPosition` (line 705) on every 100ms WebSocket `status` tick.
- **Why:** Rebuilding and disposing `THREE.BufferGeometry` for all toolpath vertices 10 times/second on an 80k-line job creates severe frame drops and WebGL/V8 GC pressure on Raspberry Pi Chrome Kiosk.
- **How to Fix:** Keep plunge/cut `BufferGeometry` static and update vertex colors (or `setDrawRange`) incrementally in-place via `addUpdateRange` + `needsUpdate = true`.

### 3. **[PERF]** ✅ Fixed — Monolithic JSON Payloads & Base64-in-JSON Memory Amplification (Raspberry Pi OOM Risk)
- **Where:** `internal/server/server.go` (`handleParseGCode`, `handleCAMGenerate`, `handleCAMRaster`, `handleMeshGenerate`, `handleMeshImport`), `internal/gcode/types.go` (`Segment.RawLine`).
- **Why:** Returning `{ gcode, program, simulation }` serializes `program.Segments` (with `RawLine`), `simulation.Toolpaths`, and up to 4M `simulation.Heights` floats as JSON text (`40–150 MB+` per response). Base64-in-JSON STL/image uploads + `io.ReadAll` double/triple peak RAM.
- **How to Fix:** Omit `RawLine` / redundant `program.Segments` from simulation responses, encode `Heights` (`[]float32`) and `Toolpaths` as compact binary buffers (`Float32Array`), and accept raw binary/multipart uploads for large meshes/images.

### 4. **[PERF]** ✅ Fixed — Per-Pixel `color.Color` Boxing & `O(W·H·R²)` Box Blur in Raster Loading
- **Where:** `internal/raster/heightmap.go`: `LoadHeightMap` (lines 43–55) and `smoothGrid` (lines 68–94).
- **Why:** `img.At(x, y).RGBA()` allocates a boxed interface per pixel (16M allocations on a 4000×4000 image), and `smoothGrid` runs `(2R+1)²` iterations per pixel.
- **How to Fix:** Type-switch on `*image.Gray`, `*image.Gray16`, `*image.NRGBA`, `*image.RGBA`, `*image.YCbCr` to read `Pix` directly, and replace 2D blur with a **separable 1D horizontal + 1D vertical sliding-window pass** (`O(1)` per pixel regardless of radius).

### 5. **[PERF]** ✅ Fixed — Single-Threaded 3D CAM & High-Allocation `KDTree` Queries
- **Where:** `internal/cam3d/cam3d.go` (`GenerateDropCutter`, `DropPoint`), `internal/mesh3d/mesh.go` (`KDTree.QueryXY`, `Triangle`), `internal/raster/toolpath.go` (`emitFinishPass`, `sampleBallNoseZ`).
- **Why:** `DropCutter` and `emitFinishPass` run on 1 CPU core; `KDTree.QueryXY` allocates a new `[]int` slice per sample and lacks subtree `maxZ` pruning; `sampleBallNoseZ` recomputes 16 `sin`/`cos` values per sample point.
- **How to Fix:** Add `maxZ` to `kdNode` for early subtree pruning, pass a reusable scratch `buf *[]int` to `QueryXY`, precompute the 16 `(dx, dy, sphereDrop)` offsets in `emitFinishPass`, and parallelize row/chunk evaluation across `runtime.GOMAXPROCS(0)` workers.

### 6. **[QUALITY]** ✅ Fixed — Broken `isClosedLoop` Predicate in 3D Waterline (`internal/cam3d/cam3d.go:436-441`)
- **Where:** `internal/cam3d/cam3d.go:436-441`.
- **Why:** `return math.Hypot(...) < 0.05 || len(p) >= 3` always evaluates to `true` when `len(p) >= 3` (which was just checked), causing open waterline contours to be closed and gouged back to `p[0]`.
- **How to Fix:** Remove `|| len(p) >= 3`.

### 7. **[QUALITY / ARCH]** ✅ Fixed — Silent Frontend/Backend API Contract Mismatches
- **Where:**
  - `frontend/src/main.ts` (`btn-trace-outline`, `btn-hm-from-gcode`) expects `insp.bounds` from `POST /api/gcode/inspect`, which `handleInspectGCode` (`internal/server/server.go:1577-1616`) never returns.
  - `frontend/src/main.ts` (`btn-wiz-cal-jog`) posts `{ dx, dy, dz }` to `/api/machine/jog`, whereas `handleJog` decodes `{ x, y, z, a }`.
- **How to Fix:** Return `bounds` from `handleInspectGCode` (or call `/api/gcode/parse`), send `{ x, y, z }` in `btn-wiz-cal-jog`, and introduce a typed `api.ts` client.

### 8. **[SECURITY]** 🔄 Partially Fixed — Unauthenticated HTTP/WebSocket API & Origin/CSRF Checks
- **Done:** Replaced `InsecureSkipVerify: true` on `/ws` (`internal/server/ws.go`) with explicit `OriginPatterns` (`wails.localhost`, `127.0.0.1:*`, `localhost:*`, `r.Host`), tested in `TestWebSocketOriginCheck`; added `X-Content-Type-Options: nosniff` and `X-Frame-Options: SAMEORIGIN` headers (`internal/server/observability.go`).
- **Remaining:** Add bearer/session token auth middleware for `/api/*` and `/ws` when bound to non-loopback addresses.

### 9. **[SECURITY / ARCH]** ✅ Fixed — Exclusive `SessionLock` Bypass in Remote/SD/Disconnect Endpoints
- **Where:** `internal/server/routes_machine.go` (`handleRemoteAction`, `handleSDList`, `handleDisconnect`), `frontend/src/main.ts`, `internal/server/workflow_test.go`.
- **Fix:** Removed `s.activeSessionID` fallbacks in `handleRemoteAction` and `handleSDList`, enforced `sessionId` validation on `handleDisconnect`, and verified with `TestSessionLockEnforcementAndInputValidation`.

### 10. **[SECURITY]** Arbitrary File Read/Write via `/api/gcode/inspect` and `/api/projects/*`
- **Where:** `internal/server/server.go`: `handleInspectGCode` (`os.ReadFile(meta.SourcePath)`), `handleProjectOpen` (`project.LoadFile(req.Path)`), `handleProjectSave` (`os.WriteFile(req.Project.FilePath)`).
- **Why:** Callers can read or overwrite arbitrary files outside intended project directories without going through native file dialogs.
- **How to Fix:** Confine direct path reads/writes to an explicit workspace root (`EvalSymlinks` + `filepath.Rel`) or a server-side session allowlist of dialog-opened paths.

### 11. **[SECURITY / QUALITY]** ✅ Fixed (XSS Escaping) — Stored/Reflected DOM XSS in `frontend/src/main.ts`
- **Where:** `frontend/src/main.ts` (`renderLayerCheckboxes`, `renderMachineList`, `renderToolList`, `renderMacros`, `renderGrblTable`, `/api/remote/info`, port list).
- **Why:** Untrusted strings (e.g., SVG/DXF layer names/colors or GRBL strings) are interpolated directly into `innerHTML`.
- **How to Fix:** Build DOM nodes with `document.createElement` + `.textContent` or apply a strict `escapeHTML` helper.

### 12. **[ARCH / QUALITY]** 🔄 Partially Fixed — Monolithic `Server` & `main.ts` + Go/TS Carving Duplication
- **Done:** Split `internal/server/server.go` into 6 domain files (`server.go`, `ws.go`, `routes_machine.go`, `routes_cam.go`, `routes_stores.go`, `routes_files.go`) with scoped `heightMapMu` / `meshMu`; extracted `frontend/src/api.ts` and `frontend/src/layout.ts` (1,098-line app shell).
- **Remaining:** Further split `frontend/src/main.ts` panel handlers into modules; move live-carving math in `frontend/src/viewer.ts` to Go-computed height-field deltas.

### 13. **[OBS]** ✅ Fixed — Graceful Shutdown, Structured Logging (`slog`), and Persistence Error Handling
- **Where:** `cmd/cnc-controller/main.go`, `internal/server/server.go` (`ListenAndServe`, `handleStream` with `context.Background()`, `broadcastJSON`), `internal/stats/store.go:81-83` (ignores `json.Unmarshal` error).
- **Why:** `systemctl stop` abruptly kills active serial/TCP connections and WebSockets; there are zero `slog` operational logs or HTTP panic-recovery middleware; corrupted `stats.json` silently resets stats.
- **How to Fix:** Add `signal.NotifyContext` + `http.Server.Shutdown(ctx)`, inject `*slog.Logger` across backend packages, wrap `s.mux` with request-logging + panic-recovery middleware, and log/surface persistence errors.

### 14. **[TESTING]** 🔄 Partially Fixed — Frontend Unit Tests & Safety-Critical Controller / Server Tests Added
- **Done:** Added `node --test` TypeScript unit tests (`frontend/src/api.test.ts` wired into `task test`); added controller tests (`SafeGoToXYZero`, >128-byte line rejection, `ResumeToolChange` guard, `readLoop` EOF disconnect, `ProbeCorner` failure, `CompleteToolChangeReZero`, `DetectLimits` in `limits_test.go`), server project/diagnostics/`/ws` origin/`/api/updater/apply` tests, `mesh3d` transform/KDTree tests + `BenchmarkBuildKDTree`, and deterministic polling in `grblsim/sim_test.go`.
- **Remaining:** Add Playwright E2E smoke tests.

---

## 🟡 Important — Address Soon

### Performance (✅ All Fixed)
- ✅ **Optimize `sim.carveSegment` (`internal/sim/sim.go`):** Replace `math.Hypot` with squared-radius check (`dx*dx + dy*dy <= rSq`), hoist `math.Tan(halfRad)` outside loops, and skip redundant breakage checks.
- ✅ **Optimize `viewer.ts` live-carve & timeline:** Store `timeline` in a flat `Float64Array`, use `BufferAttribute.addUpdateRange` for dirty row spans in `syncLiveStockGeometry`, and snapshot periodic height keyframes to lift the 15k-segment reverse-scrub cap.
- ✅ **Batch CGo `clipper2` marshaling (`internal/geometry/clipper2/`):** Flatten all paths into one contiguous `flat_points` buffer per call instead of `O(P)` `malloc`/`free` calls.
- ✅ **Add HTTP limits, timeouts, and `r.Context()` cancellation (`internal/server/server.go`):** Set `ReadHeaderTimeout`, wrap `r.Body` with `http.MaxBytesReader`, and pass `r.Context()` into heavy CAM/sim loops.
- ✅ **Reduce G-code `Parse` / `ApplyBacklash` / `TileGCode` allocations & `<textarea>` DOM freezes:** Reuse scratch `word` slices in `parser.go`, stream `ApplyBacklash` with `bufio.Scanner`, cull segments by tile AABB (supporting arcs) in `TileGCode`, and avoid `.split('\n')` in `main.ts` + `.trim()` in `updateControlStates`.

### Security
- ✅ **Enforce `StreamLines` mutual exclusion & machine input validation:** Added `streamCancel != nil` guard in `internal/controller/controller.go`, `NaN`/`Inf` finite checks in `handleJog` and `handleRemoteAction`, and `\r`/`\n` rejection in `handleSDRun`. *(Remaining: pre-stream `CheckBounds`.)*
- ✅ **Harden CGo boundary (`clipper2.go`, `shim.cpp`):** `malloc`/`calloc` nil checks, `try/catch` around `extern "C"` bodies, and `int64` coordinate scaling overflow guard (`maxScaledCoord`) in `validatePaths`.
- ✅ **Harden OTA updates (`internal/updater/updater.go`):** Validated `https://` + GitHub hosts on download URLs, streamed downloads to disk via `io.TeeReader` instead of 128 MB RAM buffering, and enforced 64-hex format in `parseChecksum`. *(Remaining: signed `checksums.txt`.)*
- **Restrict `/api/machine/test-connection`:** Require auth and validate `host:port` targets.

### Architecture & Code Quality
- **Fail-fast `server.New` & `os.Executable()` (`internal/server/server.go`, `cmd/cnc-controller/main.go`):** ✅ `os.Executable()` now fails fast in `cmd/cnc-controller/main.go`; remaining: validate required stores/transports in `server.New`.
- **Fix uncorrelated `ackCh` & move polling into `Controller` (`internal/controller/controller.go`):** Serialize command-response transactions instead of `goto drained`, and own the 100ms status poller inside `Controller`.
- ✅ **Multi-tool simulation (`internal/server/routes_cam.go`, `internal/sim/sim.go`):** Added `SimulateWithToolsContext` and wired per-tool `map[int]sim.ToolProfile` from `handleCAMGenerate` so `T# M6` tool changes use the right cutter geometry.
- ✅ **Atomic file writes (`internal/config/settings.go`, `internal/project/project.go`):** Write to temp file + `os.Rename` to protect against Raspberry Pi power loss.
- ✅ **DRY & Dead Code cleanup (`internal/server/`, `frontend/src/main.ts`, `recovery.go`):** Extracted `finalizeAndSimulate`, `requireController`, `decodeJSON`, and generic store handlers; removed dead `_ = machine.Axes{}` (`recovery.go:115`), custom `mathMax`, and redundant `typeof activeProject` guards; deduplicated wizard Simulate/Run handlers via `pushToolsGCode`. *(Remaining: reuse `stripComments`/`tokenizeWordsInto` in `ApplyBacklash` — already done in `postproc.go`!)*

### Testing & Observability (✅ Implemented)
- ✅ **Test `internal/mesh3d`:** Added tests for `NormalizeToWorkOrigin`, `Transformed`, >50-triangle `KDTree` vs brute-force, and `BenchmarkBuildKDTree`.
- ✅ **Remove `time.Sleep` flakiness (`grblsim/sim_test.go`):** Replaced fixed `150ms` sleep with bounded MPos polling.
- ✅ **Instrument heavy endpoints, polling errors, `/api/health`, `/api/diagnostics/export`, and `SyslogIdentifier`:** Added structured `slog` logging, HTTP recovery + request-logging middleware, `LogRingHandler` (`recentLogs`), enriched `/api/health` (`machineConnected`, `machineStatus`, `wsClients`, `uptimeSec`), and `SyslogIdentifier=cnc-controller` in `cnc-controller-kiosk.service`.
- ✅ **Bounded WebSocket broadcast channels (`internal/server/ws.go`):** Replaced synchronous per-client `conn.Write` loop with per-client `send` channels (`cap=32`) and dedicated writer goroutines.
- ✅ **Named constants in `frontend/src/viewer.ts`:** Extracted `STOCK_UNCUT_RGB`, `GRID_LARGE_MM`, `GRID_MED_MM`.

---

## 🟢 Suggestions — When Time Allows

- **[PERF]** ✅ Fixed — Pre-size `strings.Builder` (`b.Grow`) and use `strconv.AppendFloat` in G-code generators; store `raster.HeightMap.Values` as `[]float32` (halving RAM); scan ASCII STL/OBJ bytes without `strings.Fields`.
- **[ARCH]** Extract a shared `gcode.Builder` in `internal/gcode`; use bounded per-client send channels in `broadcastJSON` so slow WebSocket clients don't stall DRO updates.
- **[QUALITY]** Split `cam.Operation` per strategy; scope `Server` mutexes (`heightMapMu`, `meshMu`); extract magic constants in `viewer.ts`.
- **[SECURITY]** Use `crypto.randomUUID()` for `sessionId`; validate 64-hex format in `parseChecksum`; add `X-Content-Type-Options`, `X-Frame-Options`, and `CSP` headers.
- **[OBS]** Enrich `/api/diagnostics/export` with `uptimeSec`, `NumGoroutine`, `MemStats`, and a ring buffer of recent logs; add `SyslogIdentifier=cnc-controller` to `cnc-controller-kiosk.service`.
- **[TESTING]** Add negative/fuzz cases (`FuzzBooleanOp`) in `importer_test.go`, `project_test.go`, and `clipper2_test.go`.

---

## ✅ Strengths

- **Clean Core Package Boundaries & DI:** `cam`, `cam3d`, `raster`, `sim`, `gcode`, `updater`, and `transport` are decoupled from HTTP/UI and inject dependencies cleanly at the composition root.
- **Existing Safety & Memory Guards:** `SimulateWithTool` enforces a `4_000_000`-cell cap (`sim.go:108`), `cam3d` enforces a `10,000mm` mesh limit, `probe.go` consistently retracts to `SafeZ` before XY rapids, and `updater` blocks OTA updates when `MachineActive()` is true.
- **Solid Math & Fuzz Foundations:** `clipper2` (`91.5%`), `machine` (`90.9%`), `heightmap` (`90.6%`), `gcode` (`89.5%`), `sim` (`88.8%`), `cam3d` (`88.3%`), and `cam`/`raster` (`82.4%`) have strong table-driven tests plus `FuzzParse`/`FuzzOffsetPaths` in CI.
- **GPU Batching & Cleanup:** `viewer.ts` batches static toolpaths into 3 `LineSegments` draw calls and explicitly disposes Three.js geometries/materials in `disposeGroup`.

---

## Coverage

| Reviewer | Primary Areas Examined |
| --- | --- |
| Security | `cmd/cnc-controller/main.go`, `internal/server/server.go`, `updater.go`, `controller/*`, `project.go`, `importer/{svg,dxf}.go`, `clipper2/*`, `frontend/src/main.ts` |
| Architecture | `cmd/cnc-controller/main.go`, `server.go`, `controller/*`, `config/settings.go`, `updater.go`, `cam/*`, `cam3d.go`, `raster/toolpath.go`, `sim.go`, `project.go`, `frontend/src/*` |
| Code Quality | `cam/*`, `cam3d.go`, `raster/*`, `sim.go`, `gcode/*`, `server.go`, `frontend/src/{main,viewer}.ts` |
| Performance | `cam/*`, `cam3d.go`, `mesh3d/mesh.go`, `raster/*`, `sim.go`, `clipper2/*`, `gcode/*`, `importer/*`, `server.go`, `frontend/src/{viewer,main}.ts` |
| Testing | `Taskfile.yml`, `.github/workflows/ci.yml`, `frontend/package.json`, `internal/*/*_test.go`, `workflow_test.go`, `grblsim/*` |
| Observability | `cmd/cnc-controller/main.go`, `cmd/grbl-sim/main.go`, `server.go`, `controller/*`, `updater.go`, `stats/store.go`, `config/settings.go`, `build/linux/*` |

---

## Reviewer Summary

| Domain | Critical 🔴 | Important 🟡 | Suggestions 🟢 |
| --- | --- | --- | --- |
| Security | 5 | 5 | 5 |
| Architecture | 3 | 4 | 3 |
| Code Quality | 4 | 7 | 4 |
| Performance | 5 | 6 | 3 |
| Testing | 3 | 4 | 2 |
| Observability | 3 | 4 | 4 |
| **Total (raw)** | **23** | **30** | **21** |
| **Total (deduplicated)** | **14** | **18** | **14** |
