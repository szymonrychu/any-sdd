# Memory

Non-obvious decisions, newest last. Each entry: date, decision, why.

- 2026-12-08: any-sdd copies and trims any-rag's config, auth, login and web code instead of sharing a Go module (S-296 Q1): a shared module couples release cycles of two repos for a few thousand lines. The cost is drift: security fixes in the copied packages are ported by hand.
- 2026-12-08: CI installs tools through jdx/mise-action and runs mise tasks, so local and CI toolchains match (one pin in mise.toml); gitleaks runs as the pinned CLI from mise, not gitleaks-action, which needs a license key for organisations.
- 2026-12-08: Version defaults come from runtime/debug.ReadBuildInfo when ldflags are absent, so `go install` builds report something useful.
- 2026-12-08: `cli.ExitCode` maps `*ConfigError` (78) and `*UsageError` (2) through errors.As; any-rag's config.ErrInvalid sentinel is not copied until the config package lands.
- 2026-12-08: There is no "spec" document kind: the plan document is the spec document, so DocKinds are plan, research, impl_plan, retro.
