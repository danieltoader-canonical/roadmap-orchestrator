### **Meeting Summary: Multi-Cloud Patch Storage Support**

**Date:** May 14, 2026 | **Time:** 10:00 AM – 10:45 AM
**Attendees:** Engineering Manager (EM), Product Owner (PO), Architect, Developer 1, Developer 2, Developer 3, and User.

---

#### **Executive Summary**

The team met to discuss the technical requirements and architectural approach for extending patch storage support to GCS, Azure Blob Store, and OCI. The primary goal is to support on-prem customers in non-AWS public clouds and optimize delivery speed via provider-affinity routing.

---

#### **Key Discussion Points**

* **Product Vision (PO):**
* Emphasized that enterprise customers on Azure and GCP are currently "second-class citizens" regarding patch latency.
* Requirement: Patches must be available in the local cloud environment to avoid cross-cloud egress costs.


* **Architectural Strategy (Architect):**
* Proposed a **"Cloud-Agnostic Storage Wrapper"**. Instead of conditional logic throughout the codebase, we will implement a unified interface that calls specific provider SDKs.
* Confirmed that the system must support **simultaneous multi-cloud uploads** during the patch publication phase.


* **Implementation & Security (Developers):**
* **Developer 1:** Raised concerns about authentication. We will use Managed Identities for Azure and Workload Identity for GCP to avoid managing static secrets.
* **Developer 2:** Suggested that the client-side detection should rely on metadata services (like `169.254.169.254`) to identify which cloud the machine is running on.
* **Developer 3:** Noted that OCI support is critical for several large government contracts currently in the pipeline.


* **Operational Requirements (EM):**
* Requested a "Failover Policy": If the local cloud storage is down, the client should fall back to the primary S3 bucket as a last resort.



---

#### **Action Items**

| Task | Owner | Due Date |
| --- | --- | --- |
| **Draft Interface Spec:** Define the `PatchStorageInterface` methods (Put, Get, Delete). | Architect | May 18 |
| **SDK Evaluation:** Compare performance between native SDKs vs. generic libcloud approaches. | Developer 1 | May 20 |
| **Config Schema:** Create the YAML structure for defining multi-storage targets. | Developer 2 | May 20 |
| **Cost Analysis:** Estimate egress savings for a typical 1,000-node GCP deployment. | PO / EM | May 22 |

---

#### **Next Steps**

The Architect will circulate the Interface Specification for an asynchronous review. The next sync is scheduled for next week to finalize the sprint tasks.

---

#### **Existing Codebase Context — Required Reading for All Developers**

> This section captures the relevant current architecture so all team members reason from the same baseline when designing the new storage backends.

##### Current `internal/patchstore` Architecture

The codebase already has a **backend-agnostic `PatchStore` interface** in `internal/patchstore`:

```go
// Existing contract — any new backend must implement all four methods
List(ctx) ([]PatchFileInfo, error)
Open(ctx, filename) (io.ReadSeekCloser, error)
Create(ctx, filename, data io.Reader) error
Close()
```

**Critical behavior contract** — must be preserved in all new backends:
- Missing files must return `patchstore.ErrNotFound` as the error cause (not a provider-specific error). Violating this breaks the cache's negative-caching logic.
- `Open` must return an `io.ReadSeekCloser` — the Swift backend wraps its reader in a custom `seekWithCtx` to satisfy this; new backends must do the same.

**Already implemented backends** (for reference/patterns):
- `internal/patchstore/fs` — filesystem, filters `.bz2`, skips unparseable filenames
- `internal/patchstore/swift` — authenticates on startup, custom seeker wrapper
- `internal/patchstore/s3` — MinIO client, strips `http://https://` once from endpoint input, `NoSuchKey` → `ErrNotFound`
- `internal/patchstore/postgres` — large objects, 30m read timeout, mutex for read/seek races

**New GCS/Azure/OCI/IBM backends are fully additive** — implement `PatchStore`, add one `case` branch in `configurePatchStore()` in `cmd/srv/server.go`. No other code needs to change.

##### Filename Parsing — Cross-Cutting Risk

Filename format: `livepatch-(linux-)?<kernel>-<patchVersion>(-<arch>)?.tar.bz2`

Architecture normalization already in place:
- `x86_64` → `amd64`
- `ppc64le` → `ppc64el`
- empty arch defaults to `amd64`

**Do not change the filename format** without updating: the parser regex, parse tests, and all backends that call `ParsePatchFilename`. This is listed as a high-risk change.

##### Config Wiring (`config.PatchStorageConfig`)

Current `Type` switch: `filesystem`, `swift`, `postgres`, `s3`

Adding a new provider requires:
1. New struct field(s) in `PatchStorageConfig` with `mapstructure` tag
2. Validation tag (e.g. `required_if="Type gcs"`)
3. Decode hook if non-primitive
4. New `LP_PATCH_STORAGE_*` env var bindings
5. Config fixture test + env override test

**New fields should be optional first, with stricter validation in a follow-up** to allow backward-compatible rollout.

For multi-target upload (`storage_targets` list from the epic), a new `[]StorageTarget` field will need a list-type decode hook — see how `PatchSyncConfig.MinKernelVersion` uses `minimumKernelVersionHook` as a pattern.

##### Patch Cache (`internal/patchcache`) — Awareness Required

The cache sits in front of all storage backends. Key behavior to be aware of:
- **Negative caching is intentional**: a `CachedPatch{}` entry means "no patch for this key" and prevents repeated store lookups. New backends must not try to work around this.
- **Cache key** = `kernel + architecture + tier`. Changing key shape is a migration-level change.
- **Cache invalidation** is currently a full purge after each sync cycle — no per-key invalidation.

For the multi-cloud feature: if a patch is served from a different backend (GCS vs S3), the cache layer is unaware of the source — it only caches the result. This is correct behavior and should not be changed.

##### Testing Patterns

- `internal/patchstore/testing/tests.go` has **shared backend conformance tests** — all new backends must pass these: list, create, open-not-found, hash behavior.
- Add backend-specific tests in `internal/patchstore/<provider>/`.
- Config tests go in `config/config_test.go` using fixture YAML + env override patterns already present.

##### High-Risk Changes to Flag Early

1. Altering patch filename format without a compatibility strategy
2. Returning provider-specific not-found errors instead of `patchstore.ErrNotFound`
3. Adding required config fields without a migration/backward-compatibility plan
4. Changing cache key shape without a dedicated rollout and test plan
5. Removing or weakening negative caching semantics
