## Summary

Describe what this PR changes and why.

## Checklist

- [ ] Tests were written first (TDD) and cover boundary/edge cases
- [ ] `task test` passes locally
- [ ] No hardcoded environment branches (`if env == ...`); dependencies are injected
- [ ] Shop-floor safety invariants respected (exclusive machine lock, safe Z retracts, OTA blocked during active jobs)
- [ ] Documentation updated if applicable
