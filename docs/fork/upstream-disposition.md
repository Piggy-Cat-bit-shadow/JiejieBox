# Upstream disposition ledgers

How this fork records, per upstream commit, whether the product line's tree already carries the
change — and why the answer is derived from the tree rather than from ancestry or patch-id.

## Why a ledger at all

`git diff first-parent merge` being empty proves a merge changed nothing. It does **not** prove the
first parent already had what the merge claims to absorb. On 2026-11-28 this repository merged the
upstream sync branch with `-s ours`: the merge's tree was byte-for-byte its first parent, eleven
upstream changes and one fork fix lived only on the second parent, and every ancestry and patch-id
test said "absorbed".

The same shape recurred on 2026-12-10 and 2026-12-11, when three merges recorded SagerNet/sing-box
`testing` as an ancestor with the tree unchanged, each with the message that every behaviour in the
range had been adjudicated separately. A ledger is that adjudication written down per commit; the
guard is what makes the writing checkable.

So the guard's question is not "what did the merge change" but "**does the first parent's tree
already contain every behaviour the ledger claims**". The ledger is the only statement about intent
the guard cannot compute for itself.

## The frozen range

| Object | Value |
| --- | --- |
| F0 (range base) | `fcb5e9cd7eff1c0db45843c2e446783df2f7683e` — the upstream `testing` tip the last real sync `c97ae25b6` absorbed |
| U0 (upstream) | `d1abdf6e6d0561fc3d7f78062ae9ed26a06d3a1b` — the upstream `testing` tip at `Switch Windows client builds to sing-box-for-windows`, 2026-12-14 |
| Rows | `git rev-list --no-merges F0..U0` = **168**, and the range holds no merge commit |

`F0` is not an ancestor of `U0`: upstream rewrote `testing` again between the rounds, so `F0..U0` is
the set of commits `U0` carries that `F0` does not. The row set is derived from `rev-list`, not from
ancestry, so the rewrite does not weaken it. The previous `fcb5e9cd7e..d23e153a33` (90-row) ledger
is archived at `docs/fork/archive/DISPOSITION-fcb5e9cd7e..d23e153a33.md`: it no longer describes
this tree, and the maintenance glob `docs/fork/DISPOSITION-*.md` is reserved for live ledgers.

The ledger file is named `docs/fork/DISPOSITION-<F0 first 10>..<U0 first 10>.md`.

## The format the guard reads

Two tables plus a counterparts table, all in one markdown file.

**Summary.** One row per category, exactly `| `CATEGORY` | N |`:

```
| `MATCHED-H` | 24 |
| `RE-LANDED-PARTIAL` | 43 |
```

Categories are restricted to a frozen vocabulary: `MATCHED-H`, `MATCHED-R`, `RE-LANDED`,
`RE-LANDED-PARTIAL`, `DONE-PRESENT`, `DEFERRED-PIN-CHAIN`, `DEFERRED-DESIGN`, `DEFERRED-DEVICE`,
`PIN-CHAIN-PRIORITY`, `UNVERIFIED`, `SAMPLED-NOT-RECHECKED`, `LOST-BY-OURS-MERGE`, `FORK-FIX-LOST`,
`FORK-KEPT`.
Anything else is refused — a typo like `MATCHED-X` used to fall through every branch and pass as if
it had been judged.

There is deliberately **no `TOTAL` row**: the summary is a census of categories, and an extra row is
read as a category. The counts must sum to the number of per-commit rows, which must equal the
number of non-merge commits in the frozen range.

**Per-commit rows.** Four columns, one row per commit:

```
| `<40-hex upstream sha>` | subject | `<CATEGORY>` | verdict and evidence |
```

The third column is the category. The fourth is the tree verdict plus the evidence that supports
it, and the verdict word must come first:

| Category | What column four must say |
| --- | --- |
| `MATCHED-H` | starts with `STILL-PRESENT`, `REWRITTEN-EQUIVALENT` or `NO-IN-TREE-OBJECT`; `REWRITTEN-EQUIVALENT` also states `added N/M present, removed N/M gone` and names a first-parent rewrite commit plus an anchor path and line, all of which the guard re-checks |
| `MATCHED-R` | contains `NO-IN-TREE-OBJECT` (dependency/docs only, after checking the consumer) |
| `RE-LANDED` / `RE-LANDED-PARTIAL` / `DONE-PRESENT` | cites a landing commit that is an ancestor of the first parent |
| `DEFERRED-*` / `PIN-CHAIN-PRIORITY` | the reason and the condition that would resume it |
| `UNVERIFIED` | what is missing |
| `FORK-KEPT` | the revert (or why the upstream patch is kept out) and the contract tests that protect the fork's existing behaviour; no landing claim |
| `LOST-BY-OURS-MERGE` / `FORK-FIX-LOST` | must be **zero** in the summary, or the guard refuses |

