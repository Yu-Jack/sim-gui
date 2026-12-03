---
paths:
  - "pkg/server/api/**"
  - "pkg/server/mcp/**"
---

# Keep Agent Skills in Sync with the API and MCP Tools

`.claude/skills/sim-gui-harvester-triage/SKILL.md` documents the `sim_*` MCP tools and the equivalent REST `curl` fallbacks. When you add, remove, rename, or change a route, request/query parameter, required field, default, or output of anything under `pkg/server/api/` or `pkg/server/mcp/`:

- Update the "MCP Tool Parameter Quick Reference" table and the `curl` fallback list in `SKILL.md` in the same change.
- Re-check against the code, not memory: MCP input structs and `Description` strings in `pkg/server/mcp/tools_*.go`, and routes plus query/body parsing in `pkg/server/api/*`.
- Verify that MCP-only options (such as `section`, `diffOnly`, `vmName` for live migration) are not documented as REST options, and vice versa.
- Verify file paths and output locations mentioned in the skill (for example kubeconfig paths) still match the implementation.
- If a new tool or endpoint is added, add it to the skill; if the skill needs no change, say so in the final summary.
