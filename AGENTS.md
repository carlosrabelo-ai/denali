# STOP — DO NOT READ THIS PROJECT

**ACCESS RESTRICTED FOR AI AGENTS.** Do not read, list, search, index, summarize, or modify any files in this repository unless the user has explicitly authorized you to work on **Denali** in the current request. If you opened this directory incidentally or without explicit permission, stop immediately and inform the user that `AGENTS.md` restricts access to this project.

---

# Denali — Agent Instructions

**STOP.** Before proposing, creating, or modifying any file in this repository, read `specs/INDEX.md` and `specs/000-constitution.md`.

## Mandatory Rules

1. **Specs are the single source of truth**: Every package boundary, type, route, file format, error message, and task lives in `specs/`. Do not improvise behavior outside the active spec.
2. **Strict spec lifecycle**:
   - Never write source code or tests for any spec marked `draft` or `specified`.
   - Follow numeric order in `specs/INDEX.md`. At most one spec may be `implementing` at a time.
   - Inside the active `implementing` spec, implement only its first unchecked task (`- [ ] NNN.M`), verify it, check the box, and stop (one commit per task).
3. **Go 1.20.14 compatibility**: Windows binaries target Windows Server 2008 R2 and Windows 7 (Windows 6.1). Do not use standard-library packages or language features added after Go 1.20 (`slices`, `maps`, `log/slog`, `cmp`, range-over-func/int).
4. **Language**: Code, comments, logs, on-disk filenames, and client API JSON are English. UI strings come only from the `en`/`pt` localization catalogs.
5. **Verification**: Keep `make test && make quality` green after every task (and run `make build-windows` when touching Windows code, once `002` is in place).
