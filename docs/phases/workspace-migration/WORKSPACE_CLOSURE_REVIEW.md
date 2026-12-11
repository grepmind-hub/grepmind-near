# Workspace closure review

## Settlement fixture comparison

The test-only fault trigger now grants `abashyaka_api` USAGE solely on the sequence created by that fixture and drops the trigger, function and sequence on completion. The settlement assertion itself is unchanged.

Two isolated databases were restored from the same archived synthetic fixture with its existing ownership and ACLs. Baseline A removed the migration 108 projection objects; candidate B retained them. Both used the same current settlement service and an actual `abashyaka_api` login. This compares migration objects and does not independently recreate the entire historical application binary or migration runner.

Both focused tests passed: the injected exception was reached, the batch remained reviewed, no funding allocation, simulation journal or approval event survived, and the attribution checksum and available balance were unchanged. In each database the subsequent concurrent approvals returned 200 and 409, with a single reservation of 11702 minor units. The fixture sequence was absent after cleanup and the seven live financial gates remained disabled.

## Workspace and cleanup

The founder's reference removal is retained. The approved role selection and premium mobile reference images were restored byte-for-byte from the preserved original workspace because active design documentation uses them. The original build commands document was restored and its workspace paths updated.

The removed material includes historical screenshots and evidence. Some older reports and test output paths still name removed files; those records cannot be independently verified from the new workspace alone. `AGENTS.md` names `premium_five_screens.png`, but the original contains `premium_five_screens.webp`; the restored WebP is used by the existing design validation records. It also describes the removed `ref-image/` kit. These documentation discrepancies remain open and do not establish UI acceptance.

A read-only comparison covered the mobile, three web apps, backend, API, deployment, scripts and CI paths, excluding generated and dependency directories. The original-only files found were generated IDE/build/log files and a backend executable; no missing tracked application source was identified in those scanned component paths. This is not a runtime dependency audit or a fresh full build. The complete comparison and removed-reference inventory are preserved in the local Codex task artifacts.

## Outstanding acceptance

Migration 108 and customer payment-summary changes remain uncommitted and require the remaining authenticated interfaces and financial acceptance. Their uncommitted files have also been copied to a separate local preservation archive. A development deployment candidate must use the committed baseline, not the mixed working tree. Deployment cutover and Git push remain unapproved.
