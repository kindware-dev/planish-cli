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
- uses: kindware-dev/planish-cli@v0.1.0
  with:
    version: v0.1.0
    environment: staging
    repository: web          # the name declared in Planish
  env:
    PLANISH_URL: ${{ vars.PLANISH_URL }}
    PLANISH_CI_KEY: ${{ secrets.PLANISH_CI_KEY }}
```

Inputs: `environment` (required), `repository` (the name declared in Planish; defaults to the
GitHub repository's name), `revision`
(defaults to `github.sha`), `delivery-id`, `clone`, `version`, `strict`. Planish unreachable or
refusing never fails the job unless `strict: true`.

## Other CIs and your machine

```bash
curl -fsSL https://raw.githubusercontent.com/kindware-dev/planish-cli/v0.1.0/install.sh | sh -s v0.1.0
```

installs that release in `~/.local/bin` after checking it against the release's `checksums.txt`
(`sh install.sh v0.1.0 /usr/local/bin` for another directory; `latest` instead of a version takes
the newest). Pin a version in CI, so a new release never changes a pipeline by itself. Or, with Go:
`go install github.com/kindware-dev/planish-cli/cli/cmd/planish@v0.1.0`.

In every CI: a full clone (the checks need the history), `PLANISH_URL`, and `PLANISH_CI_KEY` in the
CI's secret variables. The repository and environment names are the ones declared in Planish.

GitLab CI:

```yaml
planish:
  stage: deploy
  variables: { GIT_DEPTH: 0 }
  script:
    - curl -fsSL https://raw.githubusercontent.com/kindware-dev/planish-cli/v0.1.0/install.sh | sh -s v0.1.0
    - ~/.local/bin/planish deploy --environment staging --delivery-id "$CI_PIPELINE_ID-$CI_JOB_ID"
        --revision "web=$CI_COMMIT_SHA" --ci-provider gitlab --run "$CI_JOB_URL"
```

Bitbucket Pipelines, a step to add after the deployment step of the pipeline that deploys (a
branch, a tag or a `custom` one):

```yaml
- step:
    name: Planish
    clone:
      depth: full
    script:
      - curl -fsSL https://raw.githubusercontent.com/kindware-dev/planish-cli/v0.1.0/install.sh | sh -s v0.1.0
      - ~/.local/bin/planish deploy --environment staging
          --delivery-id "$BITBUCKET_BUILD_NUMBER-$BITBUCKET_STEP_UUID"
          --revision "web=$BITBUCKET_COMMIT" --ci-provider bitbucket
```

`PLANISH_URL` and `PLANISH_CI_KEY` (secured) as repository variables.

### What `planish deploy` prints

```json
{"delivery_id": "412-1", "created": true, "checked": 2, "repositories_without_clone": null, "sent": 2, "refused": null}
```

| | |
|---|---|
| `created` | `true`: a new deployment; `false`: this delivery id was already received, nothing changes |
| `checked` | associations of the app's reports checked with git against what was deployed |
| `repositories_without_clone` | deployed repositories with associations but no `--clone` here: not checked |
| `sent` | results Planish accepted |
| `refused` | results Planish refused, with the reason (for example an association edited meanwhile) |
| `error` | only when Planish could not be reached or refused the deployment; the command still exits 0 unless `--strict` |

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
