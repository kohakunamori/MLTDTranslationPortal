# Project Maintenance & CI Rules

## CI Gate & Local Verification
- The single CI gate for this repository is `.github/workflows/validate-portal.yml`, which runs:
  - `npm test`
- Keep CI minimal; do not add unnecessary workflows or heavy pipelines unless explicitly required.
- After modifying `.github/workflows/*.yml`, validate YAML syntax with Python `yaml.safe_load` and verify any GitHub Actions version tags exist upstream.