**Counterparts.** `RE-LANDED-PARTIAL` content usually came from an upstream commit on a lineage the
product line absorbed through a merge. That commit is an *upstream* object, and the guard reads
every 7–40 hex token in column four as a landing commit, so citing it there would be refused as soon
as it was not an ancestor of the first parent. The ledger therefore has a separate table:

| Row | Upstream commit | Absorbed-lineage counterpart | Absorbed by |
| --- | --- | --- | --- |
| 1 | `…` | `…` | `…` |

and the decision says `the upstream counterpart this content came from is row 1 of the
Counterparts table`. Column four of a `RE-LANDED*` row carries only product-line objects.

## How a verdict is computed

For every upstream commit in the frozen range:

1. **Paths.** `git show --stat` / the patch itself gives the touched paths `P`.
2. **Counterpart.** `git patch-id --stable` of the commit's patch, looked up against the
   first-parent chain. On the first-parent chain the finder names a mainline commit; off it, the row
   records that the only counterpart lives on a lineage the product line did not take. Both are
   locators, never verdicts.
3. **Tree check.** The upstream diff is reverse-applied to the current first-parent **tree**:

   ```
   git show --no-color --format= <upstream> | git apply --reverse --check --cached
   ```

   The index is temporary and the patched paths are materialised into a temporary working tree,
   because `git apply --cached` implies `--index` and rejects a patch when the index and the working
   tree disagree. The answer is therefore about the committed tree object: a dirty checkout cannot
   turn a refusal into a pass.
4. **Failure is not absence.** When the patch does not apply, every added line is looked for in its
   own path and every removed line for its absence. If both settle, the content is there with a
   moved context. The first-parent commit that introduced the added line is named with
   `git log --first-parent -S`, and the row becomes `REWRITTEN-EQUIVALENT`. If only part of it
   settles, the row becomes `RE-LANDED-PARTIAL` and quotes the exact fraction.
5. **No executable object.** Docs, CI configuration and release metadata are decided before line
   presence, because a stale prose sentence can look "settled" while there is nothing for the guard
   to read. A `go.mod` replace directive is *not* in this class: it decides which module a package
   resolves to, so dependency manifests are deferred rather than matched. Client submodule pointers
   are pins, and pins are deferred too.

A row is never promoted to `STILL-PRESENT` to make a count reach zero. The guard re-runs the
reverse-apply check on every `STILL-PRESENT` row and refuses the merge when one no longer holds.

## Generating and checking

```sh
# write the ledger (slow: patch-id maps over the whole first-parent chain)
python scripts/ci/upstream-disposition.py \
    --range-base fcb5e9cd7eff1c0db45843c2e446783df2f7683e \
    --upstream d1abdf6e6d0561fc3d7f78062ae9ed26a06d3a1b \
    --first-parent <product tip> \
    --absorbed-range 21ce047e1941eddc15f3bb99e77f99f3163a1f05..fcb5e9cd7eff1c0db45843c2e446783df2f7683e \
    --absorbed-via c97ae25b67e5788c4081c5f514e62e0ebc00fee2 \
    --write docs/fork/DISPOSITION-fcb5e9cd7e..d1abdf6e6d.md

# drift check: rows vs the frozen range, summary vs rows, and every tree claim re-derived
python scripts/ci/upstream-disposition.py --check docs/fork/DISPOSITION-fcb5e9cd7e..d1abdf6e6d.md
```

`--absorbed-range`/`--absorbed-via` name the upstream range an *earlier real* sync absorbed and the
merge that absorbed it. They are what lets a partial row cite a landing merge instead of a bare
upstream sha.

The generator emits the `anchor=` token gate 7e requires for every `REWRITTEN-EQUIVALENT` row from
an added line that exists in the first-parent tree, and chooses the first-parent commit that
introduced that same line as the rewrite evidence. Its decision writer allows the anchor grammar's
`|` while still rejecting any other pipe that would break the row grammar. A complete rewrite with
no nameable rewrite commit or in-tree anchor (including a pure deletion with no added line) is
downgraded to `UNVERIFIED` with its measured counts recorded rather than being written as
`rewrite=none`. The committed ledger's added/removed counts remain the generator's measured values.

## The guard's gates

