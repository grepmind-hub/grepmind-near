# ABASHYAKA — PHASE 8C.11 Performance, Privacy & Accessibility Hardening

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.10 (`PHASE8C_10_NOTIFICATIONS.md`)
**Status:** **COMPLETE (measured + hardened + tested) — no production changes; no migration**

---

## Scope delivered (Tasks 11 + 12 of the Phase 8C prompt)

Audit-driven hardening across the 8C surfaces: measure first, fix what the audit actually found, prove with tests.

### 1. Reduced motion (fixed)

- `SkeletonLoader` now renders a static placeholder when `MediaQuery.disableAnimationsOf` is set (no shimmer) — covers every skeleton/PremiumNetworkImage placeholder app-wide.
- Nearby radar sweep: controller no longer repeats unconditionally; `didChangeDependencies` starts it only when animations are enabled and parks it at a static pose (0.65) under reduced motion (also reacts to mid-session toggles).
- Already-correct behaviors retained: Home staggered entrance + press scale and the campaign carousel already honored `disableAnimationsOf`.

### 2. Large-text safety (fixed + proven)

- New `scaledRailHeight(context, base)` helper (text-scale proportional, clamped 1.0–1.8×) applied to all fixed-height horizontal rails added in 8C.6–8C.8 (Explore collections/items/offers, Saved recently-viewed/following, My Activity buy/book rails).
- New widget test pumps My Activity in a **dark theme at 2.0× text scale** — renders all sections with zero overflow exceptions.

### 3. Localization of 8C surfaces (Task 11 EN/OR)

- New `lib/core/l10n/experience_strings.dart` (~45 keys EN/OR) following the established healthcare/service pattern (override → user `preferred_language` → healthcare toggle), wired into: Explore rail headings + place counts, Saved recently-viewed/typed sections/following/clear-history dialog/tooltips, My Activity (titles, buy/book sheets, invoice actions, empty/error states), Nearby “View doctor” CTA, and the save/price-alert toggle buttons + snackbars.
- Server notification copy remains English (documented limitation; titles/bodies are merchant/business-authored content).

### 4. Performance measurements (executed, honest conditions)

15 reps each, 10 Dec 2026. **Server-direct** (host → api container bridge, no tunnel):

| Endpoint | p50 | p95 | Target | Verdict |
|---|---|---|---|---|
| `GET /experience/home` | 21ms | **23ms** | <500ms | PASS |
| `GET /search` | 27ms | **28ms** | <300ms | PASS |
| `GET /search/suggestions` | 17ms | **20ms** | <200ms | PASS |
| `GET /experience/explore` | 24ms | **27ms** | — | PASS |

**Public URL via Cloudflare tunnel** (adds ~250ms baseline to every call): home p95 281ms (PASS), search p95 276ms (PASS), suggestions p95 329ms (misses the 200ms target on tunnel overhead alone), explore p95 327ms. Server-side time is 20–30ms throughout; the autocomplete miss is transport, not queries — no query optimization was warranted (pg_trgm/PostGIS indexes from 8C.2 already serve these paths). Reported as measured; targets are not claimed met end-to-end for suggestions.

Already-strong foundations confirmed by audit (no changes needed): `CachedNetworkImage` disk caching in `PremiumNetworkImage`, 300ms search debounce + `CancelToken`, sequence-guarded stale-request suppression (home/nearby), cursor pagination on listings, pull-to-refresh + retry states on all new screens, skeleton loading throughout.

### 5. Contrast audit (executed)

WCAG ratios computed from the shipped tokens — **every checked pair passes ≥4.5:1 in both modes** (minimum: light accent-on-card 4.95:1; dark pairs range 6.17–17.79:1). No token changes required.

### 6. Security/privacy regression (Task 12 verification)

- Existing isolation suites re-run green: saved/follows cross-account (8C.7), activity cross-account (8C.8), engagement gates (8C.10), admin aggregate-only analytics.
- New assertion in `TestAdminExperience`: analytics response body contains no `user_id` (aggregate-only contract).
- Financial gates untouched; `TestServiceFinancialIsolation` baseline unchanged (full-suite failures remain the same 4 pre-existing HEAD failures).

## Tests executed (10 December 2026)

| Check | Result |
|---|---|
| Flutter analyze (all touched files incl. new l10n) | clean |
| Widget suites: my_activity (incl. **dark + 2.0× text** overflow test), saved, saved_experience, explore, nearby, home | **PASS** |
| Go: `TestAdminExperience` (now with privacy assertion), `TestEngagementNotifications` | **PASS** |
| Latency measurements (above) | executed; server-direct all PASS |
| Contrast computation (above) | executed; all PASS |
| Device | APK `1a5693c0…88d` installed on 5554/5556/5558; clean launch + Home render on 5554 (screenshot). Radar/static-pose and 2×-text device captures not taken (widget-level proof instead; emulator degradation persists) |

## Decisions / assumptions

- **Measure-then-fix**: only genuine gaps were changed (radar/skeleton reduced-motion, rail heights, EN-only strings). Image caching, debounce, cancellation, retry states, and contrast were already correct and are documented as verified rather than churned.
- **Tunnel latency reported separately** from server latency to avoid false PASS/FAIL claims against the prompt targets.
- Localization covers the 8C-added surfaces; legacy screens keep their existing strings (healthcare/service l10n already shipped in earlier phases).

## Known limitations / risks

- No server-side thumbnail variants exist (client disk cache only); originals download once per device.
- Autocomplete end-to-end p95 via tunnel (329ms) exceeds the 200ms target due to transport baseline; revisit if the tunnel path changes.
- Device-level reduced-motion/2×-text visual captures outstanding (widget proof in place).

## Recommended next task

**Stage 8C.12** — Full regression, staging acceptance & rollback readiness: complete Go/Flutter/web suites, consolidated APK, coordinated backup/rollback rehearsal, and the Phase 8C acceptance report.
