# Promises

A promise is one sentence about what Gavel does for a person, with the check
that shows it. They live in `list/*.yml`, one file per feature; the fields are
read by `tools/promises/` (`list.go`).

Only the owner changes `list/`. If a change does not fit in it, ask.

- `broken.yml`: ids of promises that the product does not keep today.
- `untested.yml`: ids of promises that no end-to-end test proves yet.

Both files only get shorter: an id leaves when a test proves it, and it never
comes back. Only a promise that is new in the list may enter.

A promise is proven when an end-to-end test that passed has its id in its name
(for example `tokens-01`). The suites are in `apps/cli/test/e2e/`,
`apps/server/test/e2e/` and `apps/web/e2e/`; set `E2E_RESULTS` to keep the
results of a suite in a file.

Commands (see the `promises-*` targets in the `Makefile`):

```bash
make promises-list
make promises-kept BASE=origin/main
make promises-proven RESULTS="<result files>"
```

CI runs them in the job `promises` of `.github/workflows/ci.yml`.
