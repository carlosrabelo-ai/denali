# NNN — Title

- Status: `draft`
- Depends on: `000`

## Goal

One sentence: the observable capability that exists when this spec is done (what a human can run or see).

## Invariants

Rules inherited from [000-constitution.md](000-constitution.md) that this spec must keep true. Add only the constraints that are specific here (Go packages, types, interfaces, build tags such as `//go:build windows` or `//go:build !windows`, memory/file bounds, error handling).

## Behavior

The rules a caller can observe: public Go packages, structs, interfaces, function signatures, HTTP routes, JSON payloads, CLI flags, return values, side effects, and exact error strings. Numbers, formulas, and semantics live in this file. This text does not point at another implementation.

## Acceptance

The tests and human checkpoints that lock the rules above. Name the Go test files (`internal/<pkg>/<pkg>_test.go`), `Test*` function names, CLI/demo commands, and `make test` / `make quality` checks that verify each rule. When this spec exposes a usable surface, include at least one human-runnable checkpoint (binary, CLI, web endpoint, or named test) — not "files under `docs/` exist". If the checkpoint is only a named test (no CLI yet), say so explicitly. Weak "files exist / non-empty" acceptance is allowed only on documentation specs.

## Out of scope

What stays in a later spec. Name the spec id.

## Tasks

Check a box only in the change that implements that task. One change implements one task and stops. Set this spec to `done` in [INDEX.md](INDEX.md) only when every box is checked. Prefer one git commit per task. Keep each task atomic — do not join independent deliverables with "and".

- [ ] NNN.1 Short name — what becomes true, and which test or command locks it.
