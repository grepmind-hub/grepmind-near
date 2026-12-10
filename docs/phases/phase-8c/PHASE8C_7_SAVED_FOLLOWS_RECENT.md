# ABASHYAKA — PHASE 8C.7 Favorites, Recently Viewed & Follows

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.6 (`PHASE8C_6_EXPLORE_NEARBY.md`)
**Status:** **COMPLETE (backend + Flutter) — device verification PARTIAL (emulator degradation blocked populated-Saved capture; see Device verification). Production NOT modified.**

---

## Scope delivered (Task 7 of the Phase 8C prompt)

Saved items now span typed entities (business / product / service / doctor), businesses can be **followed** (distinct from favorited), and recently-viewed history is manageable (remove one / clear all) — all strictly scoped to the authenticated customer.

### 1. Migration 106 (`backend/migrations/106_saved_items_follows.sql`, dev-applied only)

- `customer_saved_items` — typed saves (user, entity_type ∈ business/product/service/doctor, entity_id, denormalized business_id). Legacy `favorites` rows backfilled as business saves.
- `customer_follows` — followed businesses (user, business).
- Legacy `favorites` table/endpoints untouched; Go handlers **dual-write** both stores (typed save/delete of a business mirrors `favorites`; legacy toggle mirrors back, best-effort so older test schemas without the new table keep working).

### 2. Endpoints (`backend/cmd/api/customer_saved.go`, all `requireAuth`)

| Endpoint | Behaviour |
|---|---|
| `GET /customer/saved` | Grouped typed saves resolved against current eligibility (gone entities omitted), newest first |
| `POST /customer/saved` | Validates eligibility first (404 unavailable) → upsert; business dual-writes `favorites`; emits engagement event server-side |
| `DELETE /customer/saved/{entityType}/{entityId}` | Removes save (+ legacy favorite for businesses) |
| `GET /customer/follows` | Followed businesses resolved live |
| `POST /customer/follows/{businessId}` | Toggle follow (404 when business ineligible) → `{following}` |
| `GET /experience/recently-viewed` | Viewed listings/products/services resolved live; **empty when opted out** (same rule as Home) |
| `DELETE /experience/recently-viewed` | Clear all viewing history for the user |
| `DELETE /experience/recently-viewed/{entityType}/{entityId}` | Remove one history item |

### 3. Flutter

- **New `saved_items_provider.dart`**: `SavedExperienceNotifier` (typed groups + follows + recently-viewed; silent reloads after mutations; removals update local state immediately) and a reusable **`SavedToggleButton`** (bookmark reflecting server state; sign-in guard with snackbar; optional fixed colors for legacy fixed-light screens).
- **Saved screen rework** (existing business cards/filter chips/curated empty fallback preserved): composed sections — Recently viewed rail (per-item remove × + confirmed Clear), saved businesses, Saved products, Saved services (price range), Saved doctors, Following rail (Unfollow). Pull-to-refresh reloads all stores. Subtitle counts all typed saves.
- **Detail wiring**: `SavedToggleButton` on ProductDetail (replacing a decorative local-only heart), DoctorProfile (white pair on the teal header), and per-service rows on ServiceProScreen (whose header bookmark now reflects the shared favorites store instead of local state). BusinessDetail gained a **Follow** header button (person-add → registered/teal when following) beside Favorite/Share.
- **Viewed emissions** (previously missing everywhere): business/product/doctor/pro detail opens now record `listing_viewed`/`product_viewed` for signed-in customers, feeding recently-viewed + trending.

### 4. Contract

`api/openapi.yaml` (CRLF preserved, 318 paths): 6 new path entries above.

## Tests executed (10 December 2026)

