# Contributing to CNC Controller

Thank you for your interest in contributing! Before opening a pull request, please review our engineering standards and workflow below.

## Core Engineering Principles

1. **Test-Driven Development (TDD) First:**
   - Write tests **before** implementation.
   - Any geometry, CAM, arc (`G2`/`G3`), Bezier flattening, coordinate-transform, or G-code parsing code **must** include thorough unit, boundary/edge-case, and (where applicable) fuzz or golden-file regression tests.
   - Controller streaming, `M6` tool changes, probing (`G38.2`), and error recovery must be tested against the in-memory `FakeGrblMachine` simulator.
2. **Dependency Injection & Fail Fast:**
   - Keep business logic environment-agnostic. Inject Serial/TCP transports, clocks, file/network fetchers, and geometry engines through interfaces at the composition root.
   - Validate required configuration at startup; never silently fall back or degrade.
3. **Shop-Floor Safety Invariants:**
   - Maintain the **exclusive machine-connection lock** so only one session can control an active machine.
   - Always retract Z to a safe clearance height before XY rapid moves in automated routines.
   - Never allow OTA updates while a machine is connected or a job is active.

## Pull Request Workflow

1. Fork the repository and create a feature branch from `main`.
2. Ensure all tests and linters pass locally via `task test` (once `Taskfile.yml` is in place).
3. Keep PRs focused and well-scoped; include tests demonstrating the fix or new behavior.
4. Use [Conventional Commits](https://www.conventionalcommits.org/) for commit messages (e.g., `feat(cam): ...`, `fix(streamer): ...`, `test(gcode): ...`).

## Versioning & Releases

- `VERSION` holds only the bare semantic version (`X.Y.Z`).
- Do not manually bump `VERSION` or create release tags in PRs; releases are automated via `.github/workflows/release.yml`.
