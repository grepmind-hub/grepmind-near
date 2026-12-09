# ABASHYAKA — PHASE 8B.11 Localization: EN/OR for New/Changed Service Strings + Regression

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-10-services`
**Predecessor:** Stage 8B.10 (`PHASE8B_10_NOTIFICATIONS.md`)
**Status:** **COMPLETE — Flutter l10n + tests only; no backend/schema change; shared development/production NOT modified**

---

## Scope delivered

### 1. New string table (`apps/mobile/lib/core/l10n/service_strings.dart`)

Mirrors the healthcare pattern (`healthcare_strings.dart`): a manual EN/OR map with English fallback — no ARB/codegen, consistent with the existing app. ~110 keys covering every user-visible string added or changed by 8B.6–8B.9:

| Surface | Keys |
|---|---|
| Hub (`local_services_hub_screen.dart`) | title, search hint, tagline, section headings, empty/error states |
| Service detail (`service_detail_screen.dart`) | title, mode/pricing labels, about/not-included, quotation note, CTAs, error states |
| Request form (`service_request_screen.dart`) | form labels/hints, address, photos, date, direct-pay note, review summary rows, submit feedback |
| Status tracker (`service_request_status_screen.dart`) | app bar, 16-state presentation (title+description), pipeline + quotation steps, quotation section/buttons, completion card, pro card, receipt, bottom actions, cancel/support/review/report/reschedule sheets |
| Merchant workspace (`merchant_workspace_screen.dart`) | KPI titles, the full 8B.8 action matrix, quotation sheet (line items, total, validation, disclosure), completion sheet, technician sheet, meta chips |

### 2. Locale resolution (`resolveServiceLocale`)

Priority: explicit `serviceLocaleProvider` override → signed-in user's `preferred_language` (`currentUserProvider`) → `healthcareLocaleProvider` toggle. This means a user who set Odia in Profile gets Odia on service screens without new plumbing, and the existing EN/ଓଡ଼ିଆ toggle in the doctor screens localizes service screens too. Unknown locales fall back to English (same as healthcare).

### 3. Wiring notes

- Every wired call site uses a `_t(key)` helper; English text is byte-identical to the previous hardcoded strings, so all existing widget tests (interceptors, keys unchanged) pass without expectation edits except one meta-chip label (`Quote ₹…` → `Total ₹…`, both from the string table).
- Cancel-reason payloads stay **canonical English** (`ServiceStrings.cancelReasonPayload` returns the EN text in both locales) so backend analytics/moderation see one vocabulary; only the displayed label localizes.
- Dynamic strings (names, ₹ amounts, dates, descriptions, server-provided category/service names, payment disclosures from the API) are intentionally not translated.
- The pre-existing merchant profile-edit dialog (plain `State`, not a consumer) keeps its hardcoded `Cancel` — it predates 8B and is outside this stage's surface.

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| New `test/service_localization_test.dart` (EN/OR resolution for hub/book/quotation/status keys; unknown-locale + missing-key fallback; cancel-reason payload canonicalization; healthcare EN/OR regression; 39-key probe asserting every probed key exists in both locales with distinct Odia text) | **5/5 PASS** |
| Full `flutter test` suite (incl. healthcare Phase 8A, commerce, merchant workspace, 8B suites) | **234/234 PASS** (229 after 8B.10 + 5 new) |
| `flutter analyze` on all 7 touched files | **no errors/warnings** (infos only) |
| `dart format` on touched Dart files | Applied |
| `go test ./internal/...` (sanity: no backend change this stage) | **all PASS** |

No APK built; no emulator acceptance this stage (8B.12).

---

## Decisions / assumptions

- **Manual maps over ARB/codegen** — matches the established healthcare approach; introducing `flutter_localizations`/ARB now would be a larger migration than this stage's scope.
- **User preference is the primary source** — `preferred_language` is the field Profile already writes; the healthcare toggle remains a secondary in-widget control.
- **Cancel reasons canonicalize to English** — stored payloads stay single-vocabulary for moderation/analytics while display localizes.

## Known limitations / risks

- Pre-existing `SLOT_REQUIRED` bug (customer date-picker) still open — not in this stage's scope.
- Odia translations are hand-written in this stage; a native-speaker review pass is recommended before treating them as final copy (8B.12 acceptance).
- Merchant/Admin Web portals remain English-only (unchanged from before; audit scope for 8B.11 was the mobile surface).
- Migration policy unchanged: 093–099 remain unapplied to shared dev/production.

## Recommended next task

**Stage 8B.12** — E2E acceptance (§16 synthetic scenarios), multi-emulator QA, migration apply policy, and the Phase 8B acceptance document.
