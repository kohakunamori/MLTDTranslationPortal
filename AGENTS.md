# Project Maintenance & CI Rules

## CI Gate & Local Verification
- The single CI gate for this repository is `.github/workflows/validate-portal.yml`, which runs:
  - `npm test`
- Keep CI minimal; do not add unnecessary workflows or heavy pipelines unless explicitly required.
- After modifying `.github/workflows/*.yml`, validate YAML syntax with Python `yaml.safe_load` and verify any GitHub Actions version tags exist upstream.

## Repository Hygiene & Anti-Noise Rules
- **No engineering-process litter in Git**: Never commit one-off agent handoffs (`HANDOFF.md`, `COMMIT_MESSAGE.txt`, `git-log.txt`), pre-revert/backup copies of source or docs, temporary pilot/audit scratch scripts, raw CI/debug dumps, dated point-in-time status/merge snapshots, or unimplemented speculative drafts. Keep all temporary captures, scratch scripts, logs, and experiments in ignored `local-data/` (or OS temp), and clean up temporary git worktrees/branches when finished.
- **Update canonical docs in place**: Keep durable architecture, contract, and design findings in their canonical documents rather than creating dated snapshot copies or cross-repository doc backups (each repository owns its own documentation).
- **Retire cleanly — delete, don't hoard**: When a script, workflow, tool, or doc is superseded, delete it from the working tree and rely on Git history for lookup rather than keeping `legacy-tools/` or `archive/` dumping grounds. Before deleting, grep for active callers and update synchronized configs, tests, and docs in the same change.
- **Pre-commit hygiene gate**: Check `git status` and `git diff --stat` before committing; every new or retained tracked file must have an active runtime, CI, test, or durable-documentation consumer, with zero scratch leftovers and zero dangling references.