| Check | Result |
|---|---|
| `TestCustomerSavedItemsFollowsRecentlyViewed` (typed saves incl. doctor, 400/404 validation, dual-write both directions, follow toggle + list, recently-viewed list/remove/clear, opt-out hides history but not saves, cross-account isolation, unauthenticated 401) | **PASS** |
| Regressions: `TestExperienceHome`, `TestRecommendationsEngine`, `TestUniversalSearch`, `TestExperienceExplore`, `TestNearbyDoctors` | **PASS** |
| Full Go suite | **4 pre-existing HEAD failures only** (same baseline; auth flake absent this run) |
| Flutter widget tests: new `saved_experience_test` (composed sections render; empty sections hidden), existing saved/home/explore/nearby/business-detail/search suites | **PASS (24/24 in batch)**; analyze clean on touched files |
| One existing assertion updated intentionally: Saved subtitle copy `3 places bookmarked` → `3 saved` (count now spans typed saves) in `saved_screen_test.dart` | updated |

Bug caught by tests: legacy-toggle mirror insert failed on ambiguous `$2` typing (text vs uuid targets) — fixed with explicit casts; test then passes.

## Device verification — PARTIAL (emulator degradation)

APK `a801a648…abb21` built and installed on `emulator-5554` (Pixel_8), `emulator-5556`, `emulator-5558` — Success ×3.

**Verified on 5554:**
- Business detail renders the new Follow button; tapping it (bounds-mapped via uiautomator: center 838,206) toggled following **server-side** — `customer_follows` row present in dev DB, nginx `POST /customer/follows/{id}` 200, and the button’s persisted state read back as “Following” (tooltip + registered-icon) across navigations.
- Detail-open emission landed: `listing_viewed` engagement row in dev DB.
- Device received non-empty payloads for the follow/recently-viewed silent reloads (`GET /customer/follows` 200/484B, `GET /experience/recently-viewed` 200/494B in nginx logs).
- Saved screen empty state (curated fallback) renders correctly when no data exists; skeleton loading state works.

**Blocked this session (honest):** populated Saved sections and doctor/product bookmark taps could not be captured. The emulator’s synthetic-input pipeline degraded badly during verification (taps executing out of order/minutes late, screens appearing stale, cold-start list loads not issuing requests within long observation windows despite the app otherwise polling normally). Navigation taps repeatedly lost the gesture arena to scroll on the detail header, and product-card taps were unreliable, so the doctor-profile bookmark flow could not be driven to completion. The identical `SavedToggleButton` component is exercised by widget tests (Saved typed sections render + toggle semantics) and the follow button (same provider) was proven end-to-end on device; endpoint behavior is fully covered by the Go test above.

Evidence: `docs/phases/phase-8c/screenshots/8c7-*.png` (following state, business detail, empty Saved). Re-verify populated Saved + doctor bookmark on a healthy emulator session before relying on those captures.

## Decisions / assumptions

- **Legacy favorites retained + dual-written** rather than migrated destructively — existing clients/flows keep working; typed store is the new source of truth.
- **Server-side engagement emission** for typed saves (mobile emission removed for the new paths to avoid doubles; legacy toggle keeps its mobile emission).
- **Opt-out hides recently-viewed reads only** — explicit saves/follows are user actions, not targeting, so they remain visible/working (consistent with Home buy-again treatment).
- ProductDetail’s previous heart was local-only decoration; it is replaced by the persistent bookmark (visual change noted intentionally). ServiceProScreen’s header bookmark is now wired to the shared favorites store.
- One dev DB `listing_viewed` + follow row were created by the device verification itself (real user session data, not seeds).

## Known limitations / risks

- Migration 106 applied to **development DB only** (backup: `/tmp/opencode/8c7-backup/abashyaka-pre-8c7.dump`); production promotion pending separate approval.
- Populated-Saved visual verification outstanding (above) — recommend a short healthy-emulator session: save doctor + product, then capture Saved sections light/dark.
- `SavedToggleButton` business-type usage is intentionally not supported (businesses use the favorites store via existing heart/bookmark wiring); the notifier’s `isSaved` covers product/service/doctor.
- Cross-account safety relies on per-user endpoints (requireAuth) + fresh loads on screen init; no client-side cross-account caching exists to leak.

## Recommended next task

**Stage 8C.8** — Buy Again / Book Again / My Activity unification (revalidated re-order/re-book entry points + unified activity timeline), reusing the 8C.4 home rails and 8C.7 entity resolution.
