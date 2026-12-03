---
paths:
  - "ui/**"
---

# Frontend Architecture and Refactoring

Follow layer-by-feature and unidirectional dependencies:

```text
types/ & utils/ & api/  ──▶  components/ & contexts/  ──▶  features/  ──▶  App.tsx
```

- `ui/src/api/`: domain-split API client mirroring `pkg/server/api/` (`http.ts`, `workspaces.ts`, `resources.ts`, `codeserver.ts`, `system.ts`, and `diagnostics/`), re-exported via `index.ts`. Do not add a monolithic `client.ts`.
- `ui/src/types/`: shared domain models and cross-feature navigation selection types; keep components and sibling features decoupled.
- `ui/src/utils/`: pure, framework-light helpers.
- `ui/src/components/`: reusable cross-feature UI primitives; never import from `ui/src/features/`.
- `ui/src/features/`: feature-owned folders. Diagnostics has a shell, shared components/hooks, and one folder per diagnostic module.

## Component Decomposition

- Expose each feature's main entry via `index.tsx`; keep it focused on layout/tab orchestration rather than inline tables or forms.
- Split large views into focused section components such as `*SummaryCards.tsx`, `*Tab.tsx`, `*QueryBar.tsx`, `*MatchCard.tsx`, and `*Tables.tsx`. Nest multi-layer views such as `vm-inspector/topology/`, with an `index.tsx` skeleton and one component per layer.
- Extract complex state, fetch, and clipboard workflows into `use<Feature>.ts`; deduplicate feature-local formatting/parsing into `helpers.ts`, or `ui/src/utils/` when shared across features.
- Keep pure utility functions out of component files (`react-refresh/only-export-components`), destructure optional object props before `useCallback` dependencies (`react-hooks/preserve-manual-memoization`), and avoid synchronous `setState` directly inside effects where possible (`react-hooks/set-state-in-effect`).
- Keep `/logs` root-scoped in `ui/.gitignore`, not bare `logs`, so `ui/src/features/diagnostics/logs/` is not ignored.
