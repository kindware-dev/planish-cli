# planish CLI

Computes fix-traceability fingerprints and checks with git, and sends them to Planish. The rules
it implements are `docs/CONTRACT-FIX-TRACEABILITY.md`; the CLI never says a fix is present, only
whether the git traceability conditions are met.

## Install

Released builds: see `publish/README.md` (the public README), `install.sh` with a pinned version.
From this repository (Go 1.25 or later):

```bash
cd cli && go build -o planish ./cmd/planish
```

It needs `git` and a **full clone** (a shallow one is unshallowed once, or the checks are
`impossible: shallow history`).

## Configuration

| | |
|---|---|
| `PLANISH_URL` or `--server` | the Planish server; there is no default |
| `PLANISH_CI_KEY` | the app's CI key, for `deploy` (create one with `POST /v1/apps/<workspace>/<app>/ci-keys`) |
| `PLANISH_TOKEN` | your personal token, for `link` and `status` |
| `PLANISH_APP`, `PLANISH_REPOSITORY` | defaults for `--app` and `--repository` |

Credentials are read from the environment only, never from arguments, so they stay out of CI logs.

## In the CI, after each deployment

```bash
planish deploy --environment staging --delivery-id "$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT" \
  --revision web="$GITHUB_SHA" --ci-provider github --run "$GITHUB_RUN_ID"
```

It records the deployment, checks every association of the app's reports for the deployed
repositories it has a clone of (`--clone NAME=DIR`, default `.` for a single repository), and sends
the results. Sending the same `--delivery-id` again changes nothing. Planish unreachable or
refusing never fails the deployment: the command warns and exits 0, unless `--strict`.

## On your machine, when you fix a report

```bash
planish link --app acme/kiddo --repository web 5i4DnF HEAD~2..HEAD
planish status --app acme/kiddo 5i4DnF
```

`link` associates the commits with the report, with their fingerprint, and checks them against the
latest deployment of each environment whose revision is in your clone. `status` shows the report's
result in its environment and, when every condition holds, the suggestion to ask the tester.

## Offline

```bash
planish fingerprint COMMIT...                      # the association's fingerprint
planish check --fingerprint fp.json --target REV   # the three checks against a revision
```

Every command prints JSON. Exit status: 0 done (an `impossible` result included), 1 refused
(fingerprint refused, Planish refusing a `link` or `status`, or `deploy --strict`), 2 bad arguments.

## Tests

```bash
go test ./...
```

The suite builds every scenario of the contract's section 7 with its own repositories and compares
with the contract's tables, read from `docs/`.
