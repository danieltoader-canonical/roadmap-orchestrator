# Feature Summary: `internal/patchstore`, `internal/patchcache` ("packcache"), and `config`

This document is a discussion aid for planning new features in patch storage, patch lookup caching, and configuration wiring.

## Scope and naming

- The codebase package is `internal/patchcache` (not `internal/packcache`).
- This summary covers:
  - `internal/patchstore`
  - `internal/patchcache`
  - `config`
  - runtime wiring in `cmd/srv/server.go` and request path usage in `internal/v0/machine-put.go`

## 1) `internal/patchstore`: responsibilities and architecture

### What it owns

- A backend-agnostic contract for storing patch binaries (`PatchStore`):
  - `List(ctx)`
  - `Open(ctx, filename)`
  - `Create(ctx, filename, data)`
  - `Close()`
- Common error contract:
  - `patchstore.ErrNotFound` must be used for missing patch files.
- Shared utilities:
  - filename parsing (`ParsePatchFilename`, `PatchFileInfo`)
  - patch and kernel version parsing/comparison
  - checksum helper (`PatchHashsum`)

### Backends currently implemented

- Filesystem: `internal/patchstore/fs`
- Swift: `internal/patchstore/swift`
- PostgreSQL large objects: `internal/patchstore/postgres`
- S3-compatible (MinIO client): `internal/patchstore/s3`

### Important behavior by backend

- **Filesystem**:
  - Reads from configured directory and filters for `.bz2` files.
  - Skips unparseable filenames (logs error).
  - Missing file maps to `ErrNotFound` cause.
- **Swift**:
  - Authenticates on startup.
  - Lists all object names, filters `.bz2`, parses names.
  - Wraps object reader with a custom seeker (`seekWithCtx`) to satisfy `io.Seeker` semantics.
  - Missing file maps to `ErrNotFound` cause.
- **S3**:
  - Uses MinIO client with endpoint/region/credentials.
  - Strips `http://`/`https://` once from endpoint input.
  - Missing key (`NoSuchKey`) maps to `ErrNotFound`.
- **Postgres**:
  - Stores patch contents as PostgreSQL large objects and metadata in `patch_file_data`.
  - `Open` returns a transaction-bound reader (`txFile`) with read timeout (`30m`).
  - Uses mutex in `txFile` to avoid races between read/seek and close/rollback.
  - `Create` upserts by filename and overwrites contents.

### Filename and version invariants

- Filename parser expects `livepatch-(linux-)?<kernel>-<patchVersion>(-<arch>)?.tar.bz2`.
- Architecture normalization includes:
  - `x86_64 -> amd64`
  - `ppc64le -> ppc64el`
  - empty arch defaults to `amd64`
- `PatchVersion` is exactly two numeric components (`major.minor`).
- `KernelVersion` is exactly three numeric components (`major.minor.patch`).

### Feature design implications

- Any new patch filename pattern is a cross-cutting change:
  - parser regex
  - parse tests
  - all backends that call `ParsePatchFilename`
- New storage backend should be fully additive if it implements `PatchStore` and preserves `ErrNotFound` semantics.
- Large-object behavior in Postgres is intentionally streaming-oriented to avoid full file buffering.

## 2) `internal/patchcache`: responsibilities and architecture

### What it owns

- In-memory expirable LRU cache for patch lookup results.
- Cache key: `kernel + architecture + tier` (`patchcache.Key`).
- Cached value (`CachedPatch`) stores:
  - patch (`store.Patch`)
  - limited release record (`*store.LimitedPatchRelease`)
  - selected tier relation (`*store.PatchFileTier`)
- Prometheus metrics for cache observability.

### Runtime behavior

- Built on Hashicorp `expirable.LRU` with TTL and max entries.
- Adds/gets update metrics:
  - hits, misses, sets, expirations, evictions, length
- Supports **negative caching**:
  - `CachedPatch{}` means "known no patch for this key".
  - This avoids repeated store lookups for missing entries during TTL.

### Limited release gating

- `LimitedRelease.ClientPass(client)` is deterministic for the same client inputs and nonce.
- It derives a PRNG seed from:
  - md5(machineID + architecture + kernelVersion)
  - XOR with release nonce bytes
- Pass condition is `rnd.Float64() <= ratio`.

### Request-path integration (`internal/v0/machine-put.go`)

- Lookup order:
  1. `lookupCachedPatch`
  2. `lookupStoredPatch`
- On cache miss, store lookup is performed and then written through into cache.
- On store not-found (`store.ErrNotFound`), code caches empty entry (`CachedPatch{}`).
- If patch sync is enabled, server purges cache after each sync cycle to prevent stale entries.

