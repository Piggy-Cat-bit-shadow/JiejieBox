# AI entry point

## Release / TestFlight tasks

Use [Release 构建指引](docs/RELEASE-WINDOWS.md) for the Kernel release workflow,
candidate artifacts, publication and handoff. A request to release according to that guide covers
the kernel, Satelite APKs, and iOS and macOS TestFlight unless the user narrows the scope.
After the kernel Release is public and verified, start Satelite and dispatch TestFlight for the
same kernel tag without waiting for a separate request. Follow section 2 of the Release guide and the
[GitHub TF 短指引](docs/TESTFLIGHT-GITHUB.md) for the formal Release source and the separate
iOS-only candidate source (which needs no public Release/tag), then read back App Store Connect.
Use [TF 构建指引](docs/TESTFLIGHT-MAC.md) for local recovery.
Use the [historical release investigation](docs/RELEASE-PLAYBOOK.md) for dated evidence and past failures; its old commands are not the current procedure.
Recheck the target's workflows and asset contract each time.
Every formal release includes a [release-scoped knowledge refresh](KNOWLEDGE/REFRESH.md#正式发布必做).
Draft the delta at freeze, reconcile it against the published tag, and complete the guide's
section 5 checklist with the affected modules, release page, index, evidence and remaining gaps.
Report release and knowledge coverage separately. Advance only baselines supported by review.

## Read this in order

1. **`KNOWLEDGE/README.md`** — the baseline, the reading order, the status labels.
2. **`KNOWLEDGE/BASELINE.md`** — the exact SHA this knowledge describes, and how to compute the delta
   since. **Do not assume the knowledge base describes `HEAD`.**
3. **`KNOWLEDGE/INDEX.md`** — route first. Task, keyword/alias, source path, symbol, and
   invariant/acceptance question → the exact module **section**. This is how you avoid reading modules
   you do not need.
4. **`KNOWLEDGE/modules/README.md`** — the module registry and ownership map. Then read **only** the
   one or two modules your task touches.

`INDEX.md` (fine router) and `modules/README.md` (coarse registry) are not interchangeable.

For a load-bearing change, also read `KNOWLEDGE/INVARIANTS.md` (is this rule an invariant or a
convention?) and the relevant rows of `KNOWLEDGE/ACCEPTANCE.md` (how do I re-check it?).

## The three things that most often go wrong here

1. **Provenance.** This fork's history contains **pre-rewrite upstream orphans**. Use
   `git rev-list --count <sha> --not --remotes=upstream` as an ancestry check only: zero means the
   commit is reachable from an upstream ref, while a nonzero count does not prove authorship or
   rule out rewritten upstream history. Compare patches, blobs and historical context. Never use
   `git describe` for provenance: it reports `v1.14.3-38-ge4b7e692f` for a commit that does not carry
   that tag. Never count upstream work by SHA — one logical upstream change appears up to **11 times**
   in the range. See `BASELINE.md` §provenance.
2. **Evidence.** A CI job declaration is not evidence that the job ran; a unit test is not interop; a
   static audit is not device behaviour; one platform's PASS is not all-platform PASS; `SKIP` is not
   `PASS`. A `VERIFIED_CI` claim requires a specific run and SHA; the Windows daemon module records
   one independently checked release run, not blanket verification of the current branch.
   And `verify-evidence/**` is stale by its own written rule: do not cite it for the baseline.
3. **Tags.** `release/DEFAULT_BUILD_TAGS` is the **Darwin** profile despite the name; do not use it
   as a Windows build recipe. Choose the current target-specific profile and inspect its tag-gated
   dependencies; Windows Cronet files at the current pin require `with_purego`. For general root
   tests, inspect `DEFAULT_BUILD_TAGS_OTHERS` and the particular test's requirements.

## Working rules

1. **Source and Git are facts.** `KNOWLEDGE/` preserves context that is expensive to reconstruct. When
   they conflict, the source wins, and the conflict is a defect to record — not to reconcile silently.
2. **Read the module's `AI cautions` before you edit.** Each one is a "reasonable but wrong" change
   that this codebase has already paid for.
3. **Read the module's `Provenance` table before you "fix" something.** Several current behaviours are
   the *second* or *fifth* attempt; the earlier ones are documented precisely so they are not repeated.
4. **Inspect `production-baseline..HEAD` before assuming a module is current:**

   ```sh
   git log --oneline <baseline>..HEAD
   git diff --name-only <baseline>..HEAD
   ```

   Replace `<baseline>` with the SHA recorded in `BASELINE.md`. An empty or documentation-only delta
   does not prove older claims were correct or that an external
   dependency or environment stayed unchanged. Recheck the relevant claims against current source and
   evidence; if paths changed, map them with `modules/README.md` (or route with `INDEX.md`).

   **Take the tag from `BASELINE.md`, never from this file or from memory.** A tag baked into a
   document goes stale the moment the baseline moves, and then the check silently passes while the
   modules drift — which is exactly what happened between `v0.1.6` and `v0.1.9`: this rule named
   `v0.1.6` while 181 commits and 12 production files landed, and the delta row still claimed nothing
   had changed.
   **Child repositories are in scope:** inspect parent gitlinks, nested gitlinks, Go replacements and
   the release source lock, then check the relevant child revisions and separately observed branch tips.
   Route child changes via `KNOWLEDGE/modules/child-repositories.md`; follow `REFRESH.md` §25A for a
   refresh, including changes on a child branch that the parent has not yet consumed. Never confuse
   a local checkout or a moving child head with the parent-pinned revision.
5. **Do not refresh the knowledge base as part of normal development.** A refresh is an explicit
   maintenance operation: re-audit source, Git, tests and CI, update module provenance, then advance only
   the baselines covered by that review. A development commit needs no documentation edit.
6. **Do not cite a finding from `KNOWLEDGE/` as if it were a fresh measurement.** Every claim carries
   its evidence level. If you need a higher level, run the re-check command the module gives you.
7. **Anything you cannot run is `BLOCKED_BY_ENVIRONMENT`, not `PASS`.** Say which command you could not
   run and what it would have proved.
8. **`KNOWLEDGE/REFRESH.md` is the refresh protocol, not a task mode.** Normal development does not
   update `KNOWLEDGE/` — rule 5 above. For a formal release or an explicit refresh, that document is
   the procedure: baseline and delta, then provenance, invariants, evidence levels, the cross-file
   consistency pass, and the refresh report. Its §§36-38 give the large- and small-delta workflows, and
   a small delta should not be escalated into the full multi-agent one.
