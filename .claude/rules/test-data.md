---
paths:
  - "**/*_test.go"
  - "**/testdata/**"
  - "ui/src/**/*.test.*"
---

# De-identify All Test Data

Before you create or edit any `_test.go` file, test fixture, or `testdata/` file, make sure every value in it is fictional. Test data is committed to git history and cannot be fully removed later, even if the file is fixed in a later commit.

Real support bundles and running simulator versions are fine for **checking** a change locally (for example, in a throwaway `zz_*_test.go` or a temp directory that is deleted afterwards). Never copy values from them into committed tests.

## Never Use Real Values For

- Customer, company, site, or project names (including inside bundle file names and workspace names, e.g. `<customer>-test_harvester-v1.7.3_pre.zip`).
- Namespaces, VM, PVC, Pod, node, and host names taken from a real cluster.
- Support bundle UUIDs, `projectNamespaceUUID`, cluster IDs, and other identifiers.
- Exact bundle creation times or event timestamps copied from a real bundle.
- Issue/ticket numbers or URLs from internal trackers (`SURE-*`, customer cases) and issue descriptions.
- IP addresses, MAC addresses, domains, hostnames, emails, user names, and credentials, tokens, or certificates of any kind.

## Use Instead

- Generic names: `node-1`, `vm1`, `web-01`, `team-a`, `default`, `example`, `example-test`.
- Obviously fake identifiers: `11111111-2222-4333-8444-555555555555`, `aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee`.
- Round, made-up timestamps: `2026-01-10T08:00:00Z`.
- Documentation-only addresses: `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `example.com`, `00:00:5e:00:53:xx`.
- Upstream names that are public and generic are fine: CPU models (`Cascadelake-Server`), Kubernetes/Harvester/KubeVirt/Longhorn resource kinds, labels, reasons, and public image names.

## Check Before Finishing

Grep the changed test files for anything that came from a real environment, such as names you saw in a real bundle, a simulator version, or the user's message:

```bash
git diff --cached -- '*_test.go' '**/testdata/**' | grep -n -i -E '<names you saw in the real data>'
```

Apply the same rule to code comments and examples near the tests, such as doc comments that show sample file names.