### Feature design implications

- Changing key shape impacts hit rate and behavior consistency; treat as a migration-level change.
- Negative caching is intentional and performance-sensitive; removing it can increase DB pressure.
- Cache invalidation currently relies on full purge after sync; partial invalidation would require key-aware invalidation strategy.

## 3) `config`: responsibilities and architecture

### What it owns

- Unified typed config model (`LivepatchConfig`) with sub-config blocks.
- Load pipeline:
  1. build defaults from zero-valued struct
  2. merge config file
  3. apply environment overrides
  4. decode using hooks
  5. validate with `validator/v10`
- Access patterns:
  - `LoadConfiguration(ctx, path)`
  - `GetAllConfig()`
  - `GetGenericConfig[T]()`

### Relevant sub-configs for these areas

- `PatchStorageConfig`
  - `Type` switch: `filesystem`, `swift`, `postgres`, `s3`
  - per-type required fields enforced via `required_if`
- `PatchCacheConfig`
  - `Enabled`
  - `CacheTtl`, `CacheSize` required when enabled
- `PatchSyncConfig`
  - includes `MinKernelVersion patchstore.KernelVersion`
  - parsed via custom decode hook

### Decode hooks that matter here

- `pgxPoolConfigHook`: connection string -> `*pgxpool.Config`
- `minimumKernelVersionHook`: string -> `patchstore.KernelVersion`
- generic duration/slice hooks via mapstructure
- auth/key/log-level hooks (broader config behavior)

### Env model and constraints

- Env prefix is `LP_` (constant `ENV_PREFIX = "lp"` + viper env handling).
- Dot-path keys map to underscore env vars (e.g. `patch_storage.type` -> `LP_PATCH_STORAGE_TYPE`).
- Explicit binds include:
  - `auth.basic.users`
  - filesystem path key
- Validation errors are converted to readable YAML-shaped messages (first error returned).

### Feature design implications

- New config fields should include all of:
  - struct field + `mapstructure` tag
  - validation tag (if needed)
  - decode hook (if non-primitive)
  - tests for file + env behavior
- Backward-compatible rollout is easier with optional fields first, then stricter validation later.

## 4) Wiring in server startup (`cmd/srv/server.go`)

- `configurePatchStore()`:
  - reads `PatchStorageConfig`
  - instantiates backend by `Type`
  - registers patchstore status check
  - registers cleanup via `Close()`
- `configurePatchCache()`:
  - reads `PatchCacheConfig`
  - creates cache when enabled
- `configurePatchSync()`:
  - when enabled, constructs sync service
  - if cache is enabled, assigns `PostSync` hook to purge cache

Discussion impact:
- Startup wiring is type-switch based and easy to extend for new storage backends.
- Cache behavior is optional and transparent to handler call sites via injected `PatchCache` pointer.

## 5) Observability and debugging signals

- Cache metrics (`livepatch_server_patch_cache_*`):
  - `hits`, `misses`, `sets`, `expirations`, `evictions`, `length`
- Structured logs when:
  - patch filenames fail parsing during list operations
  - backend auth/connect/read/write operations fail
  - cache path used (`using cached livepatch lookup`)
- Health checks include patchstore check registration.

## 6) Testing signals already present

- `internal/patchstore/testing/tests.go` defines common backend behavior checks:
  - list/create/open-not-found/hash behavior
- Backend-specific tests exist for fs/swift/s3/postgres implementations.
- `internal/patchcache/cache_test.go` covers:
  - add/get/purge
  - miss behavior by key mismatch
  - TTL expiration
- `internal/patchcache/limited_release_test.go` checks ratio behavior within tolerance across many clients.
- `config/config_test.go` covers:
  - load/merge/env behavior
  - decode hooks
  - validation requirements and messages

## 7) Safe feature patterns for these areas

- Add a new patch storage backend by implementing `PatchStore` and adding one switch branch in `configurePatchStore`.
- Preserve `ErrNotFound` cause semantics across all backends.
- Keep filename parsing and architecture normalization consistent if introducing new naming variants.
- Treat cache key changes and invalidation strategy changes as behavioral changes that need dedicated tests and rollout notes.
- For config changes, always pair code changes with fixture-based tests and env override tests.

## 8) High-risk changes to call out early in design discussions

- Altering patch filename format without compatibility strategy.
- Removing or weakening negative caching semantics.
- Introducing non-deterministic limited-release behavior for same client+nonce inputs.
- Returning backend-specific not-found errors instead of `ErrNotFound` cause.
- Adding required config fields without migration/backward-compatibility plan.
