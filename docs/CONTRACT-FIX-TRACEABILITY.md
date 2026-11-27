# Contract: V1 git checks for fix traceability

Status: draft, seventh review (V1 audit, 25–26 Nov 2026, two correction cycles; V2 closing audit, 26 Nov 2026). Branch `feat/fix-traceability`. Implements the
V1 of the architecture v2.0 ("Traçabilité des corrections et des déploiements"). Sections 3 to 6
are reproduced by `docs/lab/fix-traceability-lab.sh`, which fails when a result differs from this
contract; section 7 says which scenarios are not in the lab and why. Section 11 (Planish's side)
is not covered by the lab: its tests belong to the Django implementation.

## 1. What this contract guarantees, and what it does not

It guarantees that, for the same repository state, the same association and the same target
revision, the CLI returns the same three results, computed with the commands of sections 3 and 4,
whatever the git configuration of the machine that computed the fingerprint and of the machine
that runs the checks; and that a git failure is never read as a negative or positive answer.

The consistency check (section 4.5) is partial and is never presented as a check of the whole
fingerprint. It compares the stored ids of every associated commit present in the checking clone,
and the whole-change ids when all of them are present. A divergence that changes every id, such as
another git version, is therefore caught through any present commit. A divergence confined to the
ids of a commit absent from the clone is not caught (35c), and neither is one when no associated
commit is present (section 8).

A change whose diff holds a NUL byte gets no fingerprint (section 3.4). A NUL byte elsewhere in the
file, on a line the change does not touch, is not in the zero-context diff and does not prevent one
(38b).

It does not guarantee that a fix is present, works, or was deployed. The results describe git
history and patch identity only:

- **History** says whether the associated commits are ancestors of the target. A commit can be an
  ancestor and its change be gone (reverted, rewritten, undone by hand).
- **Patch** says whether a commit with the same patch-id exists in the target's history. A patch-id
  is the hash of a zero-context diff **without its line numbers and without whitespace**: the same
  edit at another place in a file, or the same lines typed by someone else, has the same patch-id.
  It says nothing about behaviour.
- **Revert** says whether a commit with the inverse patch-id exists, and which came last. A revert
  written differently, partial in another way, or mixed with other changes is not seen; "none
  detected" never means "the fix is still there".

When the three results meet the rules of section 6, Planish says the **git traceability
conditions** are met. That phrase is the only one used: never "fix present", "fix deployed" or
"fixed". Scenarios 10c, 18c, 28 and 29 show why: each meets the conditions while the fix is not
in the target's files.

## 2. Vocabulary

### Check results (per association, per target revision)

| Check | Values |
|---|---|
| History | `verified` (every associated commit is an ancestor), `partial` (some are), `not ancestor`, `impossible: commit unknown`, `impossible: git error`, and the preconditions of section 4.1 |
| Patch | `original found` (the associated commits themselves), `complete, other identity` (an equivalent of the whole change, or of each commit, under other SHAs), `partial` (some commits only), `none`, `impossible: <reason>` |
| Revert | `full revert detected`, `partial revert detected`, `revert detected, then reintroduced`, `inverse without application`, `none detected in analysed history`, `impossible: concurrent apply and revert`, `impossible: change identical to its inverse`, `impossible: duplicate patch-id in association`, `impossible: <reason>` |

`revert detected, then reintroduced` means only: an inverse was found after an application, and
the graph shows a later application. It does not say what the target's files hold: V1 never reads
content, and in scenario 18c the later application is merged with `-s ours`, so the target holds
the revert. Wherever it is shown, it is shown with that sentence.

`impossible: concurrent apply and revert` is a deliberate undetermination, not a computation
error: the graph gives no order between the two parallel events, and V1 does not read the merged
content to choose (18, 18b, 23c).

`impossible: change identical to its inverse` is one too: a commit, or the whole change, that only
changes whitespace has the same patch-id as its inverse, so an application cannot be told from a
revert (27, 27b, 27c).

`impossible: duplicate patch-id in association` is one too: two associated commits, or one commit
and the whole change, share a patch-id, and an inverse of it cannot be attributed to either (30,
39a–39d). Without this rule, one revert counted for both commits (39b read `full revert detected`
with one of the two edits still in the file) and one commit's application counted for the whole
change (39d).

`inverse without application` means an inverse exists in the target's history while no application
of that commit does: the inverse is not counted as a revert of this fix (23).

### Build identification (tester's side and deployment's side)

| Level | Means | Does not mean |
|---|---|---|
| Commit known | the source revision is identified by a full SHA | how it was built, or what runs |
| Build known | the build run (CI provider, pipeline, run) is identified | that the running binary is that build's |
| Artifact identified | the digest of what runs is known | anything about the source unless the build is known |

The page always shows the level reached, never a higher one. In V1 the tester's side can only reach
**commit known** (the report's `build.commit`, when it is 40 hexadecimal characters) or **not
identified**: the widget and the SDKs send no build run and no digest. A deployment can reach the
three levels (section 11.3).

### Fix logic (per report)

`all required` (AND) or `any suffices` (OR), declared by a person when a report has two or more
associations. Not declared: the report's result is `undetermined: logic not declared`.

## 3. The association's fingerprint

An association is a set of one or more commits of one repository, in any shape: consecutive,
with unrelated commits between them, or on different branches. Computed once by the CLI where the
commits exist, stored by Planish with the algorithm version and the git version (`git --version`):

0. **Environment.** Every git command of sections 3 and 4 runs with `GIT_CONFIG_NOSYSTEM=1`,
   `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_NO_REPLACE_OBJECTS=1`, `GIT_GRAFT_FILE=/dev/null` (replace refs
   and grafts rewrite history without making the clone shallow: 26c, 26d), `GIT_TERMINAL_PROMPT=0`,
   `GIT_EXTERNAL_DIFF` and `GIT_DIFF_OPTS` unset, `-c core.quotePath=true`, and `-c
   advice.graftFileDeprecated=false` (the graft file setting otherwise writes a deprecation notice
   on standard error, which section 4.2 reads as an error). The repository's own
   config cannot be switched off this way, so every diff is plumbing with each option that changes
   its text given explicitly. Below, `DIFF` stands for:
   ```
   git diff-tree -p -U0 --full-index --text --no-renames --no-textconv --no-ext-diff --no-color
                 --diff-algorithm=myers --indent-heuristic --inter-hunk-context=0
   ```
   Porcelain (`git diff`, `git log -p`) follows colour, prefixes, the diff algorithm, external diff
   drivers and abbreviation length; with them the same commit gets another patch-id, or an empty
   output that `git patch-id` accepts with exit status 0 (scenarios 26, 26b). `--text` keeps
   attributes (`binary`, `-diff`) from turning a diff into "Binary files differ".
1. **Full history.** `git rev-parse --is-shallow-repository` succeeds and prints `false`; if it
   prints `true`, the CLI runs `git fetch --unshallow` once and asks again. Still shallow: the
   fingerprint fails. In a shallow clone the boundary commit shows no parent and would be diffed
   against the empty tree (12c, 12d). The command failing, or printing anything else: the
   fingerprint fails.
2. **Set and order**: the commits given are resolved to SHAs (`git rev-parse --verify
   <c>^{commit}`) and duplicates are removed: a SHA given twice, or a branch name and the SHA it
   points to, count once (scenario 24). They are sorted by `git rev-list --count <commit>`
   ascending, then by SHA. An ancestor always comes before its descendants. Between two commits
   with no ancestry relation this order is stable but **not chronological**: it only names
   `C1 … Cn`. No result depends on it.
3. **Parents** of `Ci`, read from the commit object with `git rev-list --parents -n 1 Ci`: the SHAs
   after the commit's own. More than one: a merge commit (step 6). None: a root commit, compared
   with the empty tree, `git hash-object -t tree /dev/null` (scenarios 21, 21b). The command fails:
   the fingerprint fails, never read as "no parent". When a parent object is missing, the
   fingerprint fails at the first command that needs it (in 22, `git rev-list --count`).
4. **Per commit** `Ci`, with `base(Ci)` its first parent or the empty tree:
   ```
   commit patch-id    DIFF base(Ci) Ci | git patch-id --stable
   commit revert id   DIFF Ci base(Ci) | git patch-id --stable
   ```
   The diff is piped straight into `git patch-id`, never held in a shell variable (bash drops NUL
   bytes). An empty diff fails the fingerprint (`empty change`, 31); so does an empty patch-id for
   a non-empty diff, and a diff holding a NUL byte (`binary content`, 38): `git patch-id` stops
   reading a line at its first NUL, so different binary edits would share one id.
5. **Whole change**, only when no commit is a merge commit and the association is consecutive: the
   set of SHAs given by `git rev-list Cn --not <parents of C1>` is **exactly** the set of associated
   SHAs, no more, no less. Comparing counts is not enough: two branches can hold as many commits
   as the association without being it (scenario 19e).
   ```
   change patch-id    DIFF base(C1) Cn | git patch-id --stable
   change revert id   DIFF Cn base(C1) | git patch-id --stable
   ```
   Otherwise there is no whole-change id: a squash that includes the commits in between cannot
   match (scenario 19b). A consecutive association whose whole change is empty, though each commit
   is not, fails the fingerprint like an empty commit (`empty change`, 31b): it changes nothing, so
   it is almost always a mistaken association, and meeting the conditions would be meaningless.
6. **Merge commits** in an association: the history check runs; patch and revert are
   `impossible: merge commit in association` (19d).

**Errors.** Every command of this section is checked, the ordering ones included (`git rev-list
--count`, `git rev-parse --verify`, `git hash-object`). Pipelines run with `pipefail`: a failing
diff piped into `git patch-id`, or `git rev-list` piped into a sort, fails the step instead of
yielding an empty id (22d: file content missing, commit graph intact). Any failure fails the whole
fingerprint: the CLI exits with an error naming the commit and sends nothing, no partial
fingerprint is ever stored. Planish then has no fingerprint for that association: history still
runs, patch and revert are `impossible: no fingerprint` (scenarios 22, 22b, 22c, 22d, 12d, 31,
31b, 38).

Algorithm version `v2`: the environment and `DIFF` of step 0, `patch-id --stable`, non-merge
commits only, root commits against the empty tree, whitespace-only changes flagged, binary
content refused, a net-empty whole change refused. Scenario 0 pins the patch-id of a fixed two-file commit: a git whose `patch-id`
computes another value fails the lab. Any change to
these commands is a new version; results keep the version they were computed with. (`v1` used
porcelain commands; it was never stored. `v2` was amended on 26 Nov 2026, before any fingerprint
was stored: no id changed; a net-empty whole change is now refused and the graft advice is
silenced.) Zero context is required: with git's default three
lines, unrelated work next to the fix changes the patch-id (36).

## 4. The checks against a target revision `T`

Run in this order by the CLI, in the clone that has `T`, with the environment of section 3.0.
Every git command's exit status is checked: a status other than the documented ones is
`impossible: git error`, never a "no". (The fingerprint's own errors are in section 3.)

1. **Preconditions** (any failing one makes all three results `impossible`):
   - Run in the directory `D` the CLI was given, `git rev-parse --show-toplevel` prints `D` (for a
     bare repository, `--absolute-git-dir` prints `D`). Otherwise git read an enclosing
     repository: `impossible: wrong repository` (25b). A linked worktree, a submodule or a bare
     clone is its own repository (25c, 25d). The command fails: `impossible: git error` (25).
   - Full history, read as in section 3.1: still shallow after one unshallow attempt, `impossible:
     shallow history` (12, 12b); the shallow state unreadable, `impossible: git error` (37c).
   - `git cat-file -e T^{commit}` succeeds, else `impossible: target unknown` (34).
2. **History**: for each `Ci`, `git cat-file -e Ci^{commit}` (fails: `impossible: commit
   unknown`), then `git merge-base --is-ancestor Ci T`: exit 0 is yes, exit 1 with nothing on
   standard error is no, anything else is `impossible: git error`. Git 2.39 exits 1 when the walk
   cannot read an object, writing the error on standard error (20, on that version). All yes: `verified`; some: `partial`; none: `not ancestor`. A git
   error wins over an unknown commit.
3. **Fingerprint state**: none stored, patch and revert `impossible: no fingerprint`; another
   algorithm version, `impossible: algorithm version` (33); a merge commit in the association,
   `impossible: merge commit in association`.
4. **Index**: `git rev-list --no-merges T | DIFF --stdin --root --format='commit %H' | git patch-id
   --stable`, run with `pipefail`, gives the `(patch-id, commit)` pairs of every non-merge commit
   reachable from `T`, root commit included. A failure of any command: patch and revert are
   `impossible: git error` (20).
5. **Consistency**: every `Ci` present in the clone, ancestor of `T` or not, is fingerprinted again
   as in section 3.4 and must give its stored commit patch-id and commit revert id. When every `Ci`
   is present, the whole change is computed again as in section 3.5 and must give the stored
   change patch-id and change revert id, or their absence. Otherwise the fingerprint was computed
   differently (another git version, another algorithm): patch and revert are `impossible:
   fingerprint mismatch` (32, 32b, 32c, 32d, 32e). The ids of a commit absent from the clone are
   not checked (35c).
6. **Patch**: every `Ci` appears in the index with its own SHA: `original found`. Else the change
   patch-id appears, or every commit patch-id is *covered*: `complete, other identity`. Else some
   commit patch-ids appear: `partial`. Else `none`.

   An *occurrence* is a distinct commit SHA of the index (each commit appears once). A patch-id
   carried by `k` associated commits is *covered* when at least `k` occurrences carry it. Commits
   with the same patch-id are interchangeable, so counting is the whole assignment rule: one
   occurrence never stands for two associated commits (39a, 39c). Counting proves multiplicity,
   not that the changes mean the same: a patch-id still ignores position (section 8).
7. **Revert**, per associated commit `Ci`:
   - its patch-id equals its revert id, or the change patch-id equals the change revert id: the
     association is *identical to its inverse* (27, 27b, 27c);
   - with two or more commits, two of the commit patch-ids or the change patch-id and a commit
     patch-id are equal, or the same holds for the revert ids: the association has a *duplicate
     patch-id*. A revert or an application carrying that id cannot be assigned to one commit, so no
     revert result is computed (30, 39a–39d), even when no inverse exists;
   - *applies* are the index commits whose patch-id is `Ci`'s or the change's; *reverts* are the
     index commits whose patch-id is `Ci`'s revert id or the change's;
   - no revert: `Ci` is clean;
   - reverts but no apply: `Ci` has an *inverse without application*, not a revert (23);
   - a revert that is an ancestor of an apply and descends from none (`git rev-list <applies>`,
     then `git rev-list <revert>`) happened before the fix: it is dropped (23b). A revert parallel
     to every apply is kept (23c);
   - otherwise the **latest events** are those no other event descends from, given in one command
     by `git merge-base --independent <events>`;
   - latest events all reverts: `Ci` is reverted; all applies: `Ci` is reintroduced; both (on
     parallel branches): `Ci` is concurrent, whatever the merge of those branches kept (18, 18b);
   - any of these commands fails: `impossible: git error` (37, 37b). Order comes from history,
     never from dates.

   Result: any git error: `impossible: git error`. Else identical to its inverse: `impossible:
   change identical to its inverse`. Else duplicate patch-id: `impossible: duplicate patch-id in
   association`. Else any concurrent commit: `impossible: concurrent apply
   and revert`. Else every commit reverted: `full revert detected`. Else some reverted: `partial
   revert detected`. Else some reintroduced: `revert detected, then reintroduced`. Else some
   inverse without application: `inverse without application`. Else `none detected in analysed
   history`.

Each result is stored with: the repository, the target, the matching commits found, the patch-ids
compared, the algorithm version, the CLI version, the git version and the time.

## 5. Results that must be `impossible` or `undetermined`

| Situation | Result | Scenario |
|---|---|---|
| Git reads another repository than the one given | all three `impossible: wrong repository` | 25b |
| Repository unreadable (`--absolute-git-dir` fails) | all three `impossible: git error` | 25 |
| Shallow state unreadable (`--is-shallow-repository` fails or prints something else) | all three `impossible: git error` | 37c |
| Shallow clone, still shallow after one `git fetch --unshallow` | all three `impossible: shallow history` | 12b |
| Target commit not in the clone | all three `impossible: target unknown` | 34 |
| Associated commit not in the clone (never pushed, other repository) | History `impossible: commit unknown`; patch and revert still run on the fingerprint | 35, 35b |
| Any git command exits with an unexpected status (missing object, corruption, permissions) | the affected checks `impossible: git error` | 20, 37, 37b |
| Merge commit in the association | patch and revert `impossible: merge commit in association` | 19d |
| Apply and revert both latest on parallel branches | revert `impossible: concurrent apply and revert` | 18, 18b, 23c |
| Whitespace-only commit or whole change | revert `impossible: change identical to its inverse` | 27, 27b, 27c |
| Two associated commits, or a commit and the whole change, share a patch-id | revert `impossible: duplicate patch-id in association` | 30, 39a–39d |
| Fingerprint computation failed (git error, shallow history, empty change, net-empty whole change, binary content): nothing stored | patch and revert `impossible: no fingerprint` | 22–22d, 12d, 31, 31b, 38 |
| No fingerprint stored (association made on the Planish page, CLI never ran) | patch and revert `impossible: no fingerprint` | 22c |
| Stored fingerprint differs from what this clone computes for an associated commit it has, or for the whole change when it has them all | patch and revert `impossible: fingerprint mismatch` | 32–32e |
| Fingerprint computed with another algorithm version | patch and revert `impossible: algorithm version` until recomputed | 33 |
| Two or more associations, logic not declared | report result `undetermined: logic not declared` | rule cases |
| No association | report result `undetermined: no change associated` | rule cases |
| Association not checked against the deployment (section 11.4) | association result `undetermined: not checked yet` | Planish tests |
| No deployment received yet for the report's environment | report result `undetermined: no deployment` | Planish tests |
| The deployment has no revision for the association's repository | association result `undetermined: repository not deployed` | Planish tests |
| Deployment environment not declared | the deployment is refused; nothing is checked | Planish tests |
| Deployment sent again with the same delivery id and the same content | ignored: no new deployment, the latest one does not change | Planish tests |
| Same delivery id, different content | the deployment is refused; nothing is checked | Planish tests |

## 6. Evaluation rules

All values are three-valued: **met**, **not met**, **undetermined**. "Not met" is never shown as
"absent".

**An association meets the git traceability conditions** in a target when both hold:

| Part | Met | Undetermined | Not met |
|---|---|---|---|
| Trace | History `verified`, or Patch `original found` / `complete, other identity` | neither met, and History or Patch is `impossible` | otherwise (`not ancestor` / `partial` with Patch `partial` / `none`) |
| Revert | `none detected in analysed history`, or `revert detected, then reintroduced` | `impossible: …`, or `inverse without application` | `full` or `partial revert detected` |

Association result: both met: **met**; one not met: **not met**; otherwise **undetermined**.
Every `impossible` revert reason gives the same Revert part, undetermined: the order of section 4.7
only chooses the reason shown, never the result or the suggestion (rule cases; 39e pins the order
between a duplicate patch-id and a concurrent apply and revert).
When Trace is met every commit has an application, so `inverse without application` only appears
with a Trace that is not met, which then decides the result.

**Report result** from its associations:

| Logic | Met | Not met | Undetermined |
|---|---|---|---|
| no association | | | always (`no change associated`) |
| single association | that association's result | | |
| `all required` | every association met | at least one not met | none not met, at least one undetermined |
| `any suffices` | at least one met | every association not met | none met, at least one undetermined |
| not declared (two or more) | | | always (`logic not declared`) |

**Rule cases.** Every implementation of these rules (the lab, the CLI, Planish) reads and passes
these two tables; a rule changes here first.

| Case | History | Patch | Revert | Association |
|---|---|---|---|---|
| Merge, no revert (2) | verified | original found | none detected in analysed history | met |
| Squash (3) | not ancestor | complete, other identity | none detected in analysed history | met |
| Partial cherry-pick (6) | not ancestor | partial | none detected in analysed history | not met |
| Partial history, partial patch | partial | partial | none detected in analysed history | not met |
| Full revert (7) | verified | original found | full revert detected | not met |
| Partial revert (10b) | verified | original found | partial revert detected | not met |
| Reintroduced (16) | verified | original found | revert detected, then reintroduced | met |
| Concurrent (18) | verified | original found | impossible: concurrent apply and revert | undetermined |
| Manual undo, other text (10c): conditions met, fix gone | verified | original found | none detected in analysed history | met |
| Inverse without application (23) | not ancestor | none | inverse without application | not met |
| Inverse without application, commit unknown | impossible: commit unknown | partial | inverse without application | undetermined |
| No fingerprint (22c) | verified | impossible: no fingerprint | impossible: no fingerprint | undetermined |
| Commit unknown, patch none | impossible: commit unknown | none | none detected in analysed history | undetermined |
| Shallow (12) | impossible: shallow history | impossible: shallow history | impossible: shallow history | undetermined |
| Wrong repository (25b) | impossible: wrong repository | impossible: wrong repository | impossible: wrong repository | undetermined |
| Whitespace-only fix (27) | verified | original found | impossible: change identical to its inverse | undetermined |
| Duplicate patch-id (39b) | verified | original found | impossible: duplicate patch-id in association | undetermined |
| Duplicate patch-id, trace not met (39a) | not ancestor | partial | impossible: duplicate patch-id in association | not met |
| Concurrent, trace not met | not ancestor | partial | impossible: concurrent apply and revert | not met |
| Fingerprint mismatch (32) | verified | impossible: fingerprint mismatch | impossible: fingerprint mismatch | undetermined |

| Case | Logic | Associations | Report |
|---|---|---|---|
| AND: met + undetermined | all | met, undetermined | undetermined |
| AND: met + not met + undetermined | all | met, not met, undetermined | not met |
| AND: met + met | all | met, met | met |
| OR: not met + undetermined | any | not met, undetermined | undetermined |
| OR: not met + met | any | not met, met | met |
| OR: not met + not met | any | not met, not met | not met |
| Two associations, logic not declared | not declared | met, met | undetermined: logic not declared |
| Single association, no logic needed | not declared | met | met |
| No association, AND | all | none | undetermined: no change associated |
| No association, OR | any | none | undetermined: no change associated |

**Suggesting to ask the tester to check again.** Planish shows the suggestion (it never sends
anything in V1) when all hold:

1. the report has at least one explicit association;
2. its fix logic is declared, or it has a single association;
3. the report result is **met** against the latest deployment (section 11.3) to **the report's
   environment** (section 11.2); deployments to other environments never count;
4. no association of the report has a Revert part that is not met or undetermined there;
5. the report can receive a reply (a tester reached through the widget);
6. the tester's build is shown at the level reached ("commit known"), or the suggestion states
   "tester's build not identified".

The suggestion is recomputed on every event of section 11.4; one no longer met is withdrawn. A
reply already sent stays in the history. The suggestion never replaces the team's own choice
(section 11.5). Suggesting a check never means Planish knows the bug is fixed.

## 7. Scenarios and expected results

The fix is two commits on lines 10 and 20 of a file; `main` meanwhile changes line 60 of the same
file. Scenarios 19a–d use a second fix of three commits whose middle one is unrelated, associated
without it. `T` is the revision after each landing. Where it matters, the lab also checks what the
target's file holds (fix kept, half, gone): a fact of the scenario's setup, which V1 never reads.
Rows are in the lab's order; 14 and 15 are not git scenarios and are not in the lab.

| # | Scenario | History | Patch | Revert | What it shows, and does not |
|---|---|---|---|---|---|
| 0 | Patch-id of a fixed two-file commit | patch-id `754055c8b75ef24963fc7dfdc9e8211cceb24641` | | | the definition of v2 does not drift with git or with `--unstable` |
| 1 | Direct commit: the same lines typed on `main` | not ancestor | complete, other identity | none detected | a patch match is not proof of origin |
| 2 | Merge commit | verified | original found | none detected | the simple case |
| 3 | Squash merge | not ancestor | complete, other identity | none detected | found by the change patch-id |
| 4 | Rebase | not ancestor | complete, other identity | none detected | found by the commit patch-ids |
| 5 | Cherry-pick, complete | not ancestor | complete, other identity | none detected | as 4 |
| 6 | Cherry-pick, partial | not ancestor | partial | none detected | one commit of two |
| 7 | Revert, complete (after a merge) | verified | original found | full revert detected | history alone would mislead |
| 8 | Revert, partial (after cherry-picks) | not ancestor | complete, other identity | partial revert detected | |
| 9 | Fix rewritten by hand | not ancestor | none | none detected | undecidable by git: only the declaration links it |
| 10 | Refactoring of a fixed line, behaviour kept | verified | original found | none detected | V1 does not check content |
| 10b | Manual undo, exact inverse, no revert commit | verified | original found | partial revert detected | revert detection is by patch, not by commit message |
| 10c | Manual undo, other text | verified | original found | none detected | **conditions met, fix gone**: why the wording is "git traceability conditions" |
| 11 | Concurrent edit of the same line, conflict resolved | not ancestor | none | none detected | a commit mixing the fix with other changes never matches |
| 13 | File renamed before the squash | not ancestor | none | none detected | patch-ids include the path |
| 14 | Deployed from a commit other than announced | — | — | — | not visible to git; only a deployment that identifies its build or artifact (section 2) can reveal it. Not in the lab |
| 15 | Two builds from the same commit | — | — | — | same source, different digests; the tester's side stays "commit known" in V1. Not in the lab |
| 16 | Revert, then the revert reverted | verified | original found | revert detected, then reintroduced | order comes from history |
| 17 | Revert, then the fix cherry-picked again | verified | original found | revert detected, then reintroduced | |
| 18 | Revert on one branch, the fix applied on a parallel branch, merged; the merge keeps the fix | verified | original found | impossible: concurrent apply and revert | no order between parallel events: Planish does not pick one |
| 18b | Same, the merge keeps the revert (`-s ours`) | verified | original found | impossible: concurrent apply and revert | same result as 18 although the content differs: V1 does not read the merge result |
| 18c | Revert, the fix cherry-picked again on a branch, that branch merged with `-s ours` | verified | original found | revert detected, then reintroduced | **conditions met, fix gone**: "reintroduced" says nothing of the files |
| 19a | Non-contiguous association, both commits cherry-picked | not ancestor | complete, other identity | none detected | per-commit ids work without the commit in between |
| 19b | Non-contiguous association, squashed with the commit in between | not ancestor | none | none detected | no whole-change id for non-consecutive commits |
| 19c | Non-contiguous association, merged | verified | original found | none detected | |
| 19d | Association made of a merge commit | verified | impossible: merge commit in association | impossible: merge commit in association | |
| 19e | One commit on branch a, the 2nd of two on branch b; squash of branch b | not ancestor | none | none detected | as many commits between them as associated, yet not consecutive: no whole-change id |
| 23 | Exact inverse of the fix present, the fix never applied | not ancestor | none | inverse without application | an inverse alone is not a revert of this fix |
| 23b | Same inverse, then the fix applied after it | not ancestor | complete, other identity | none detected | an inverse older than the fix is not a revert |
| 23c | Inverse on one branch, the fix on a parallel branch, merged | not ancestor | complete, other identity | impossible: concurrent apply and revert | parallel events stay concurrent |
| 24 | Association given as F1, F2, F1, the branch name and an annotated tag of F2; squash merge | not ancestor | complete, other identity | none detected | duplicates count once: the whole-change id still exists |
| 21 | Association made of the root commit | verified | original found | none detected | compared with the empty tree |
| 21b | Root commit and its child, the child cherry-picked | partial | complete, other identity | none detected | whole-change id from the empty tree |
| 20 | Missing object in the target's history | impossible: git error | impossible: git error | impossible: git error | an error is never a "no" |
| 22 | Fingerprint of a commit whose parent object is missing | fingerprint fails: git error | | | an unreadable parent is never read as a root commit |
| 22b | Fingerprint of a commit whose own object is missing | fingerprint fails: git error | | | |
| 22c | That association checked in a healthy clone | verified | impossible: no fingerprint | impossible: no fingerprint | a failed fingerprint is never read as "none" |
| 22d | Fingerprint of a commit whose file content is missing, commit graph intact | fingerprint fails: git error | | | the failed diff is not read as an empty diff |
| 25 | Repository state unreadable (corrupt `HEAD`) | impossible: git error | impossible: git error | impossible: git error | |
| 25b | Same, inside another git working tree | impossible: wrong repository | impossible: wrong repository | impossible: wrong repository | git would silently read the outer repository |
| 25c | Linked worktree of the repository, on 2 | verified | original found | none detected | a worktree is the repository given |
| 25d | Bare clone, target 2 | verified | original found | none detected | so is a bare clone |
| 12 | Shallow clone (depth 1), remote reachable | verified | original found | none detected | unshallowed once, then checked as 2 |
| 12b | Shallow clone (depth 1), remote unreachable | impossible: shallow history | impossible: shallow history | impossible: shallow history | the unshallow attempt fails: no partial answer |
| 12c | Fingerprint in a shallow clone, remote reachable | fingerprint computed, same ids as a full clone | | | unshallowed first |
| 12d | Fingerprint in a shallow clone, remote unreachable | fingerprint fails: shallow history | | | the boundary commit is never taken for a root commit |
| 26 | Fingerprint under a hostile repository config (colour, no prefix, histogram, external diff, …), checked on 7 in a default clone | verified | original found | full revert detected | the commands do not depend on config |
| 26b | Default fingerprint, checked on 7 under that hostile config | verified | original found | full revert detected | the hostile config includes `binary` / `-diff` attributes |
| 26c | A graft file makes a later commit skip the revert of 7 | verified | original found | full revert detected | grafts are ignored |
| 26d | A replace ref does the same | verified | original found | full revert detected | replace refs are ignored |
| 27 | Whitespace-only fix, merged, never reverted | verified | original found | impossible: change identical to its inverse | patch-id ignores whitespace: an apply looks like a revert |
| 27b | A normal commit and a whitespace-only one, only the latter merged | partial | partial | impossible: change identical to its inverse | the rule applies per commit |
| 27c | Two commits whose sum is whitespace-only, squashed | not ancestor | complete, other identity | impossible: change identical to its inverse | and to the whole change |
| 28 | After the revert of 7, the same two edits made at the end of the file | verified | original found | revert detected, then reintroduced | **conditions met, fix gone**: patch-id ignores position |
| 29 | An identical patch made long ago, removed by a mixed commit (the regression); target before the fix | not ancestor | complete, other identity | none detected | **conditions met, fix absent**: a patch match is not proof of origin |
| 30 | Association holding a commit and its own inverse (debug line added, then removed), merged | verified | original found | impossible: duplicate patch-id in association | the whole change is the fix alone, so it shares the fix commit's patch-id |
| 30b | Same with unrelated work between the debug commit and the fix (no whole change), merged | verified | original found | partial revert detected | **not met, fix present**: the inverse inside the association counts as a revert |
| 31 | Association holding an empty commit | fingerprint fails: empty change | | | an empty patch-id is never stored |
| 31b | Three consecutive commits (`x` added, `x` changed to `y`, `y` removed): net change empty | fingerprint fails: empty change | | | an association that changes nothing never meets the conditions |
| 32 | Stored patch-id of the second commit differs from what the clone computes; merge | verified | impossible: fingerprint mismatch | impossible: fingerprint mismatch | another git version or algorithm is caught, not read as "none" |
| 32b | Same on a squash, the associated commits not ancestors of the target | not ancestor | impossible: fingerprint mismatch | impossible: fingerprint mismatch | caught for every associated commit in the clone |
| 32c | Stored revert id of the first commit differs; target reverts that commit | verified | impossible: fingerprint mismatch | impossible: fingerprint mismatch | unchecked, it read `none detected` instead of `partial revert detected` |
| 32d | Stored change patch-id differs; target is the squash | not ancestor | impossible: fingerprint mismatch | impossible: fingerprint mismatch | unchecked, it read `none` instead of `complete, other identity` |
| 32e | Stored change revert id differs; same target | not ancestor | impossible: fingerprint mismatch | impossible: fingerprint mismatch | |
| 33 | Fingerprint stored with algorithm `v1` | verified | impossible: algorithm version | impossible: algorithm version | |
| 34 | Target commit not in the clone | impossible: target unknown | impossible: target unknown | impossible: target unknown | |
| 35 | Associated commits not in the clone (single-branch clone of 5) | impossible: commit unknown | complete, other identity | none detected | unknown is not "not ancestor" |
| 35b | Root commit and F1 associated, F1 not in the clone | impossible: commit unknown | complete, other identity | none detected | one unknown commit is not "partial" |
| 35c | Clone holding F1 only; stored patch-id of F2 differs | impossible: commit unknown | partial | none detected | **not caught**: the same result as with the intact fingerprint (section 8) |
| 36 | Unrelated edit two lines from the fix, then the fix cherry-picked | not ancestor | complete, other identity | none detected | why the diffs have zero context |
| 37 | `git merge-base --independent` fails during the revert check on 7 | verified | original found | impossible: git error | an error in the revert step is never "none detected" |
| 37b | `git rev-list` of the applications fails during the revert check on 7 | verified | original found | impossible: git error | |
| 37c | `git rev-parse --is-shallow-repository` fails | impossible: git error | impossible: git error | impossible: git error | an unreadable shallow state is not "not shallow" |
| 38 | Association changing a file that holds NUL bytes | fingerprint fails: binary content | | | no fingerprint is ever built from a diff with a NUL byte |
| 38b | A file with a NUL byte on its first line; the fix changes a text line | verified | original found | none detected | the NUL is not in the zero-context diff: the ids are exact |
| 39a | Two commits adding the same line at two places (one patch-id); the target cherry-picks one | not ancestor | partial | impossible: duplicate patch-id in association | one occurrence never stands for two commits (it read `complete, other identity`) |
| 39b | Same, both merged, then one reverted (one line left) | verified | original found | impossible: duplicate patch-id in association | it read `full revert detected` |
| 39c | Same, both cherry-picked (two occurrences) | not ancestor | complete, other identity | impossible: duplicate patch-id in association | counting accepts two occurrences |
| 39d | A line added, then moved: the whole change has the first commit's patch-id; only that commit merged, then reverted | partial | complete, other identity | impossible: duplicate patch-id in association | the first commit's application stood for the whole change (it read `full revert detected`) |
| 39e | The pair of 39a merged, then one reverted on a branch and the line added again on a parallel branch, merged | verified | original found | impossible: duplicate patch-id in association | a duplicate patch-id is the reason shown before a concurrent apply and revert |

## 8. Known limits (V1)

- Content is not checked: a fix edited again or undone by hand with other text still shows
  `verified` / `original found` (10, 10c), and "reintroduced" can hide a merge that kept the
  revert (18c).
- Patch-ids ignore line numbers and whitespace: the same edit elsewhere in the file counts as an
  application or a revert (28); a whitespace-only fix gets no revert result (27).
- An identical patch older than the fix, then lost in a mixed commit, meets the conditions on a
  target that lacks the fix (29).
- A commit and its own inverse inside one association (temporary debug code) read as a partial
  revert when the association is not consecutive (30b); when it is, the whole change shares the
  fix's patch-id and the revert is `impossible` (30).
- An association with a duplicate patch-id never gets a revert result, so it never meets the
  conditions, even when no inverse exists (39a–39d). Counting occurrences proves multiplicity, not
  that the changes mean the same.
- Each association is evaluated alone: when two associations of one report share a patch-id, one
  target commit can count for both. Planish does not compare associations with each other.
- Renamed or moved files break patch matching (13), and so does a revert made after a rename.
- Commits that mix the fix with other changes match neither as a patch nor as a revert (11, 19b,
  29).
- Merge commits are excluded from the index: a fix or a revert made inside a merge resolution is
  not seen; an association made of a merge commit gets no patch or revert result (19d).
- Reverts are seen only as inverse patch-ids of a commit or of the whole change.
- Parallel apply and revert are reported as impossible whatever the merge kept (18, 18b): the
  merge result is content, which V1 does not read.
- The index covers the target's history only: a fix on a branch never merged into `T` is
  `not ancestor` / `none`, which is correct for `T` and says nothing of other branches.
- A clone made with `--filter=blob:none` passes the preconditions but fetches every blob while
  indexing: much slower, and `impossible: git error` when the remote is gone.
- The tester's build reaches "commit known" at most (section 2); the tester's answer is not tied
  to a build.
- Duplicates are not merged: a suggestion is computed per report, from its own associations and
  environment.
- A fix whose diff holds a NUL byte (an image, a font) gets no fingerprint: its patch and revert
  stay `impossible: no fingerprint` (38). A NUL byte only on unchanged lines does not (38b).
- One whitespace-only commit makes the whole association's revert result `impossible`, even when
  another of its commits is reverted (27b).
- A fingerprint computed differently is caught only through an associated commit present in the
  checking clone (32b), and the whole-change ids only when all of them are. A stored id wrong for a
  commit absent from the clone is not caught (35c); when no commit is present (35), a mismatch reads
  as `none`.
- The latest deployment is the one Planish received last (section 11.3). A distinct deployment
  received late, after a later one, becomes the latest: the suggestion then follows a revision the
  environment may no longer run. Planish shows which deployment it used so that this can be seen.

## 9. Non-regression

- `docs/lab/fix-traceability-lab.sh` builds every scenario of section 7 except 14 and 15 from
  scratch in a temporary directory (or in a new or empty directory given to it: it refuses a
  non-empty one and never deletes a directory it did not create), compares with section 7, and
  checks the rules of section 6 on its rule-case tables, read from this contract. Exit status: 0 all scenarios match, 1 one or
  more differ, 2 bad arguments or non-empty directory, 3 the lab stopped before its summary line
  (never 0). Runs with the bash 3.2 shipped by macOS (git 2.50) and with bash 5 on Debian 12
  (git 2.39).
- The lab builds its scenarios without the user's or the system's git config and with fixed commit
  dates: two runs print the same table, SHAs included, inside or outside another git repository.
- The lab is the **reference implementation** of sections 3 and 4, not the CLI. The CLI (`cli/`,
  Go) implements sections 3, 4 and 6; its suite (`go test ./...` in `cli/`) builds every scenario of
  section 7 with its own code and compares with the tables of sections 6 and 7, read from this
  file: a scenario of section 7 that the suite does not build fails it. It never uses the lab's
  functions: this contract and the lab were written together, so their agreement validates the
  lab, not either of them independently. CI runs the suite on Ubuntu and macOS with the
  runners' git (2.56.1 on both, 26 Nov 2026), and in a Debian 12 container with git 2.39, on
  which scenario 20 depends on the rule of section 4.2. The CLI's release is blocked until that job passes on `main`. Section 11 is tested by Planish's
  own test suite, not by the lab.
- A rule is tested by a scenario that fails without it, checked by running the lab on a copy with
  the rule removed (audits of 25 and 26 Nov 2026):

  | Rule removed or changed | Scenario that fails |
  |---|---|
  | porcelain `git diff` / `git log -p` instead of section 3.0 | 26 / 26b (the lab stops on the empty patch-id) |
  | `--text` dropped | 26, 26b, 38 |
  | `GIT_GRAFT_FILE` / `GIT_NO_REPLACE_OBJECTS` dropped | 26c / 26d |
  | binary content accepted | 38 |
  | `--unstable` instead of `--stable` | 0 |
  | `^{commit}` dropped when resolving names | 24 |
  | unreadable shallow state read as "not shallow" | 37c |
  | wrong-repository check on `--absolute-git-dir` only | 25c, 25d |
  | fingerprint without the full-history precondition | 12c, 12d |
  | per-commit / whole-change identical-to-inverse rule | 27b / 27c |
  | wrong-repository precondition | 25b |
  | consistency check / limited to the first commit / limited to ancestors | 32, 32b and 32c / 32 / 32b |
  | consistency check without the revert ids / without the whole change / without the change revert id | 32c / 32d and 32e / 32e |
  | net-empty whole change accepted | 31b |
  | occurrences not counted (one occurrence for several commits) | 39a |
  | duplicate patch-id rule dropped / limited to commit ids (whole change ignored) / placed after the concurrent rule | 30, 39a–39e / 30, 39d / 39e |
  | algorithm version check | 33 |
  | target precondition | 34 |
  | unknown commit read as not ancestor | 35, 35b, 35c |
  | three lines of context | 36 (and 0, 28, 29, 30, 30b, 39a–39e) |
  | `--root` dropped from the index | 21, 21b, 35b |
  | revert-step git errors ignored | 37, 37b |
  | empty change accepted | 31, 31b |
  | fingerprint errors ignored | 22, 22b, 22c, 22d |
  | count-only consecutive rule | 19e |
  | inverses counted without an earlier application / older inverses kept | 23 / 23b |
  | no `pipefail` on the index | 20 |
  | duplicates kept after resolving | 24 |
  | no association counted as met | rule cases "No association" |
  | exit 1 of `--is-ancestor` read as "no" despite an error on standard error | 20, on git 2.39 (git 2.50 exits 128 there) |
  | graft advice not silenced (every "no" of section 4.2 becomes an error) | every scenario whose history is `not ancestor` or `partial` |

  Not caught by a scenario, kept from reading the code:
  - the completion flag (checked by hand: a copy with an injected crash exits 3, without the flag
    0);
  - the Undetermined cell of `inverse without application` (section 6: it cannot occur);
  - a `parents` read error (every corruption that breaks it breaks `git rev-list --count` first),
    an empty patch-id for a non-empty diff, an error of the inner `git rev-list` of the revert
    step, a git error while fingerprinting again in section 4.5 (read as a mismatch instead: both
    are `impossible`), a whole-change error other than an empty change (the per-commit ids from the
    same objects have already succeeded), and the `--perf` argument check;
  - the environment variables of section 3.0 other than the two above, and the `DIFF` options
    other than `-U0` and `--text`: the plumbing of git 2.39 and 2.50 already ignores the configs
    they guard against, and the lab exports `GIT_CONFIG_NOSYSTEM` and `GIT_CONFIG_GLOBAL` itself.
    They pin the result against other git versions.
- The CLI's mutation pass (26 Nov 2026, Debian 12, git 2.39): `gremlins` v0.5.0, then every position
  it could not see (switch cases, a package without its own tests) mutated by hand and run against
  the whole suite: 188 killed, 6 survivors, none changing a result:
  - the status of a pipe that could not be created (-1 or 1): not reproducible without injecting
    the failure;
  - a git error while fingerprinting again in section 4.5 read as a mismatch (twice): both are
    `impossible`, as for the lab;
  - the SHA tie-break between commits with no ancestry relation (twice): section 3.2, no result
    depends on that order.
- A new scenario is added to the lab and to section 7 before any rule changes. Expected results are
  written from the rules, then confirmed by running git; a mismatch is investigated, never
  "fixed" by editing the expectation alone (so far the expectation was wrong for 11 and 20).
- A change of commands bumps the algorithm version (section 3).

## 10. Performance

`docs/lab/fix-traceability-lab.sh --perf <repository>` times the index of section 4.4 (laptop,
warm disk cache, 25 Nov 2026, algorithm v2):

| Repository | Non-merge commits | Branches | Index |
|---|---|---|---|
| flutter_map | 719 | 7 | 0.4 s |
| private app A | 661 | 161 | 0.9 s |
| planish server | 168 | 24 | 1.0 s |
| private app B | 900 | 69 | 7.2 s |
| immich | 6 393 | 135 | 7.6 s |

The cost follows the volume of diffs, not the number of commits (private app B carries large generated
files).

The revert check costs, per associated commit that has a revert, one `git rev-list` of the
applies' ancestors, one `git rev-list` per revert that is such an ancestor, and one `git merge-base
--independent`. `--perf-reverts <n>` times the whole evaluation on a synthetic history where one
fix is reverted `n` times in a row (each revert reverting the previous one):

| Reverts in a row | Events | Evaluation |
|---|---|---|
| 10 | 11 | 0.26 s |
| 50 | 51 | 0.74 s |
| 200 | 201 | 2.9 s |

Measured on a short linear history only; nothing is claimed for long or branched histories with
many reverts of the same commit, nor for an association of many commits (the lab looks each commit
up in the whole index: about 13 s for 100 commits on a 5 000-commit history). No bound is set.
Planned optimisation, which changes no result: Planish keeps the `(commit, patch-id)` pairs sent by
the CLI (hashes only, no code), keyed by algorithm and git version, so a run only indexes commits
it has not seen. Larger repositories are added to this table as they are measured.

## 11. Planish's side

Decisions of 25 Nov 2026. Tested by Planish's test suite (section 9).

### 11.1 Repositories and associations

An app declares its repositories by name. The CLI is configured with that name and with the
directory of the clone (section 4.1). An association belongs to one repository; a fix that spans
two repositories is two associations, combined by the report's fix logic.

Editing an association's commits discards its fingerprint; the next CLI run makes a new one
(section 11.4). Results computed with the old one stay in the history and no longer count.

### 11.2 Environments

An app declares its environments by name, unique when case is ignored. A report's environment is
the declared environment whose name equals the report's `build.env` after trimming and ignoring
case. No match, or no `build.env`:
the report has no environment, and condition 3 of section 6 cannot hold ("report's environment not
identified").

### 11.3 Deployments

A deployment names its environment (declared, else it is refused, section 5), a delivery id, one
revision per repository deployed (full SHAs), and optionally its build (CI provider, pipeline, run)
and the digest of its artifact. Planish records the time it received it.

The **delivery id** identifies one deployment attempt, set by the CI (for example the run and its
attempt number). Two attempts are two deployments. The same delivery id sent again, as a retried
request does, is ignored when its content is the same, and refused when it differs: a retry never
creates a deployment and never changes the latest one.

The **latest deployment** to an environment is the one Planish received last for it, whatever its
revisions: a rollback to an older commit is a newer deployment. Two deployments received at the
same instant are ordered by Planish's own record order. Dates sent by the CI are shown, never
compared. The CLI in CI sends a deployment once it is done, never before.

This order is the order of reception, not a guarantee about what the environment runs: a distinct
deployment received late becomes the latest (section 8). The suggestion of section 6 therefore
always states the deployment it was computed against: its delivery id, the time Planish received
it and the revision checked. A deployment received later recomputes the suggestion, and may
withdraw it.

An association is checked against the deployment's revision for its own repository. The
deployment has no revision for that repository: the association's result is `undetermined:
repository not deployed`.

### 11.4 When results are computed

Only the CLI computes results, because only it has a clone.

- At each deployment, the CLI run in CI checks every association of the app's reports for its
  repository, except reports marked Duplicate or Won't fix, against the deployed revision.
- The CLI that creates an association also checks it against each environment's latest deployed
  revision for that repository, when that revision is in its clone.
- An association with no fingerprint (made on the Planish page, or edited there) gets one from the
  next CLI run whose clone has its commits, which then checks it. Until a CLI has checked it
  against an environment's latest deployment, its result there is `undetermined: not checked
  yet`. A CLI that cannot compute the fingerprint sends its result with patch and revert
  `impossible: no fingerprint` (section 5).

Results and suggestions are recomputed on: a new deployment, a new result sent by the CLI, an
association added, edited or removed, the fix logic changed, a report marked or unmarked
Duplicate or Won't fix.

### 11.5 The team's own choice

The "Ask them to check again" box of the reply card, the reply offered when Jira moves a ticket to
Done, and the MCP tool `reply_to_tester` keep working as they do: asking is the team's call
(`docs/SPEC-TESTER-REPLIES.md`, `docs/SPEC-JIRA-STATUS.md`). Section 6's suggestion is shown on top
of them, with its evidence. When a member asks while the conditions are not met, the reply card
shows the report's current result (`not met` or `undetermined`, with its reason); it never blocks
the reply.

### 11.6 Turned on per app

Decision of 27 Nov 2026. Deployment tracking is off for every app until a workspace admin turns it
on in the app's settings. While it is off, the report page shows neither the fix card nor the
suggestion, the page's association actions answer 404, and every `/v1` traceability endpoint
refuses with `traceability_disabled` (403); `planish deploy` then only warns, unless `--strict`.
Turning it off keeps the declarations, associations, deployments and results; turning it back on
shows them again, unchanged.