`scripts/ci/upstream-merge-guard.py` runs these gates:

1. merge tree == first-parent tree, byte for byte
   1b. when `--expect-tree` is given, the judged object's tree is the approved one
2. first parent == the frozen final candidate
   2b. the merge's second parent is the frozen upstream object
3. the ledger is closed: no pending row, no LOST, every category in the vocabulary, and the summary
   counts equal the per-row counts
4. the patch-id inventory reaches the number of rows the ledger calls matched, computed with
   `--first-parent` only
5. `is-ancestor(upstream, merge)`
6. `rev-list --count merge..upstream == 0`
7. every `MATCHED-H` + `STILL-PRESENT` row still reverse-applies to the first-parent tree
   7b. every `REWRITTEN-EQUIVALENT` row names a `rewrite` commit on the first-parent chain and its
   patch no longer reverse-applies
   7c. the upstream lines it removed are no longer in the touched paths
   7d. at least one of its added lines is still in those paths
   7e. its `anchor=` path and line exist in the tree
   (`--no-verify-tree` is audit-only)
8. the ledger's own `Frozen objects` section names the `--range-base` and `--upstream` this run was
   given

Gate 7 is the one that makes the ledger mechanical. Gate 8 is what stops a ledger written for one
range from validating a merge that claims another.

## The workflow

`.github/workflows/upstream-merge-guard.yml` gives the guard a caller on both paths:

* **pull_request** against a `testing` branch — *precheck*. The ledger is what the PR is adding, so
  no merge exists yet: the workflow synthesises the merge the PR would produce with
  `git commit-tree` (tree = the product ref's tree, parents = the ref and the frozen upstream
  object) and runs the strict guard twice: once against the PR head and once against its base.
  `--audit-only` is not used on this path. The head's ledger must declare the frozen `U0`, so a PR
  cannot widen the range by editing the Frozen objects section.
* **push to `testing`** and **workflow_dispatch** — *formal*. A real two-parent merge exists, so the
  full guard runs without `--audit-only`. A push that is not the sync merge is recorded as not being
  this gate's subject rather than failed.

`F0`, `U0` and the ledger path are workflow `env` constants next to a comment saying they are this
round's frozen values; they are never derived from the tip at run time. Both paths `tee` their
output and upload it as an artifact. The precheck job's display name still says "audit only" from
the earlier wording; its commands are the strict premerge runs described above.

Neither workflow assumes the frozen upstream objects are in the fork's full-history checkout: a
frozen `U0` joins the fork history only when the final merge lands, and `F0` may sit on an upstream
lineage the fork did not take. After checkout, the maintenance job reads `F0` and `U0` from the
active ledger (the PR precheck uses its `FROZEN_UPSTREAM` constant) and, when
`git cat-file -e <sha>^{commit}` fails, fetches that 40-hex commit from the public
`https://github.com/SagerNet/sing-box.git` with `git fetch --no-tags --no-write-fetch-head <url>
<sha>`. The explicit URL and absent destination refspec create no `refs/remotes/upstream/*`, so the
retirement gate's local upstream-ref semantics are unchanged; a failed fetch fails the step.

## Known deltas of the 2026-12 round

The live 168-row ledger for `fcb5e9cd7e..d1abdf6e6d` records, re-measured at the
Round25 candidate `633b8efd29` (the landing measurement at `69b8b50be` was 35 `MATCHED-H`):

* 25 `MATCHED-H` (13 `STILL-PRESENT`, 12 `REWRITTEN-EQUIVALENT`)
* 30 `RE-LANDED-PARTIAL` — the absorbed lineage was merged for real by `c97ae25b6`, and each row
  quotes the fraction of its lines that the tree carries
* 13 `MATCHED-R`
* 26 `DEFERRED-PIN-CHAIN`
* 1 `FORK-KEPT` — upstream `83a544a40` was applied in `34371f4db` and reverted in `a2a62bc0e`; the
  fork's existing `common/sniff/wireguard_test.go` / `bittorrent_test.go` uTP-WireGuard contract
  tests are retained
* 73 `UNVERIFIED` — this exact patch never landed in this fork or the tree carries only part of it,
  so there is no landing commit to cite and equivalence would need a behavioural check per commit

There are no `LOST-BY-OURS-MERGE` / `FORK-FIX-LOST` rows. `CONTENT-COMPLETE = NO`: the ancestry can
be fixed without claiming the content is complete, and no release may claim otherwise while
73 rows are `UNVERIFIED`, 1 is `FORK-KEPT`, and 26 are deferred.
