# Phase 7B.1 Gap Analysis & Remediation Plan

| Priority | Area | Gap | Impact | Recommended Action |
|---|---|---|---|---|
| **P1** | Finance Operations | Second Finance principal sign-offs pending for staging drafts (`b6677e59`, `d81cb5fd`, `3751c26a`, `6c63e9ee`) | Simulated batches remain `draft` | Complete maker-checker review with second Finance principal |
| **P1** | Historical Data | `GN-5C2620CF` (`5c2620cf`) `existing_merchant_recognition` + `86` paise TCS | Isolated historical exception | Execute approved append-only correction or close as QA-only |
| **P2** | Security Scans | `govulncheck`, `trivy`, `gitleaks` not yet executed | Unscanned Go/container/git history | Run scanners in CI/WSL before production activation |
| **P2** | Backup / DR | WAL archiving (15m RPO) & offsite encrypted destination | 24h `pg_dump` RPO | Enable `archive_mode=on` & offsite `rclone` upon approval |
