# planish CLI

Tells Planish what you deployed, and checks with git whether the fixes of your
bug reports are in it, so that Planish can suggest asking your testers to check again.

The CLI never says a fix is present: it says whether the **git traceability conditions** are met,
following the rules in [`docs/CONTRACT-FIX-TRACEABILITY.md`](docs/CONTRACT-FIX-TRACEABILITY.md).
It runs `git` on your clone and sends Planish commit SHAs, patch-ids and results, never your code.

## GitHub Actions

After your deployment step, in a job with a full checkout:

```yaml
- uses: actions/checkout@v5
  with:
    fetch-depth: 0
# … your deployment …
- uses: kindware-dev/planish-cli@v0
  with:
    environment: staging
  env:
    PLANISH_URL: ${{ vars.PLANISH_URL }}
    PLANISH_CI_KEY: ${{ secrets.PLANISH_CI_KEY }}
```

Inputs: `environment` (required), `repository` (defaults to the repository's name), `revision`
(defaults to `github.sha`), `delivery-id`, `clone`, `version`, `strict`. Planish unreachable or
refusing never fails the job unless `strict: true`.

## Other CIs and your machine

```bash
curl -fsSL https://raw.githubusercontent.com/kindware-dev/planish-cli/main/install.sh | sh
```

installs the latest release in `~/.local/bin` after checking it against the release's
`checksums.txt` (`sh install.sh v0.1.0 /usr/local/bin` for a given version and directory). Or, with
Go: `go install github.com/kindware-dev/planish-cli/cli/cmd/planish@latest`.

GitLab CI:

```yaml
planish:
  stage: deploy
  variables: { GIT_DEPTH: 0 }
  script:
    - curl -fsSL https://raw.githubusercontent.com/kindware-dev/planish-cli/main/install.sh | sh
    - ~/.local/bin/planish deploy --environment staging --delivery-id "$CI_PIPELINE_ID-$CI_JOB_ID"
        --revision "$CI_PROJECT_NAME=$CI_COMMIT_SHA" --ci-provider gitlab --run "$CI_JOB_URL"
```

Bitbucket Pipelines: the same two commands, with `$BITBUCKET_BUILD_NUMBER` and `$BITBUCKET_COMMIT`
(set `clone: depth: full`).

## Commands

| | |
|---|---|
| `planish deploy` | records a deployment and checks the associated fixes (CI key in `PLANISH_CI_KEY`) |
| `planish link REPORT COMMIT\|RANGE…` | associates commits with a report (personal token in `PLANISH_TOKEN`) |
| `planish status REPORT` | the report's result and the suggestion to ask the tester |
| `planish fingerprint`, `planish check` | the git checks alone, offline |

The server comes from `--server` or `PLANISH_URL`; credentials only from the environment. Details:
[`cli/README.md`](cli/README.md).

## Verifying a release

Every archive is listed in `checksums.txt` and carries a GitHub build provenance attestation:

```bash
gh attestation verify planish_linux_amd64.tar.gz --repo kindware-dev/planish-cli
```

## License

MIT
