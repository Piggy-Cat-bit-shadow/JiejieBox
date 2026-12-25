#!/usr/bin/env python3
"""Structural checks on the release workflow files.

Usage:
    check-release-workflows.py                     check the CURRENT repository
    check-release-workflows.py --target-state v6   check the V6 Stage 1-3 TARGET state

Exit: 0 = every check passed, 1 = one did not, 2 = the invocation was wrong.

# Two modes, one checker, and why

The default run answers "has the repository regressed?" It must pass on every commit, so it
only asserts things that are TRUE NOW.

`--target-state v6` answers a different question: "has the V6 Stage 1-3 restructure landed?"
Its assertions describe a state the repository is deliberately NOT in yet, so it is EXPECTED to
fail until that work is done on a Unix runner. It exists so the acceptance criteria are
executable rather than prose in a report - the work can be judged the moment it lands, instead
of being re-derived from a plan.

Neither mode may be folded into the other. Making the default run assert the target state would
turn every branch red for work nobody has done; making the target mode assert only what is
already true would make it prove nothing. The mode is explicit on the command line for that
reason, and `--target-state` never changes the default run's verdict.

Both modes share the reporting counters below, so a caller reading `N passed, M failed` reads
the same shape either way.

# What this protects

A workflow is YAML, shell and permissions at once, and none of the three is checked by
anything else in this repository. The failure modes are quiet: an env var that no longer
resolves reads as an empty string, a missing `if:` turns a dry run into a publish, and a
gate that was deleted while editing a step above it leaves a green run that verifies
nothing.

These checks are structural, not behavioural - they cannot prove the shell works. The shell
is proved by test-release-artifacts.sh on a runner. What they prove is that the guards are
still DECLARED, which is the class of mistake an editor makes.
"""
import argparse
import io
import json
import os
import re
import sys

try:
    import yaml
except ImportError:  # pragma: no cover
    print("FAIL: PyYAML is required (pip install pyyaml)", file=sys.stderr)
    raise SystemExit(1)

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
WF = os.path.join(REPO, ".github", "workflows")

RELEASE = os.path.join(WF, "release.yml")
DESKTOP = os.path.join(WF, "client-desktop-windows.yml")
VERIFY = os.path.join(WF, "release-contract-verify.yml")
# The SOURCE gate is a different workflow from the release-tooling gate, and conflating the two
# is what this constant exists to stop: `VERIFY` above has always pointed at
# release-contract-verify.yml, while several checks were labelled "verify workflow" as if they
# described verify.yml. They described the release-tooling gate, so a reader asking "does the
# push gate still refuse a docs-only push" was reading an answer about another file entirely.
SOURCE_VERIFY = os.path.join(WF, "verify.yml")
AUDIT = os.path.join(WF, "client-desktop-windows-runtime-audit.yml")
LINUX = os.path.join(WF, "server-linux-amd64.yml")
MOBILE = os.path.join(WF, "mobile-contract.yml")
APPLE = os.path.join(WF, "client-apple.yml")
SFA = os.path.join(WF, "sfa-apk-release.yml")
APPLE_RUNNER = os.path.join(REPO, "scripts", "ci", "apple-runner.sh")
PREPARE = os.path.join(WF, "release-prepare.yml")
GATE = os.path.join(REPO, "scripts", "ci", "release-artifacts.sh")
ACCEPTANCE = os.path.join(REPO, "scripts", "ci", "verify-release-acceptance.sh")

RELEASE_SUITE = "test-release-artifacts.sh"

passed = 0
failed = 0


def report(name, ok, detail=""):
    global passed, failed
    if ok:
        passed += 1
        print("PASS  %-64s %s" % (name, detail))
    else:
        failed += 1
        print("FAIL  %-64s %s" % (name, detail))


def load(path):
    with open(path, encoding="utf-8") as fh:
        text = fh.read()
    # PyYAML resolves the bare key `on` to the boolean True; GitHub keeps it a string.
    doc = yaml.safe_load(text)
    return text, doc, (doc.get("on", doc.get(True)) or {})


def inputs_of(on):
    return (on.get("workflow_dispatch") or {}).get("inputs") or {}


def check_release():
    text, doc, on = load(RELEASE)
    perms = doc.get("permissions") or {}
    report("release.yml: the only writer holds contents: write",
           perms.get("contents") == "write", str(perms))
    report("release.yml: dispatch-only, so no tag can auto-publish",
           list(on) == ["workflow_dispatch"], str(list(on)))
    ins = inputs_of(on)
    report("release.yml: dry_run still declared",
           "dry_run" in ins and ins["dry_run"].get("default") is False)
    report("release.yml: tag input still declared and required",
           ins.get("tag", {}).get("required") is True)

    # Every step that must exist. A release gate is only as good as the steps that run.
    for needle, label in [
        ("check-tag", "validates the tag"),
        ("release-version", "reads the version from release/JIEJIE_VERSION"),
        # Stage B: the release requires exact-SHA source and tooling evidence rather than
        # re-deriving it. `evidence` is the canonical selector for that question.
        ("release-artifacts.sh evidence", "requires exact-SHA source and tooling evidence"),
    ]:
        report("release.yml: %s" % label, needle in text)

    # Stage H: a release is serialised per tag and bounded.
    conc = doc.get("concurrency") or {}
    report("release.yml: releases are serialised per tag",
           "inputs.tag" in str(conc.get("group", "")), str(conc.get("group")))
    report("release.yml: a release is never cancelled by another run",
           conc.get("cancel-in-progress") is False, str(conc.get("cancel-in-progress")))
    rto = (doc.get("jobs", {}).get("release", {}) or {}).get("timeout-minutes")
    report("release.yml: the release job is bounded by a timeout",
           isinstance(rto, int) and rto > 0, str(rto))

    # Stage C: Formal Release and Verify must NOT re-run the 92-case suite; RCV owns it. The
    # equivalence is asserted in the frozen `--target-state v6` mode over every workflow, so
    # this is the cheap single-file version of the same rule - it fails on the exact edit that
    # would regress it.
    report("release.yml: no longer re-runs the 92-case suite on the publishing runner",
           not executes_release_suite(RELEASE),
           "executes at " + ", ".join("line %d" % n for n, _ in executes_release_suite(RELEASE)))

    report("release.yml: stages the desktop installer",
           "release-artifacts.sh desktop" in text)
    # The macOS GUI DMG is not a public Release asset any more. Both entries must say so by ABSENCE:
    # no staging call, and no `--macos-dmg*` option handed to `verify`/`flatten`. Leaving either in
    # place would put a file back in the upload set that `check-upload` now refuses, so the release
    # could not publish at all - the failure would arrive on a tag, which is why it is asserted
    # statically here as well as covered by the gate's own suite.
    report("release.yml: does not stage a macOS DMG",
           "release-artifacts.sh macos-dmg" not in text)
    report("release.yml: passes no macOS DMG option to verify or flatten",
           "--macos-dmg" not in text)
    report("release.yml: verifies the desktop installer's provenance",
           "--desktop-dir" in text and "--version" in text)
    report("release.yml: enforces the upload contract before publishing",
           "check-upload" in text)
    report("release.yml: only the publish step is conditional on the flag",
           text.count("steps.plan.outputs.publish") >= 1)

    # E10: tagged recovery no longer carries its own release writer. It validates the reviewed
    # notes and current evidence, computes the staged bundle digest, and hands the verified
    # upload to the same draft-first publisher kernel-release uses. The tag's pinned tooling
    # still owns the public asset contract (RELEASE_GATE); the publisher, notes/approval/evidence
    # checks and readback come from the workflow revision's gate-tooling checkout so a tag cut
    # before the unified publisher existed is still recoverable under the same checks.
    code = code_only(text)
    report("release.yml: no direct GitHub release writer remains",
           all(needle not in code for needle in
               ("gh release create", "gh release upload", "gh release edit")),
           "the shared publisher owns every release write")
    report("release.yml: invokes the shared publisher in recovery mode",
           "gate-tooling/scripts/ci/publish-kernel-candidate.sh --mode recovery" in text)
    report("release.yml: the tag's pinned tooling still owns the public asset contract",
           'RELEASE_GATE="./tooling/scripts/ci/release-artifacts.sh"' in text
           and "release-artifacts.sh verify-public-release" not in text)
    report("release.yml: validates CHANGELOG-derived release notes before the publisher",
           "release-notes.py" in text
           and text.index("release-notes.py") < text.index("publish-kernel-candidate.sh --mode recovery"))
    report("release.yml: consumes strict latest-attempt evidence on the recovery path",
           "evidence-state" in text and "--allow-not-ready" not in code
           and text.index("evidence-state") < text.index("publish-kernel-candidate.sh --mode recovery"))
    report("release.yml: computes the staged bundle digest for recovery authorisation",
           "BUNDLE_HASHES=" in text and "sha256sum upload/SHA256SUMS" in text)
    report("release.yml: carries no literal macOS DMG asset name",
           "jiejiebox-macos-arm64-" not in text)


def check_desktop():
    text, doc, on = load(DESKTOP)
    ins = inputs_of(on)
    report("desktop: core_sha is a required input",
           ins.get("core_sha", {}).get("required") is True)
    report("desktop: core_version is a required input",
           ins.get("core_version", {}).get("required") is True)
    # P0-B: the tooling revision is an exact identity, and it is the SAME identity as the
    # core. A floating `release_branch` used to be accepted here with a `testing` default,
    # which let a dispatch build one commit's product with another commit's scripts.
    report("desktop: tooling_sha is a required input",
           ins.get("tooling_sha", {}).get("required") is True)
    report("desktop: no floating release_branch input survives",
           "release_branch" not in ins and "RELEASE_BRANCH" not in text)
    report("desktop: no required input carries a default",
           all("default" not in ins[name]
               for name in ("core_sha", "core_version", "tooling_sha")))

    env = doc.get("env") or {}
    report("desktop: CORE_SHA comes from the input",
           "inputs.core_sha" in str(env.get("CORE_SHA", "")))
    report("desktop: CORE_VERSION comes from the input",
           "inputs.core_version" in str(env.get("CORE_VERSION", "")))
    report("desktop: TOOLING_SHA comes from the input",
           "inputs.tooling_sha" in str(env.get("TOOLING_SHA", "")))
    report("desktop: permissions stay read-only",
           (doc.get("permissions") or {}).get("contents") == "read")
    report("desktop: no stale 0.1.5 literal remains as data",
           '"0.1.5"' not in text and "'0.1.5'" not in text)

    # The tooling checkout must be pinned to the exact revision, never to a branch. A
    # `ref: env.RELEASE_BRANCH`-style checkout is the defect this pair of checks exists for.
    report("desktop: the tooling checkout is pinned to TOOLING_SHA",
           "ref: ${{ env.TOOLING_SHA }}" in text)

    for needle, label in [
        ('--version "$CORE_VERSION"', "the version stamp is invoked with an explicit version"),
        ('--tooling-sha "$TOOLING_SHA"', "the identity checker is given the tooling revision"),
        ('check-desktop-source-identity.sh', "the identity checker is called, not re-implemented"),
        ("--remote origin", "the identity checker is allowed to fetch the release tag"),
        ("release/JIEJIE_VERSION", "release/JIEJIE_VERSION is proved to agree"),
        ("$CLIENT_DIR/version.json", "the stamped version.json is re-read"),
        ('--expect-core-sha "$CORE_SHA"', "daemon provenance is checked against the core"),
        ('--expect-version "$CORE_VERSION"', "daemon provenance is checked against the version"),
    ]:
        report("desktop: %s" % label, needle in text)

    # The tag-to-commit proof moved OUT of this file and into the checker, so asserting the
    # string here would assert that the workflow re-implements it - the opposite of what is
    # wanted. What is asserted instead is that the helper which owns the proof still contains
    # it, so the proof cannot be lost by deleting it from both places.
    identity = os.path.join(HERE, "check-desktop-source-identity.sh")
    if os.path.isfile(identity):
        with open(identity, encoding="utf-8") as fh:
            helper = fh.read()
        report("desktop: the identity checker proves the tag names core_sha",
               "refs/tags/v$version" in helper and "tag_sha" in helper
               and '[ "$tag_sha" = "$core_sha" ]' in helper)
        report("desktop: the identity checker enforces tooling == core",
               '[ "$tooling_sha" != "$core_sha" ]' in helper)
    else:
        report("desktop: the identity checker exists", False, "missing %s" % identity)


def code_only(text):
    """Drop comment and blank lines, so a check does not match its own prose.

    A YAML step's `run:` body is a shell script whose comments are documentation; asserting
    "this workflow never runs X" against the raw text fails on a comment that explains why
    it never runs X - which is what happened to this check the first time it ran.
    """
    keep = []
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        keep.append(line)
    return "\n".join(keep)


def check_canonical_fixture_is_executed():
    """The PRESENT_INVALID suite must be RUN by its owner, not merely committed.

    A test that exists but is executed by nothing is worse than no test: an audit sees coverage
    while nothing is proven, and `bash -n` plus a file-existence check cannot tell the difference.
    This asserts the executing step is in the workflow that owns release tooling, and that no
    second workflow runs it.

    The unlisted-tooling check above already catches half of this - a suite named in a workflow but
    missing from that workflow's `paths` filter would not run on a change to itself. This catches
    the other half: a suite nobody invokes at all.
    """
    problems = []
    owner = "release-contract-verify.yml"
    owner_path = os.path.join(REPO, ".github", "workflows", owner)
    with open(owner_path, encoding="utf-8") as handle:
        text = handle.read()
    if "./scripts/ci/test-apple-canonical-source.sh" not in text:
        problems.append(
            owner + " does not execute the canonical-source suite. A fixture nothing runs is not "
            "evidence, and the PRESENT_INVALID rule would be unproven."
        )
    others = []
    workflows_dir = os.path.join(REPO, ".github", "workflows")
    for name in sorted(os.listdir(workflows_dir)):
        if not name.endswith(".yml") or name == owner:
            continue
        with open(os.path.join(workflows_dir, name), encoding="utf-8") as handle:
            if "test-apple-canonical-source.sh" in handle.read():
                others.append(name)
    if others:
        problems.append(
            "the canonical-source suite is executed by more than one workflow: " + ", ".join(others)
        )
    # `report(name, ok, detail)`. The first version passed a description as `ok`, and a non-empty
    # string is truthy - so the check printed PASS while listing its own problems beside it, and
    # the exit status stayed 0. The mutation test caught it: stopping the workflow from running the
    # suite left the checker green.
    report(
        "release contract: the PRESENT_INVALID suite is executed by its owner",
        not problems,
        "" if not problems else "; ".join(problems),
    )
    return problems


def check_release_contract_workflow():
    """The RELEASE TOOLING gate: release-contract-verify.yml.

    Every label says which workflow it is about. These checks were previously labelled "verify
    workflow", which named the wrong file for four of them - including the duplication check
    added for P0-C, which therefore asserted release-contract-verify.yml while reading as a
    statement about the push gate. A check whose label names the wrong subject is worse than a
    missing check, because it reads as coverage.
    """
    text, doc, on = load(VERIFY)
    body = code_only(text)
    perms = doc.get("permissions") or {}
    report("release contract: read-only",
           perms.get("contents") == "read", str(perms))
    report("release contract: no write permission anywhere",
           "contents: write" not in body and "actions: write" not in body)
    report("release contract: dispatches nothing",
           "gh workflow run" not in body and "gh api" not in body)
    report("release contract: creates no release",
           "gh release create" not in body and "gh release upload" not in body)
    report("release contract: deletes no asset",
           "delete-asset" not in body and "release delete" not in body)
    report("release contract: moves no tag",
           "push --delete" not in body and "tag -d" not in body)
    report("release contract: reads no secret",
           "secrets." not in body)

    # The suites this gate owns as their primary owner.
    report("release contract: runs the release gate suite",
           "test-release-artifacts.sh" in body)
    report("release contract: runs the desktop release-version suite",
           "test-desktop-release-version.py" in body)
    report("release contract: runs the desktop source-identity suite",
           "test-desktop-source-identity.sh" in body)
    report("release contract: runs the coverage guard self-test",
           "require-executed-coverage.test.sh" in body)
    report("release contract: bash -n on the release scripts",
           "bash -n" in body)

    # P1-C: every tooling file this workflow EXECUTES must be in its own trigger filter, or a
    # change to that file does not run the gate that syntax-checks and exercises it. Two were
    # missing - the coverage guard and its self-test - which is how this check came to exist.
    listed = set(((on.get("push") or {}).get("paths")) or [])
    fails = False
    if listed:
        executed = set()
        for m in re.finditer(r"(?:\./)?((?:scripts|release)/[A-Za-z0-9._/-]+)", text):
            p = m.group(1)
            if p.endswith((".sh", ".py")) or p.startswith("release/"):
                executed.add(p)
        # Only tooling that exists in the tree: a path named in prose is not a dependency.
        executed = {p for p in executed if os.path.exists(os.path.join(REPO, p))}
        unlisted = sorted(executed - listed)
        report("release contract: every tooling file it runs is in its paths filter",
               not unlisted, "unlisted=%s" % unlisted)
        report("release contract: the filter carries no documentation path",
               not any(p.endswith(".md") or p.startswith("docs/") for p in listed))
    else:
        fails = True
        report("release contract: declares a push paths filter", False, "none declared")

    # The two trigger lists are one authority, aliased (YAML anchor) or identical, so a push and
    # a pull_request cannot end up asserting different things about the same files.
    push_paths = ((on.get("push") or {}).get("paths")) or []
    pr_paths = ((on.get("pull_request") or {}).get("paths")) or []
    report("release contract: push and pull_request assert the same file set",
           push_paths == pr_paths and bool(push_paths),
           "push=%d pr=%d" % (len(push_paths), len(pr_paths)))
    report("release contract: workflow_dispatch retained for on-demand evidence",
           "workflow_dispatch" in on)
    return not fails


def check_source_verify():
    """The SOURCE gate: verify.yml. Nothing above describes this file."""
    text, doc, on = load(SOURCE_VERIFY)
    body = code_only(text)
    perms = doc.get("permissions") or {}
    report("source verify: read-only",
           perms.get("contents") == "read", str(perms))
    report("source verify: triggers on the long-lived branch only",
           (on.get("push") or {}).get("branches") == ["testing"],
           str((on.get("push") or {}).get("branches")))

    # E02 trigger policy (change-impact.py owns the complete matrix): start fail-closed from
    # **, exclude only pure prose Markdown and the historical pin-runs record, then re-include
    # the docs/fork release inputs and Apple signing guide that scripts really read. A plain
    # `!docs/**` would silently drop machine-read JSON/source assets too, so the exclusion is
    # deliberately Markdown-only and the re-inclusion is explicit.
    push = on.get("push") or {}
    pr = on.get("pull_request") or {}
    paths = push.get("paths") or []
    report("source verify: push uses ordered positive/negative paths, not subtractive ignore",
           paths[:1] == ["**"] and "paths-ignore" not in push, str(paths))
    report("source verify: pure prose Markdown and the pin-runs record are excluded",
           "!*.md" in paths and "!docs/*.md" in paths and "!docs/**/*.md" in paths
           and "!KNOWLEDGE/**" in paths and "!release/pin-runs.json" in paths, str(paths))
    report("source verify: machine-read docs remain in the filter",
           "docs/fork/**" in paths and "docs/APPLE-DEVELOPMENT-SIGNING.md" in paths, str(paths))
    report("source verify: the same filter applies to pull_request",
           (pr.get("paths") or []) == paths and "paths-ignore" not in pr,
           str(pr.get("paths")))

    # The race steps are kept deliberately and the reason is recorded beside them. Asserted so
    # that deleting one without building the final-candidate owner it needs fails here rather
    # than silently shrinking push-time coverage of packages nothing else races.
    report("source verify: the fork-data-path race step is present",
           "race on the fork's own data paths" in text)
    report("source verify: the configuration-surface race step is present",
           "race on the configuration surface" in text)
    report("source verify: the race ownership table is recorded",
           "final-candidate" in text and "deep_checks" in text)
    report("source verify: the header does not claim it skips the race suite",
           "does not\n# run the full unit suite, the race suite" not in text)

    # Stage C. The source gate stops executing the release-helper suite: it is not a property of
    # the source, and its primary owner is Release Contract Verification. The counter-assertion
    # (RCV still runs it) lives in check_release_contract_workflow, so the pair cannot both be
    # satisfied by deleting the suite everywhere.
    report("source verify: no longer executes the 92-case release-helper suite",
           not executes_release_suite(SOURCE_VERIFY),
           "executes at " + ", ".join("line %d" % n
                                      for n, _ in executes_release_suite(SOURCE_VERIFY)))


def code_only(text):
    """Strip whole-line comments so a structural check tests CODE, not prose.

    Written after this checker's own first version failed on the audit workflow because the
    workflow's header explains the rejected `continue-on-error` design in a comment. A check that
    a suppression key is absent must not be satisfied or defeated by the sentence describing why
    it is absent.
    """
    kept = []
    for line in text.splitlines():
        if line.lstrip().startswith("#"):
            continue
        # A trailing comment on a code line is left in place deliberately: removing it needs a
        # YAML-aware pass, and `key: value  # note` still has to be seen as code.
        kept.append(line)
    return "\n".join(kept)


def check_runtime_audit_split():
    """The Windows runtime gates live in their own workflow, as ordinary steps.

    This is the contract that stops the split from silently reverting. It was attempted the wrong
    way once already: the four runtime gates sat in the build workflow behind
    `continue-on-error: true`, which suppressed a failure instead of giving it an honest status.
    Both halves are asserted - the build workflow must NOT carry the runtime gates, and the audit
    workflow must carry them with no suppression.
    """
    if not os.path.isfile(AUDIT):
        report("runtime audit workflow exists", False, AUDIT)
        return
    with open(AUDIT, encoding="utf-8") as fh:
        audit = fh.read()
    with open(DESKTOP, encoding="utf-8") as fh:
        desktop = fh.read()

    # The build workflow's conclusion is what a release depends on, so every gate in it must mean
    # "the artifact is wrong". The runtime gates are about the RUNNER as much as the product.
    for gate in ("gate 5]", "gate 5b]", "gate 6]", "gate 7]"):
        report("build workflow: no %s runtime gate" % gate.rstrip("]"), gate not in desktop)

    # The audit workflow owns all four, under the same names.
    for gate in ("gate 5]", "gate 5b]", "gate 6]", "gate 7]"):
        report("runtime audit: has %s" % gate.rstrip("]"), gate in audit)

    # It must resolve the build run by workflow PATH, or a renamed or newly added workflow could
    # be audited instead of the one that actually built the installer.
    report("runtime audit: selects the build run by workflow path",
           'select(.path == ".github/workflows/client-desktop-windows.yml")' in audit)
    report("runtime audit: requires a successful build run", '"success"' in audit)

    # No suppression anywhere: the gates are ordinary steps, so a failure turns the workflow red
    # rather than being reported as a green run with a warning. Checked against CODE, so the
    # header's explanation of the rejected design cannot make this fail.
    audit_code = code_only(audit)
    report("runtime audit: no continue-on-error",
           "continue-on-error" not in audit_code)
    report("runtime audit: no `|| true` escape", "|| true" not in audit_code)

    # The unpacked tree the gates need is uploaded by the build workflow, and its name must match
    # NEITHER pattern release-artifacts.sh selects on - otherwise the release would download the
    # wrong artifact, or two of them. Asserted against the NAME, not against a comment about it.
    upload = re.search(r"name:\s*(jiejiebox-windows-unpacked\S*)", code_only(desktop))
    if upload is None:
        report("build workflow: uploads the unpacked tree for the audit", False)
    else:
        name = upload.group(1)
        report("build workflow: uploads the unpacked tree for the audit", True, name)
        report("unpacked artifact name matches neither release pattern",
               not name.endswith("-signed-test") and "build-records" not in name, name)

    # And the audit must stay non-release-blocking: the release gate consults the BUILD workflow
    # only. If this ever fails, a red runtime audit would start silently withholding releases.
    if os.path.isfile(GATE):
        with open(GATE, encoding="utf-8") as fh:
            gate = fh.read()
        report("release gate does not consult the runtime audit workflow",
               "runtime-audit" not in gate and "runtime_audit" not in gate)


def check_mobile_contract():
    """The mobile/Apple source contract has exactly one owner.

    `scripts/ci/test-low-memory.sh` used to run inside the LINUX artifact workflow, before that
    workflow had even built its binary, while its subject is the iOS buffer geometry. It now owns a
    workflow of its own. This asserts the result: one invoker, and it is not the Linux one.
    """
    for label, path in (
        ("server-linux-amd64.yml", LINUX),
        ("mobile-contract.yml", MOBILE),
    ):
        if not os.path.isfile(path):
            report("%s exists" % label, False, path)
            return
    with open(LINUX, encoding="utf-8") as fh:
        linux = code_only(fh.read())
    with open(MOBILE, encoding="utf-8") as fh:
        mobile = fh.read()
    mobile_code = code_only(mobile)

    report("linux artifact workflow no longer runs the mobile contract",
           "test-low-memory.sh" not in linux)
    report("mobile contract workflow runs it", "test-low-memory.sh" in mobile_code)
    report("mobile contract workflow has no continue-on-error",
           "continue-on-error" not in mobile_code)

    # Every workflow in the repository that INVOKES the script, so a second owner is caught
    # wherever it appears rather than only in the two files named above.
    owners = []
    for name in sorted(os.listdir(WF)):
        if not name.endswith(".yml"):
            continue
        with open(os.path.join(WF, name), encoding="utf-8") as fh:
            if "test-low-memory.sh" in code_only(fh.read()):
                owners.append(name)
    report("exactly one workflow owns the mobile contract",
           owners == ["mobile-contract.yml"], str(owners))


def check_mobile_concurrency():
    """A manual mobile candidate must survive pushes and other manual runs.

    GitHub keeps at most one RUNNING and one PENDING run per concurrency group. With a shared
    group, a later push cancels a manual candidate when cancel-in-progress is true, and even
    with cancel false a third manual run replaces the pending one. The structural fix is to
    give each dispatch its own group (`github.run_id`) while pushes keep the ref group, and
    to make cancel-in-progress false for workflow_dispatch.
    """
    with open(MOBILE, encoding="utf-8") as fh:
        doc = yaml.safe_load(fh.read())
    concurrency = doc.get("concurrency") or {}
    group = str(concurrency.get("group", ""))
    cancel = str(concurrency.get("cancel-in-progress", ""))

    report("mobile concurrency: manual dispatch gets a unique group (run_id)",
           "github.run_id" in group, group)
    report("mobile concurrency: group is event-aware and keeps the ref for pushes",
           "workflow_dispatch" in group and "github.ref" in group, group)
    report("mobile concurrency: dispatch is never cancelled",
           re.search(r"event_name\s*!=\s*['\"]workflow_dispatch['\"]", cancel) is not None,
           cancel)

    # Evaluate the actual expressions for representative events, rather than trusting the shape.
    # Only the two reviewed expression forms are supported: a future rewrite must update this
    # check deliberately instead of being silently accepted by a generic evaluator.
    def render(expression, event, ref, run_id):
        def evaluate(text):
            text = text.strip()
            if re.fullmatch(
                r"github\.event_name\s*==\s*['\"]workflow_dispatch['\"]\s*&&\s*"
                r"github\.run_id\s*\|\|\s*github\.ref",
                text,
            ):
                return run_id if event == "workflow_dispatch" else ref
            if re.fullmatch(
                r"github\.event_name\s*!=\s*['\"]workflow_dispatch['\"]",
                text,
            ):
                return event != "workflow_dispatch"
            raise ValueError("unreviewed GitHub expression: %s" % text)

        match = re.search(r"\$\{\{(.*?)\}\}", expression, re.S)
        if match:
            value = evaluate(match.group(1))
            prefix, suffix = expression[:match.start()], expression[match.end():]
            if prefix or suffix:
                return prefix + str(value) + suffix
            return value
        return evaluate(expression)

    push_group = render(group, "push", "refs/heads/testing", 1)
    push_group_2 = render(group, "push", "refs/heads/testing", 2)
    dispatch_group = render(group, "workflow_dispatch", "refs/heads/testing", 10)
    dispatch_group_2 = render(group, "workflow_dispatch", "refs/heads/testing", 11)
    report("mobile concurrency: two pushes share a group and supersede",
           push_group == push_group_2, "%s == %s" % (push_group, push_group_2))
    report("mobile concurrency: two dispatches get distinct groups",
           dispatch_group != dispatch_group_2, "%s != %s" % (dispatch_group, dispatch_group_2))
    report("mobile concurrency: a dispatch is not in a push's group",
           dispatch_group != push_group and dispatch_group_2 != push_group,
           "%s / %s vs %s" % (dispatch_group, dispatch_group_2, push_group))
    push_cancel = render(cancel, "push", "refs/heads/testing", 1)
    dispatch_cancel = render(cancel, "workflow_dispatch", "refs/heads/testing", 10)
    report("mobile concurrency: push cancels, dispatch does not",
           push_cancel is True and dispatch_cancel is False,
           "push=%r dispatch=%r" % (push_cancel, dispatch_cancel))


def check_coverage_semantics():
    """A gate that claims coverage must require a PASS, not merely a reported result.

    `grep -cE '^--- (PASS|FAIL|SKIP):'` counts tests that REPORTED, so an all-SKIP run satisfies it
    - which is how the reference suite could print "PASS: reference suite (N differential tests)"
    where every one of those N was a SKIP. The rule this asserts: no workflow may treat that count
    as evidence of execution, and the Linux workflow must use the checking script.
    """
    with open(LINUX, encoding="utf-8") as fh:
        linux_code = code_only(fh.read())
    report("linux workflow no longer counts reported tests as coverage",
           "'^--- (PASS|FAIL|SKIP):'" not in linux_code)
    report("linux workflow requires executed coverage",
           "require-executed-coverage.sh" in linux_code)

    # The same pattern must not reappear anywhere else as an execution claim.
    offenders = []
    for name in sorted(os.listdir(WF)):
        if not name.endswith(".yml"):
            continue
        with open(os.path.join(WF, name), encoding="utf-8") as fh:
            text = code_only(fh.read())
        if "'^--- (PASS|FAIL|SKIP):'" not in text:
            continue
        # interop-xray.yml counts the same way but ALSO requires PASS > 0, which is the correct
        # shape: the count there is a report, not the gate.
        if "grep -cE '^--- PASS:'" in text:
            continue
        offenders.append(name)
    report("no workflow treats reported-test count as coverage", not offenders, str(offenders))


def check_audit_sha_pin():
    """The runtime audit's tooling must come from the audited build's own commit.

    AUDITED_ARTIFACT_SHA == AUDIT_TOOLING_SHA. The earlier revision checked the tooling out at a
    BRANCH and merely printed when that branch was ahead of the build, which allows artifacts from
    commit A to be tested by scripts from commit B. That is silent in the direction that matters: a
    script made more tolerant keeps passing artifacts it no longer describes.

    These assertions exist so the pin cannot be relaxed back to a branch by a later edit.
    """
    if not os.path.isfile(AUDIT):
        report("runtime audit workflow exists", False, AUDIT)
        return
    with open(AUDIT, encoding="utf-8") as fh:
        raw = fh.read()
    audit = code_only(raw)

    # The tooling checkout is pinned to the audited SHA, not to a branch.
    report("audit tooling is checked out at the audited SHA",
           "ref: ${{ steps.audited.outputs.tooling_ref }}" in audit)
    report("audit tooling is NOT checked out at a branch",
           "steps.build.outputs.release_branch" not in audit)

    # The audited SHA is derived from workflow_run.head_sha / the dispatch input, and both paths
    # produce one normalised value.
    report("audit normalises the audited SHA from both triggers",
           "github.event.workflow_run.head_sha" in audit and "inputs.core_sha" in audit)

    # The assertion is present and it throws rather than warning.
    report("audit asserts AUDITED_BUILD_SHA == AUDIT_TOOLING_SHA",
           "AUDITED_BUILD_SHA" in audit and "AUDIT_TOOLING_SHA" in audit)
    report("the SHA mismatch is a hard failure, not a warning",
           "AUDITED_BUILD_SHA ($auditedSha) != AUDIT_TOOLING_SHA" in audit)

    # Every value the closure report has to carry is emitted.
    for value in ("AUDITED_BUILD_RUN_ID", "AUDITED_BUILD_RUN_NUMBER", "AUDITED_BUILD_SHA",
                  "AUDIT_TOOLING_SHA", "AUDITED_VERSION", "INSTALLER_ARTIFACT_NAME",
                  "UNPACKED_ARTIFACT_NAME"):
        report("audit emits %s" % value, value in audit)

    # Version metadata comes from the audited SHA, and a dispatched core_version must AGREE with it
    # rather than override it.
    report("version is read from the pinned checkout",
           "tooling/release/JIEJIE_VERSION" in audit)
    report("a dispatched core_version is verified against the audited SHA",
           "disagrees with release/JIEJIE_VERSION" in audit)

    # The diagnostic override is opt-in, empty by default, and announced.
    report("the tooling override defaults to empty",
           re.search(r"tooling_ref:.*\n(?:.*\n)*?\s+default: ''", audit) is not None)
    report("the tooling override is marked NON-RELEASE DIAGNOSTIC",
           "NON-RELEASE DIAGNOSTIC" in audit)

    # The selected run's own head_sha is asserted, not assumed from the query parameter.
    report("the selected build run's SHA is re-asserted",
           "not the audited SHA" in audit)


def check_step_output_ids():
    """Every `steps.<id>.outputs.*` reference must name a step id that EXISTS in that file.

    The first flight found this the hard way. The download step wrote `installer_path` and
    `unpacked_dir` but declared no `id`, so `steps.build.outputs.unpacked_dir` resolved to the empty
    string and gate 5 looked for the daemon at "/resources/daemon/sing-box-daemon.exe". It reported
    "the daemon does not exist", which reads like a product failure and was purely plumbing.

    GitHub does not validate this at parse time - an unknown step id is simply empty - so it has to
    be asserted here.
    """
    for label, path in (("runtime audit", AUDIT), ("desktop installer", DESKTOP),
                        ("release", RELEASE), ("verify", VERIFY)):
        if not os.path.isfile(path):
            report("%s exists for step-id check" % label, False, path)
            continue
        with open(path, encoding="utf-8") as fh:
            text = fh.read()

        declared = set(re.findall(r"^\s+id:\s*([A-Za-z0-9_-]+)\s*$", text, re.M))
        referenced = set(re.findall(r"steps\.([A-Za-z0-9_-]+)\.outputs\.", text))
        unknown = sorted(referenced - declared)
        report("%s: every steps.<id>.outputs reference names a declared id" % label,
               not unknown, "unknown=%s declared=%s" % (unknown, sorted(declared)))

        # And the writer side: a step that emits to GITHUB_OUTPUT must be readable by id, or its
        # values are unreachable.
        for match in re.finditer(
                r"^      - name: (.*)\n((?:.*\n)*?)(?=^      - |\Z)", text, re.M):
            body = match.group(2)
            if "GITHUB_OUTPUT" not in body:
                continue
            if re.search(r"^\s+id:\s*[A-Za-z0-9_-]+\s*$", body, re.M):
                continue
            # A step that writes outputs for later steps needs an id. Steps that only write to
            # GITHUB_STEP_SUMMARY are not in scope.
            if "GITHUB_STEP_SUMMARY" in body and "GITHUB_OUTPUT" not in body:
                continue
            report("%s: output-writing step %r declares an id" % (label, match.group(1).strip()),
                   False, "writes GITHUB_OUTPUT with no id")


def check_apple_resolve_once():
    """One workflow run resolves ONE Apple client SHA, and every job consumes it.

    libbox, ios and macos run on SEPARATE runners with separate workspaces, so the frozen state
    file that keeps one shell consistent cannot keep one WORKFLOW consistent. Without a resolver
    job whose output the others read, this sequence is possible:

        libbox resolves main -> A
        someone pushes  main -> B
        ios resolves    main -> B

    and one release carries two Apple client commits. These assertions exist so the fix cannot be
    undone back to per-job resolution.
    """
    if not os.path.isfile(APPLE):
        report("apple workflow exists", False, APPLE)
        return
    with open(APPLE, encoding="utf-8") as fh:
        raw = fh.read()
    apple = code_only(raw)

    report("apple workflow has a resolve-apple-source job", "resolve-apple-source:" in apple)
    report("the resolver publishes apple_client_sha",
           "apple_client_sha: ${{ steps.resolve.outputs.apple_client_sha }}" in apple)

    # Consumers depend on it and READ it.
    for consumer in ("libbox", "ios", "macos"):
        report("%s needs the resolver" % consumer,
               re.search(r"^  %s:\n(?:.*\n)*?    needs:.*resolve-apple-source" % consumer,
                         apple, re.M) is not None)
    report("libbox reads the resolved SHA",
           "needs.resolve-apple-source.outputs.apple_client_sha" in apple)

    # And none of them may resolve the branch tip again. `checkout ios|macos` is allowed - it
    # consumes the seeded state file - but `resolve` re-asks the remote.
    offenders = []
    for match in re.finditer(r"^  ([a-z][a-z-]*):\n((?:.*\n)*?)(?=^  [a-z]|\Z)", apple, re.M):
        name, body = match.group(1), match.group(2)
        if name == "resolve-apple-source":
            continue
        if "apple-client-source.sh resolve" in body:
            offenders.append(name)
    report("no job re-resolves the Apple source", not offenders, str(offenders))

    # Only the resolver may ask the remote for a branch tip.
    ls_remote_jobs = []
    for match in re.finditer(r"^  ([a-z][a-z-]*):\n((?:.*\n)*?)(?=^  [a-z]|\Z)", apple, re.M):
        name, body = match.group(1), match.group(2)
        if "ls-remote" in body and name != "resolve-apple-source":
            ls_remote_jobs.append(name)
    report("only the resolver consults the remote", not ls_remote_jobs, str(ls_remote_jobs))

    # The gitlink is reported, not required, unless the operator asks for the old behaviour.
    report("the gitlink is no longer a hard equality by default",
           "APPLE_CLIENT_REQUIRE_GITLINK" in apple)


# ---------------------------------------------------------------------------
# Target state: V6 Stage 1-3
# ---------------------------------------------------------------------------
#
# These assertions describe where the release authority is GOING, not where it is. The default
# run above must stay green on every commit; this section is expected to fail until the Unix
# Stage 1-3 work lands, and turning it green is the acceptance criterion for that work.
#
# They are deliberately limited to the FIVE facts V6 fixed and that need no further product
# decision. In particular there is NO assertion about Android artifact field names or Apple
# canonical Libbox metadata shape: those directions are agreed but their exact form should be
# settled by the implementation in Stages 4-7, and a checker written first would distort the
# implementation to satisfy itself. Adding them later is the point, not an omission.
#
# Nothing here asserts "this file must be deleted". A retired verdict ENGINE may keep its
# parser, its fixtures and its self-test - V6 section 4.4 says so explicitly - so what is
# asserted is that a SECOND may-release authority is no longer reachable from the release path.


def executes_release_suite(path):
    """Code lines of `path` that RUN the release suite (not comment lines, not path filters).

    The distinction matters more than it looks. `release-contract-verify.yml` MENTIONS the suite
    in its `paths:` filter, in its `bash -n` list and in `grep` guards that assert the suite still
    wires its own mock `gh`. None of those is "this workflow runs the 92 cases", and a substring
    test would read all of them as execution - which is how a checker reports the opposite of the
    truth. So only lines that would actually invoke it are counted.
    """
    if not os.path.isfile(path):
        return []
    hits = []
    for number, line in enumerate(open(path, encoding="utf-8").read().splitlines(), 1):
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        if RELEASE_SUITE not in stripped:
            continue
        # A path-filter entry, a syntax-check list entry, or a grep that merely names the file.
        if stripped.startswith("- "):
            continue
        if stripped.startswith(("grep ", "for f in ", "scripts/ci/prepare-desktop-client.sh")):
            continue
        if stripped.endswith("\\"):  # a continuation inside such a list
            continue
        hits.append((number, stripped))
    return hits


def check_target_state_v6():
    """The V6 Stage 1-3 terminal state. EXPECTED to fail before that work is done."""
    print("== target state: V6 Stage 1-3 (release authority) ==")
    print("   These describe a state the repository is not in yet; failures below are the")
    print("   work list for the Unix round, not regressions.")
    print()

    # --- 1 & 2: the two gates that must stop running the suite ------------------
    for label, path in (("Verify", SOURCE_VERIFY), ("Formal Release", RELEASE)):
        hits = executes_release_suite(path)
        report("V6-1/2 %s no longer executes the full 92-case suite" % label,
               not hits,
               ("still executes at " + ", ".join("line %d" % n for n, _ in hits)) if hits
               else "no invocation found")

    # --- 3: RCV is the workflow primary owner ----------------------------------
    # Two halves, and both are needed: RCV must still run it, AND it must be the only workflow
    # that does. The second half is what stops the change from becoming a deletion.
    rcv_hits = executes_release_suite(VERIFY)
    report("V6-3 Release Contract Verification still executes the full suite",
           bool(rcv_hits),
           ("executes at " + ", ".join("line %d" % n for n, _ in rcv_hits)) if rcv_hits
           else "NO invocation found - the suite lost its owner")
    others = []
    for name in sorted(os.listdir(WF)):
        if not name.endswith((".yml", ".yaml")):
            continue
        path = os.path.join(WF, name)
        if os.path.abspath(path) == os.path.abspath(VERIFY):
            continue
        if executes_release_suite(path):
            others.append(name)
    report("V6-3 no other workflow executes the full suite",
           not others,
           "also executes: %s" % ", ".join(others) if others else "sole owner")

    # --- 4: Formal Release requires exact-SHA Verify AND RCV evidence ----------
    # Asserted across the TWO files that together make the requirement, because naming the
    # workflow files inside release.yml would be the wrong design: the release path does not know
    # or care which gates exist, it asks the canonical authority for "the required evidence" and
    # the authority decides what that means. So the requirement is a pair:
    #
    #   release.yml              calls release-artifacts.sh evidence   (it consumes the verdict)
    #   release-artifacts.sh     REQUIRED_EVIDENCE names each gate     (it defines the question)
    #
    # Asserting only the first would pass for an authority whose REQUIRED_EVIDENCE list was
    # emptied - the release would call `evidence`, be told nothing, and publish. Asserting both
    # is what makes the requirement real.
    rel_code = ""
    if os.path.isfile(RELEASE):
        with open(RELEASE, encoding="utf-8") as fh:
            rel_code = "\n".join(l for l in fh.read().splitlines()
                                 if not l.strip().startswith("#"))
    gate_code = ""
    if os.path.isfile(GATE):
        with open(GATE, encoding="utf-8") as fh:
            gate_code = fh.read()
    report("V6-4 Formal Release consumes the canonical evidence verdict",
           "release-artifacts.sh evidence" in rel_code,
           "release.yml calls evidence" if "release-artifacts.sh evidence" in rel_code
           else "release.yml never calls the evidence subcommand")
    report("V6-4 the canonical authority is non-empty and names both gates",
           "REQUIRED_EVIDENCE=(" in gate_code
           and "verify.yml" in gate_code
           and "release-contract-verify.yml" in gate_code,
           "REQUIRED_EVIDENCE declares verify.yml and release-contract-verify.yml")
    for label, name in (("Verify", "verify.yml"),
                        ("Release Contract Verification", "release-contract-verify.yml")):
        report("V6-4 %s is a required evidence gate" % label,
               name in gate_code,
               "named in REQUIRED_EVIDENCE" if name in gate_code else "absent")

    # --- 5: exactly one may-release verdict authority --------------------------
    # Read as: can anything OTHER than release-artifacts.sh decide "this SHA may be released"?
    # The acceptance engine counts as a second authority while it is reachable from the release
    # path; a parser or fixture it leaves behind does not.
    gate_selector = os.path.isfile(GATE) and "newest_run" in open(GATE, encoding="utf-8").read()
    report("V6-5 release-artifacts.sh holds the run-selection primitive",
           gate_selector,
           "newest_run present" if gate_selector else "no selection primitive found")

    acceptance_used = "verify-release-acceptance.sh" in rel_code
    report("V6-5 verify-release-acceptance.sh is not a second release verdict",
           not acceptance_used,
           "release.yml invokes it" if acceptance_used
           else "not reachable from release.yml")

    # The acceptance engine's own SELF-TEST is the other half of "is it still an authority".
    #
    # The criterion is NOT "no workflow mentions it". The release-tooling owner is allowed - and
    # expected - to keep running the engine's 18-snapshot self-test, because that is a test of a
    # release tool and Release Contract Verification is where release-tool tests live. What must
    # not exist is a workflow that holds the engine up as the gate a RELEASE depends on, which is
    # what verify.yml was doing while nothing on the release path called the engine at all.
    #
    # So the owner is exempt and every other workflow is checked. Before this exemption the check
    # failed on release-contract-verify.yml after the self-test was correctly moved there, which
    # is a check refusing the right answer - the same defect class as a check accepting the wrong
    # one, and worth the comment.
    engine_gates = []
    for name in sorted(os.listdir(WF)):
        if not name.endswith((".yml", ".yaml")):
            continue
        if os.path.abspath(os.path.join(WF, name)) == os.path.abspath(VERIFY):
            continue
        with open(os.path.join(WF, name), encoding="utf-8") as fh:
            body = "\n".join(l for l in fh.read().splitlines()
                             if not l.strip().startswith("#"))
        if "verify-release-acceptance-test.sh" in body:
            engine_gates.append(name)
    report("V6-5 no workflow but the release-tooling owner declares the acceptance engine",
           not engine_gates,
           ("still declared in: " + ", ".join(engine_gates)) if engine_gates
           else "only release-contract-verify.yml, which owns release-tool tests")

    print()
    print("V6 target state (Stage 1-3): %d passed, %d failed" % (passed, failed))
    if failed:
        print()
        print("NOT YET ACHIEVED - %d Stage 1-3 criterion(s) outstanding." % failed)
        print("This is the expected result until the Unix Stage 1-3 work lands; the default")
        print("run above is what reports repository regressions.")
    return 1 if failed else 0


# The release-blocking producer workflows. Each one produces an artifact the release consumes, so
# each one's run is a CANDIDATE, and a canceled candidate is a candidate that cannot be released.
PRODUCERS = [
    "server-linux-amd64.yml",
    "client-macos.yml",
    "windows-core-amd64.yml",
    "android-core-arm64.yml",
    "client-desktop-windows.yml",
    "client-apple.yml",
]


def check_producer_concurrency():
    """A manual candidate must not be cancellable by a later manual dispatch.

    The rule, and why it is not "always false":

        push + dispatch   a superseded PUSH may cancel (the branch moved; that run is about a
                          commit nobody will release), but a dispatch must NEVER cancel another
                          manual candidate - the operator chose that commit and may deliberately
                          be building two.
        dispatch only     cancel-in-progress: false, or no concurrency group at all.

    `server-linux-amd64.yml` and `client-macos.yml` were both dispatch-only with
    `cancel-in-progress: true`, so a second dispatch silently canceled the first candidate. The
    failure mode is nasty because both runs look successful in isolation: the first reports
    "cancelled", which reads as an operator action, and the release then has no successful run at
    the SHA it wants.

    Three outcomes are accepted, and nothing else:
      * no concurrency group            -> nothing to join, so nothing to cancel;
      * cancel-in-progress: false       -> explicit;
      * an expression guarded on event  -> must be false for workflow_dispatch.
    """
    problems = []
    for name in PRODUCERS:
        path = os.path.join(REPO, ".github", "workflows", name)
        if not os.path.isfile(path):
            problems.append(name + " is missing")
            continue
        with open(path, encoding="utf-8") as handle:
            doc = yaml.safe_load(handle.read())
        # PyYAML resolves the bare key `on` to True.
        triggers = doc.get("on") or doc.get(True) or {}
        dispatch_only = set(triggers.keys()) == {"workflow_dispatch"}

        concurrency = doc.get("concurrency")
        if concurrency is None:
            continue  # nothing to cancel
        if isinstance(concurrency, str):
            # A bare string is a group with the default cancel-in-progress: true.
            problems.append(
                "%s declares a bare concurrency group, which defaults to cancel-in-progress: "
                "true - a manual candidate could be canceled" % name
            )
            continue

        cancel = concurrency.get("cancel-in-progress", True)
        if cancel is False:
            continue
        if cancel is True:
            problems.append(
                "%s sets cancel-in-progress: true%s"
                % (name, " and is dispatch-only, so a later dispatch cancels the candidate"
                   if dispatch_only else "")
            )
            continue

        # An expression. It must be impossible for it to be true under workflow_dispatch.
        text = str(cancel)
        guarded = re.search(r"event_name\s*!=\s*['\"]workflow_dispatch['\"]", text)
        if not guarded:
            problems.append(
                "%s guards cancel-in-progress with %r, which does not exempt workflow_dispatch"
                % (name, text)
            )
        if dispatch_only and not guarded:
            problems.append(name + " is dispatch-only and must not cancel at all")

    report(
        "producer concurrency: no manual candidate can be canceled",
        not problems,
        "; ".join(problems) if problems else "%d producers, all manual-safe" % len(PRODUCERS),
    )
    return problems


def check_gh_token():
    """Every release-path step that runs `gh` must authenticate it.

    `gh` refuses to talk to the API inside a workflow unless GH_TOKEN is in the step's environment,
    and the failure it prints names the WRONG cause:

        gh: To use GitHub CLI in a GitHub Actions workflow, set the GH_TOKEN environment variable.
        FAIL: cannot resolve workflow '.github/workflows/verify.yml' in '<owner>/<repo>'.
              Check the repository name and that the workflow still exists.

    The second line is the one a reader acts on, and it sends them to the workflow list, where
    nothing is wrong. The Formal Release died at its fourth step on exactly this, before it could
    resolve the tag or download a single artifact - and because the release path had never been
    executed, nothing had ever noticed.

    Static on purpose: the defect is a missing key in one step's `env`, which is visible in the YAML
    and invisible to every runtime test, because those supply their own token.

    Scanning the step's `run` block for a literal `gh` is NOT enough, and the first version of this
    check did only that: it reported "1 authenticated, no offenders" while the release was failing on
    a step whose `gh api` call lives INSIDE `release-artifacts.sh`. So the check is two-sided - a
    literal `gh` in the step, and a `release-artifacts.sh` subcommand that reaches the API.
    """
    # `load` returns (text, document, on) - a tuple, not the document. Unpacked explicitly because
    # getting this wrong is a unit-test failure only the interpreter catches, and it cost a run.
    text, workflow, on = load(os.path.join(WF, "release.yml"))
    jobs = workflow.get("jobs") or {}

    # Derived by reading release-artifacts.sh, not guessed: `resolve_workflow_id` and `newest_run`
    # are the only API readers, and `download`/`desktop`/`macos-dmg` shell out to `gh run download`.
    # `macos-dmg` is here because it resolves a workflow and lists a run's artifacts before
    # downloading one; leaving it out would let a future edit drop the step's GH_TOKEN and fail the
    # step with a message naming the workflow rather than the token.
    api_subcommands = {"evidence", "pin-evidence", "plan", "download", "desktop", "macos-dmg"}

    offenders = []
    authenticated = 0
    for job_name, job in jobs.items():
        for index, step in enumerate(job.get("steps") or [], 1):
            run = step.get("run") or ""
            body = "\n".join(
                "" if line.lstrip().startswith("#") else line.split(" #", 1)[0]
                for line in run.split("\n")
            )
            subcommands = set(re.findall(r"release-artifacts\.sh\s+([a-z][a-z-]*)", body))
            uses_api = bool(subcommands & api_subcommands)
            literal_gh = bool(
                re.search(r"(?:^|[;&|(]|\bthen\s+|\bdo\s+|\$\(\s*)gh\s+[a-z]", body, re.M))
            if not (uses_api or literal_gh):
                continue
            env = step.get("env") or {}
            if any(str(key).upper() in ("GH_TOKEN", "GITHUB_TOKEN") for key in env):
                authenticated += 1
                continue
            why = "gh" if literal_gh else "/".join(sorted(subcommands & api_subcommands))
            offenders.append("%s step %d (%s) needs %s" % (
                job_name, index, step.get("name", "<unnamed>"), why))
    report("gh token: every release step that reaches the API authenticates it", not offenders,
           "%d authenticated; offenders: %s" % (authenticated, offenders or "none"))


def check_shell_line_endings():
    """Every shell script anything EXECUTES must have LF endings in the index.

    A CRLF shell script is not merely untidy. Its shebang becomes `#!/usr/bin/env bash\r`, and on
    Linux that resolves to an interpreter named `bash\r`:

        /usr/bin/env: 'bash\r': No such file or directory

    The message names the interpreter, not the file, so it points at /usr/bin/env. On Windows the
    same file runs perfectly, and `bash -n` says the syntax is fine, because Git Bash tolerates the
    carriage return. Nothing local can see it.

    This is checked against the INDEX rather than the working tree, because the index is what CI
    checks out. `git ls-files --eol` reports `i/crlf` for exactly this condition, and
    `scripts/publish-apple-beta.sh` sat that way until a fixture ran it - which is how this check
    came to exist: the defect had been committed for rounds and was invisible until something
    finally executed the file directly instead of sourcing it.
    """
    import shutil
    import subprocess

    git = shutil.which("git")
    if git is None:
        print("SKIP  %-64s %s" % ("line endings: index is readable",
                                  "git not on PATH for this process"))
        return
    try:
        listing = subprocess.run(
            [git, "-C", REPO, "ls-files", "--eol"],
            capture_output=True, text=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError) as error:
        report("line endings: index is readable", False, str(error))
        return

    bad = []
    for line in listing.splitlines():
        if not line.strip() or "i/crlf" not in line:
            continue
        path = line.split("\t")[-1].strip()
        if not path.endswith((".sh", ".bash")):
            continue
        bad.append(path)

    report(
        "line endings: no shell script is CRLF in the index",
        not bad,
        ("would fail on Linux as an interpreter named bash plus a carriage return: "
         + ", ".join(bad)) if bad else "all LF",
    )


def check_executable_invocations():
    """A workflow that runs `./script.sh` needs that file to carry the executable bit.

    Found by the first real GitHub Ubuntu run of this branch: the release-contract gate invoked
    `./scripts/ci/test-desktop-source-identity.sh` and the step died with exit code 126 -
    "Permission denied" - because the file's git mode was 100644. Nothing on Windows notices:
    the local runs used `bash <file>`, which does not consult the mode, and git's index mode is
    invisible in an editor. The suite that existed to catch a broken identity check was itself
    unrunnable, and it reported as a FAILURE step rather than as a broken invocation.

    Two things are asserted, and the second is the one that generalises:
      * every `./<path>.sh` invocation in a workflow names a file whose INDEX mode is 100755;
      * and conversely, a tracked `.sh` under scripts/ that no workflow runs via `./` is
        reported, because a mode that is merely untidy today becomes the same failure the
        moment someone changes the invocation.

    The index is read with `git ls-files -s` rather than the filesystem: on Windows the
    filesystem has no executable bit, and what CI checks out is the index mode.
    """
    import shutil
    import subprocess
    git = shutil.which("git")
    if git is None:
        # Not every host that runs this checker has git on PATH - a Windows workstation may use
        # a portable copy the shell has but the process environment does not. This check is a
        # convenience on top of the real gate (CI runs it on Ubuntu, where git is always present
        # and the index mode is what is checked out), so a missing git is reported as SKIP rather
        # than as a failure. Reporting FAIL here would make the default suite red for an
        # environment reason, which is exactly what the default suite must never do.
        print("SKIP  %-64s %s" % ("executable bit: git index is readable",
                                  "git not on PATH for this process"))
        return
    try:
        listing = subprocess.run(
            [git, "-C", REPO, "ls-files", "-s", "scripts/ci"],
            capture_output=True, text=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError) as error:
        report("executable bit: git index is readable", False, str(error))
        return

    modes = {}
    for line in listing.splitlines():
        parts = line.split(None, 3)
        if len(parts) == 4:
            modes[parts[3]] = parts[0]

    invoked = set()
    for name in sorted(os.listdir(WF)):
        if not name.endswith((".yml", ".yaml")):
            continue
        with open(os.path.join(WF, name), encoding="utf-8") as fh:
            for line in fh.read().splitlines():
                stripped = line.strip()
                if stripped.startswith("#"):
                    continue
                for match in re.finditer(r"\./((?:scripts|\.github)/[A-Za-z0-9._/-]+\.sh)", stripped):
                    invoked.add(match.group(1))

    bad = sorted(p for p in invoked if modes.get(p) not in (None, "100755"))
    report("executable bit: every ./<script>.sh invocation is mode 100755",
           not bad,
           ("not executable: " + ", ".join("%s (%s)" % (p, modes.get(p)) for p in bad)) if bad
           else "%d invocation(s) checked" % len(invoked))

    # And the reverse direction, so a non-executable script cannot sit waiting for an invocation
    # change to break it. Only .sh: a .py is run through `python3`, which never needs the bit.
    stray = sorted(p for p, m in modes.items()
                   if p.endswith(".sh") and m != "100755" and p not in invoked)
    report("executable bit: no tracked scripts/ci/*.sh is left non-executable",
           not stray,
           ("non-executable: " + ", ".join(stray)) if stray else "all .sh are 100755")


def check_release_prepare():
    """Release preparation must be able to freeze pins without being able to publish.

    This workflow is the only thing in the repository that writes dependency pins and then creates
    a release tag, so three properties are asserted rather than trusted:

      1. it cannot publish. `contents: write` is needed to push the freeze commit and the tag, and
         that is exactly why publishing must NOT be reachable from here - the tag is the last act,
         and Release (which downloads artifacts CI already built) stays the only publisher.
      2. it cannot run two preparations at once, and a preparation is never cancelled: two runs
         racing the same pins is the state this workflow exists to prevent.
      3. no `${{ inputs.* }}` appears inside a `run:` body. `${{ }}` is substituted before the
         shell sees the text, so an input carrying a backtick or `"; rm -rf /"` becomes shell
         syntax. Every input here reaches the shell through `env:` instead.

    The tag step is asserted to be gated on BOTH `create_tag` and `not dry_run`, because a dry run
    that could tag would make the safe default the dangerous one.
    """
    if not os.path.isfile(PREPARE):
        report("release preparation workflow exists", False, PREPARE)
        return
    text, workflow, on = load(PREPARE)
    jobs = workflow.get("jobs") or {}
    steps = [step for job in jobs.values() for step in (job.get("steps") or [])]

    declared_inputs = set(inputs_of(on))
    report("release preparation: declares dry_run, create_tag, version and tag",
           {"dry_run", "create_tag", "version", "tag"} <= declared_inputs,
           "inputs=%s" % sorted(declared_inputs))

    dry_run = (inputs_of(on).get("dry_run") or {}).get("default")
    report("release preparation: dry run is the default", dry_run is True, "default=%r" % dry_run)

    leaky = []
    for index, step in enumerate(steps, 1):
        body = step.get("run") or ""
        for match in re.finditer(r"\$\{\{\s*inputs\.[A-Za-z0-9_-]+", body):
            leaky.append("step %d (%s): %s" % (index, step.get("name", "<unnamed>"), match.group(0)))
    report("release preparation: no input is interpolated into a shell body",
           not leaky, "; ".join(leaky) or "inputs travel through env")

    tag_steps = [step for step in steps if "git tag" in (step.get("run") or "")]
    report("release preparation: there is exactly one tag-creating step", len(tag_steps) == 1,
           "%d found" % len(tag_steps))
    if tag_steps:
        condition = str(tag_steps[0].get("if") or "")
        report("release preparation: the tag step needs create_tag AND not dry_run",
               "inputs.create_tag" in condition and "inputs.dry_run" in condition,
               "if=%s" % (condition or "<none>"))
    tag_guards = [step for step in steps if step.get("name") == "refuse legacy direct tag creation"]
    report("release preparation: a legacy create_tag request fails closed before tagging",
           len(tag_guards) == 1
           and "inputs.create_tag" in str(tag_guards[0].get("if") or "")
           and "inputs.dry_run" in str(tag_guards[0].get("if") or "")
           and "exit 1" in (tag_guards[0].get("run") or ""),
           "%d guard step(s)" % len(tag_guards))

    concurrency = workflow.get("concurrency") or {}
    report("release preparation: a preparation is never cancelled concurrently",
           concurrency.get("cancel-in-progress") is False
           and isinstance(concurrency.get("group"), str),
           "concurrency=%r" % concurrency)

    report("release preparation: it cannot publish a release",
           "gh release" not in text and "release-artifacts.sh publish" not in text,
           "no `gh release` and no publish subcommand in this workflow")

    # v0.1.42: re-staging the worktree after apply reverted the staged gitlinks.
    commit_step = next((step for step in steps if step.get("id") == "push"), {})
    stage_lines = re.findall(r"^\s*(git add .+)$", commit_step.get("run", ""), re.M)
    report("release preparation: staging preserves the client gitlinks",
           stage_lines == ["git add -- go.mod go.sum test/go.mod test/go.sum release/source-lock.json release/pin-runs.json"],
           str(stage_lines))
    commit_index = next((index for index, step in enumerate(steps) if step is commit_step), -1)
    push_index = next((index for index, step in enumerate(steps)
                       if 'git push origin "HEAD:testing"' in (step.get("run") or "")), -1)
    report("release preparation: committed pins are rechecked before push",
           0 <= commit_index < push_index and any(
               "release-freeze.py verify --lock release/source-lock.json" in (step.get("run") or "")
               and "check-libbox-abi.sh --pin-only" in (step.get("run") or "")
               for step in steps[commit_index + 1:push_index]),
           "commit step %d, push step %d" % (commit_index + 1, push_index + 1))

    evidence = [step for step in steps
                if re.search(r"release-artifacts\.sh evidence(?:\s|$)", step.get("run") or "")]
    report("release preparation: the evidence step exists and authenticates gh", len(evidence) == 1,
           "%d found" % len(evidence))
    if evidence:
        env = evidence[0].get("env") or {}
        report("release preparation: the evidence step sets GH_TOKEN",
               any(str(key).upper() in ("GH_TOKEN", "GITHUB_TOKEN") for key in env),
               "env keys=%s" % sorted(env))

    overlay = next((step for step in steps
                    if step.get("name") == "check out explicit candidate data for read-only inspection"), {})
    overlay_hide = next((step for step in steps
                         if step.get("name") == "hide the read-only candidate overlay from the trusted checkout status"), {})
    report("release preparation: trusted tools stay on testing; explicit candidate data is a separate checkout",
           "candidate_sha" in declared_inputs
           and "ref" not in (steps[0].get("with") or {})
           and str((overlay.get("with") or {}).get("ref") or "") == "${{ inputs.candidate_sha }}"
           and str((overlay.get("with") or {}).get("path") or "") == ".e08-candidate-data"
           and ".e08-candidate-data" in (overlay_hide.get("run") or ""),
           "normal branch checkout is not forced to candidate SHA")
    preflight = next((step for step in steps if step.get("id") == "mode"), {})
    preflight_run = preflight.get("run") or ""
    report("release preparation: preflight validates the pinned candidate and detects its marker",
           "INPUT_CANDIDATE_SHA" in preflight_run
           and "release-prepare-plan.py check-marker" in preflight_run
           and "release-prepare-plan.py check-checkout" in preflight_run
           and "--dispatch-ref" in preflight_run and "--head-branch" in preflight_run
           and "--candidate-head" in preflight_run and "--candidate-branch" in preflight_run
           and '.e08-candidate-data' in preflight_run
           and "merge-base --is-ancestor" in preflight_run
           and "pinned=true" in preflight_run
           and "candidate_sha=$candidate" in preflight_run,
           "mode step pins explicit and marked candidates")
    pinned_steps = {
        "inspect the pinned candidate read-only": "true",
        "resolve every declared dependency branch": "not",
        "compare the branch tips with the pins this tree builds": "not",
        "move the pins that are behind": "not",
        "freeze the source lock": "not",
        "carry moved-pin observations into the pin-run record": "not",
        "record whether a pin actually moved": "not",
        "the frozen pins still satisfy the repository's source gates": "not",
        "commit the frozen candidate locally": "not",
        "push the frozen candidate": "not",
        "require exact-SHA evidence for the candidate": "not",
        "require strict pin-run coverage at the candidate": "not",
    }
    pinned_guard_errors = []
    for name, direction in pinned_steps.items():
        step = next((item for item in steps if item.get("name") == name), {})
        condition = str(step.get("if") or "")
        expected = "== 'true'" if direction == "true" else "!= 'true'"
        if expected not in condition:
            pinned_guard_errors.append("%s: %r" % (name, condition))
    report("release preparation: pinned mode skips every resolve/apply/build/write/evidence wait step",
           not pinned_guard_errors, "; ".join(pinned_guard_errors) or "all guarded")
    pinned = next((step for step in steps
                   if step.get("name") == "inspect the pinned candidate read-only"), {})
    pinned_code = "\n".join(line for line in (pinned.get("run") or "").splitlines()
                            if not line.lstrip().startswith("#"))
    report("release preparation: pinned audit is read-only and reads the real candidate evidence",
           "$PREP_TRUSTED_ROOT/scripts/ci/release-freeze.py" in pinned_code
           and '--repo "$PREP_SOURCE_ROOT"' in pinned_code
           and 'verify --lock "$PREP_SOURCE_ROOT/release/source-lock.json" --strict' in pinned_code
           and "evidence-state" in pinned_code and "--allow-not-ready" in pinned_code
           and "resolve --out build/pinned-upstream-resolve.tsv" in pinned_code
           and 'release-freeze.py" --repo "$PREP_SOURCE_ROOT" check' in pinned_code
           and "--json build/pinned-upstream-report.json" in pinned_code
           and "$PREP_TRUSTED_ROOT/scripts/ci/release-artifacts.sh" in pinned_code
           and "./scripts/ci/" not in pinned_code and "python3 scripts/ci/" not in pinned_code
           and "release-freeze.py apply" not in pinned_code
           and "release-freeze.py snapshot" not in pinned_code
           and "go build" not in pinned_code and "go vet" not in pinned_code
           and "git commit" not in pinned_code and "git push" not in pinned_code,
           "inspect = verify + observation-only resolve/check + evidence-state")
    report("release preparation: failed strict candidate check is recorded and blocks plan ready",
           "verify_rc=0" in pinned_code and "candidate-validation.json" in pinned_code
           and '"failed"' in pinned_code and 'exit "$verify_rc"' in pinned_code,
           "strict validation status is persisted for plan")
    preevidence = next((step for step in steps if step.get("id") == "preevidence"), {})
    source_gate = next((step for step in steps
                        if step.get("name") == "the frozen pins still satisfy the repository's source gates"), {})
    report("release preparation: unchanged exact-SHA evidence avoids repeated local build/vet",
           "evidence-state" in (preevidence.get("run") or "")
           and "steps.preevidence.outputs.reuse_local_build" in str(source_gate.get("if") or "")
           and "steps.change.outputs.changed == 'true'" in str(source_gate.get("if") or ""),
           "source gates conditional on changed/reused evidence")
    commit_code = "\n".join(line for line in (commit_step.get("run") or "").splitlines()
                            if not line.lstrip().startswith("#"))
    report("release preparation: new candidates carry an identity trailer for repeat-dispatch pinning",
           "Release-Prepared-Candidate: v$PREP_VERSION" in commit_code
           and "Release-Prepared-Lock: $lock_blob" in commit_code,
           "commit message trailers")
    plan_step = next((step for step in steps
                      if step.get("name") == "write the machine-readable preparation plan and summary"), {})
    plan_code = plan_step.get("run") or ""
    read_plan_step = next((step for step in steps
                           if step.get("name") == "read the real candidate and its existing evidence for the plan"), {})
    read_plan_code = read_plan_step.get("run") or ""
    plan_upload = next((step for step in steps
                        if step.get("name") == "upload the candidate evidence records"), {})
    plan_paths = str((plan_upload.get("with") or {}).get("path") or "")
    report("release preparation: emits one machine-readable plan and retains it as an artifact",
           "scripts/ci/release-prepare-plan.py" in plan_code
           and "build/release-prepare-plan.json" in plan_code
           and "GITHUB_STEP_SUMMARY" in plan_code
           and "build/release-prepare-plan.json" in plan_paths
           and "build/evidence-state.json" in plan_paths
           and "--upstream-report" in plan_code
           and "--candidate-validation" in plan_code and "--flow-status" in plan_code
           and "candidate-validation.json" in plan_paths
           and "$PREP_TRUSTED_ROOT/scripts/ci/release-prepare-plan.py" in plan_code
           and "$PREP_TRUSTED_ROOT/scripts/ci/release-prepare-coverage.sh" in read_plan_code
           and '--lock-after "$PREP_SOURCE_ROOT/release/source-lock.json"' in plan_code
           and "$PREP_TRUSTED_ROOT/scripts/ci/release-freeze.py" in read_plan_code,
           "plan includes candidate, changes, needed evidence and next")
    coverage_text = open(os.path.join(HERE, "release-prepare-coverage.sh"), encoding="utf-8").read()
    report("release preparation: old candidate without E08 helpers is data only under trusted tooling",
           str((overlay.get("with") or {}).get("path") or "") == ".e08-candidate-data"
           and str((overlay.get("with") or {}).get("ref") or "") == "${{ inputs.candidate_sha }}"
           and "$PREP_TRUSTED_ROOT/scripts/ci/" in pinned_code
           and "./scripts/ci/" not in pinned_code
           and 'tool_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"' in coverage_text
           and '"$tool_root/scripts/ci/check-pin-runs.py" --repo "$source_root"' in coverage_text
           and '"$tool_root/scripts/ci/release-artifacts.sh"' in coverage_text,
           "trusted dispatch tooling reads a separate old-candidate data checkout")
    report("release preparation: pinned coverage probe keeps evidence/report in trusted root",
           'trusted_root="$(pwd -P)"' in coverage_text
           and 'out_abs="$trusted_root/$out"' in coverage_text
           and 'evidence="$trusted_root/build/pin-evidence.json"' in coverage_text
           and 'report="$trusted_root/build/pin-runs.json"' in coverage_text
           and '--out "$evidence"' in coverage_text
           and '--evidence "$evidence" --json "$report"' in coverage_text
           and '--repo "$source_root" --at "$sha"' in coverage_text
           and "--out build/pin-evidence.json" not in coverage_text
           and "--evidence build/pin-evidence.json" not in coverage_text
           and "--json build/pin-runs.json" not in coverage_text,
           "check-pin-runs resolves relative evidence/json against --repo, so these must be trusted absolute paths")

    # And the writer side of outputs: every `steps.<id>.outputs` must name a declared id, which is
    # the check check_step_output_ids performs for the four workflows it knows by name.
    declared_ids = set(re.findall(r"^\s+id:\s*([A-Za-z0-9_-]+)\s*$", text, re.M))
    referenced = set(re.findall(r"steps\.([A-Za-z0-9_-]+)\.outputs\.", text))
    report("release preparation: every steps.<id>.outputs reference names a declared id",
           not (referenced - declared_ids),
           "unknown=%s declared=%s" % (sorted(referenced - declared_ids), sorted(declared_ids)))


# ------------------------------------------------------------------------------------------------
# Apple: the single-macOS-runner acceptance mode
# ------------------------------------------------------------------------------------------------
# The failure this guards is an ORCHESTRATION one, not a build one. A macOS-only acceptance used to
# request two macOS runners - one for the framework, one for the app - and this account could not
# get the second one, which is why the candidate sat unproven for hours. The fix moves the framework
# build into the single macOS job, and the trap in that fix is GitHub's `needs` semantics: a job
# whose dependency was SKIPPED is skipped too, silently, so the mode would look wired and never run.

# Which runner a job lands on stopped being a literal once the Apple producers started preferring
# this account's own Mac. The substitution is one shape - the JSON label list a selection job
# publishes - and the checker reads it rather than restating it, because the alternative is a
# classification that silently stops matching when the wiring changes.
_MACOS_SELECTOR = re.compile(
    r"^\$\{\{\s*fromJSON\(needs\.([A-Za-z0-9_-]+)\.outputs\.([A-Za-z0-9_-]+)\)\s*\}\}$")


def _apple_runner_script():
    if not os.path.isfile(APPLE_RUNNER):
        return ""
    with open(APPLE_RUNNER, encoding="utf-8") as handle:
        return handle.read()


def _macos_runner(spec, jobs, chooser):
    """True when a job's `runs-on` lands on a macOS image.

    Two accepted forms. The literal `macos-*` label is the original one, and the jobs that keep it
    are still hosted jobs. The second resolves the runner from a selection job, and is accepted
    only when that job runs on ubuntu, declares the output being read, runs the chooser script,
    and the chooser names a hosted macOS image as its fallback. Without those conditions the
    expression could resolve to anything and this check would be certifying a label it cannot read.
    """
    text = str(spec or "").strip()
    if text.startswith("macos"):
        return True
    match = _MACOS_SELECTOR.match(text)
    if not match:
        return False
    selector = jobs.get(match.group(1)) or {}
    if str(selector.get("runs-on", "")) != "ubuntu-latest":
        return False
    if match.group(2) not in (selector.get("outputs") or {}):
        return False
    steps = "\n".join(str(step.get("run") or "") for step in selector.get("steps") or [])
    if "apple-runner.sh" not in steps:
        return False
    return "macos-latest" in chooser and "macos-26" in chooser


def _apple_plan(workflow):
    """Evaluate which jobs run, and on how many macOS runners, for each input combination.

    A deliberately small evaluator for the subset of expressions this file uses - `inputs.*`,
    `needs.<job>.result`, `!cancelled()`, `&&`, `||`, `==`, parentheses - so the answer is derived
    from the YAML rather than restated in prose. A skipped job's dependents are evaluated with
    result 'skipped', which is exactly the trap this check exists for.
    """
    jobs = workflow.get("jobs") or {}
    chooser = _apple_runner_script()
    order = []
    pending = list(jobs)

    def ready(name):
        needs = jobs[name].get("needs") or []
        if isinstance(needs, str):
            needs = [needs]
        return all(dependency in order for dependency in needs)

    while pending:
        progressed = False
        for name in list(pending):
            if ready(name):
                order.append(name)
                pending.remove(name)
                progressed = True
        if not progressed:
            return None  # a cycle, or a needs on an unknown job

    def evaluate(expression, inputs, results):
        text = str(expression).strip()
        if text.startswith("${{") and text.endswith("}}"):
            text = text[3:-2].strip()
        if not text or text == "always()":
            return True
        text = text.replace("!cancelled()", "True").replace("cancelled()", "False")
        text = text.replace("&&", " and ").replace("||", " or ")
        text = text.replace("!=", " <> ").replace("==", " == ")
        text = text.replace("!", " not ").replace(" <> ", " != ")
        for name in ("build_ios", "build_macos", "build_selfsign"):
            text = text.replace("inputs.%s" % name, "inputs[%r]" % name)
        for job in jobs:
            text = text.replace("needs.%s.result" % job, "results[%r]" % job)
        if any(token in text for token in ("${{", "inputs.", "needs.", "steps.", "github.")):
            raise ValueError("unsupported expression: %s" % expression)
        return bool(eval(text, {"__builtins__": {}}, {"inputs": inputs, "results": results}))

    plans = {}
    for label, inputs in (
            ("dual", {"build_ios": True, "build_macos": True}),
            ("macos-only", {"build_ios": False, "build_macos": True}),
            ("ios-only", {"build_ios": True, "build_macos": False}),
            ("neither", {"build_ios": False, "build_macos": False})):
        results = {}
        planned = []
        mac_jobs = []
        for name in order:
            job = jobs[name]
            if evaluate(job.get("if", "always()"), dict(inputs, build_selfsign=True), results):
                results[name] = "success"
                planned.append(name)
                if _macos_runner(job.get("runs-on"), jobs, chooser):
                    mac_jobs.append(name)
            else:
                results[name] = "skipped"
        plans[label] = {"planned": planned, "macos_jobs": mac_jobs}
    return plans


def check_apple_single_runner_mode():
    if not os.path.isfile(APPLE):
        report("apple single-runner: client-apple.yml exists", False, APPLE)
        return
    text, workflow, on = load(APPLE)
    jobs = workflow.get("jobs") or {}
    inputs = inputs_of(on)

    report("apple single-runner: apple_client_sha is a dispatch input",
           "apple_client_sha" in inputs
           and (inputs["apple_client_sha"].get("type") or "string") == "string",
           "inputs=%s" % sorted(inputs))

    resolve_body = "\n".join(step.get("run") or "" for step in jobs["resolve-apple-source"]["steps"])
    report("apple single-runner: the resolve job routes the override through the tested resolver",
           "apple-client-input.sh resolve" in resolve_body
           and "APPLE_CLIENT_EFFECTIVE_SHA" in resolve_body,
           "the input's precedence and its refusals live in one script, not in shell order")

    libbox_condition = str(jobs.get("libbox", {}).get("if", ""))
    report("apple single-runner: libbox runs only for iOS",
           libbox_condition.strip() == "${{ inputs.build_ios }}",
           "if=%s" % libbox_condition)

    macos = jobs.get("macos") or {}
    macos_condition = str(macos.get("if", ""))
    report("apple single-runner: the macOS job accepts a SKIPPED libbox",
           "!cancelled()" in macos_condition and "needs.libbox.result == 'skipped'" in macos_condition,
           "if=%s" % macos_condition)
    report("apple single-runner: the macOS job still fails closed when libbox fails",
           "needs.libbox.result == 'success'" in macos_condition,
           "if=%s" % macos_condition)

    steps = macos.get("steps") or []
    build_steps = [step for step in steps if step.get("uses") == "./.github/actions/apple-libbox-build"]
    download_steps = [step for step in steps
                      if str(step.get("uses", "")).startswith("actions/download-artifact")]
    report("apple single-runner: the macOS job builds the framework itself in that mode",
           len(build_steps) == 1
           and "needs.libbox.result == 'skipped'" in str(build_steps[0].get("if", "")),
           "%d in-job build step(s)" % len(build_steps))
    report("apple single-runner: the dual-platform download is the other branch of the same choice",
           len(download_steps) == 1
           and "needs.libbox.result == 'success'" in str(download_steps[0].get("if", "")),
           "%d download step(s)" % len(download_steps))

    install = [step for step in steps if step.get("name") == "validate and install the Libbox artifact"]
    report("apple single-runner: both modes converge on one validate-and-install step",
           len(install) == 1 and not install[0].get("if"),
           "the step after the choice must not know which mode it is in")

    libbox_steps = jobs.get("libbox", {}).get("steps") or []
    libbox_uses_action = [step for step in libbox_steps
                          if step.get("uses") == "./.github/actions/apple-libbox-build"]
    report("apple single-runner: one implementation of the framework build, used twice",
           len(libbox_uses_action) == 1 and len(build_steps) == 1,
           "libbox job=%d, macOS in-job=%d, and both are the same action"
           % (len(libbox_uses_action), len(build_steps)))

    action_path = os.path.join(REPO, ".github", "actions", "apple-libbox-build", "action.yml")
    report("apple single-runner: the shared action exists and is a composite",
           os.path.isfile(action_path)
           and str((load(action_path)[1] or {}).get("runs", {}).get("using")) == "composite",
           action_path)

    # Only the two steps that decide which framework this job builds are in scope: a `|| true`
    # elsewhere (there is one, on `xcode-select`, where a missing newest Xcode is not fatal) is
    # not this check's business.
    masking = []
    for step in build_steps + download_steps + install:
        body = "\n".join(str(step.get(key) or "") for key in ("run", "with", "if"))
        for pattern in ("continue-on-error", "|| true", "if: always()"):
            if pattern in body:
                masking.append("%s: %s" % (step.get("name", "<unnamed>"), pattern))
    report("apple single-runner: no framework step can mask a failure",
           not masking, "found: %s" % (", ".join(masking) or "none"))

    plans = _apple_plan(workflow)
    if plans is None:
        report("apple single-runner: the job graph is acyclic", False, "needs cycle")
        return
    detail = "; ".join("%s -> %d macOS job(s) %s"
                       % (label, len(plan["macos_jobs"]), plan["macos_jobs"])
                       for label, plan in plans.items())
    report("apple single-runner: macOS-only needs exactly ONE macOS runner",
           len(plans["macos-only"]["macos_jobs"]) == 1
           and plans["macos-only"]["macos_jobs"] == ["macos"],
           detail)
    report("apple single-runner: dual-platform keeps its single shared framework build",
           plans["dual"]["macos_jobs"] == ["libbox", "ios", "macos", "ios-selfsign"],
           detail)
    report("apple single-runner: iOS-only never runs the macOS job",
           plans["ios-only"]["macos_jobs"] == ["libbox", "ios", "ios-selfsign"],
           detail)
    report("apple single-runner: with neither product selected nothing runs on a macOS runner",
           plans["neither"]["macos_jobs"] == [],
           detail)
    report("apple single-runner: the macOS job's timeout is bounded",
           (macos.get("timeout-minutes") or 0) > 0 and macos.get("timeout-minutes") <= 120,
           "timeout-minutes=%s" % macos.get("timeout-minutes"))


def check_apple_runner_selection():
    """The Apple producers prefer this account's own Mac and still work without it.

    The failure this guards is the queue that started it: `macos-latest` was assigned no runner
    for hours ("The job was not acquired by Runner of type hosted"), and a job whose labels match
    no idle runner WAITS instead of falling back. A selection job makes the choice explicit, and
    there are three ways it rots without any build failing:

      * the hosted fallback disappears - the selector always returns the self-hosted labels, so
        every Apple build waits for a Mac that may be asleep. That is the original bug with an
        extra job in front of it;
      * the token never arrives - a called workflow receives no secret it was not handed, so one
        missing `secrets: inherit` pins every release build to the fallback while the selector
        still looks wired. The run log would show a warning nobody reads;
      * the build jobs read the token - the credential belongs to the job that makes the choice,
        not to the jobs that check out and execute arbitrary source.

    The chooser's own branches are asserted from its text rather than re-implemented here; the
    three answers it can give (self-hosted, hosted, hosted-because-unreadable) are the contract.
    """
    script = _apple_runner_script()
    report("apple runner: the chooser script exists", bool(script), APPLE_RUNNER)
    if not script:
        return

    report("apple runner: the hosted fallback still names the images the jobs used",
           "macos-latest" in script and "macos-26" in script)
    report("apple runner: the self-hosted pool is addressed by label, not by an image name",
           "self-hosted" in script and "APPLE_RUNNER_LABEL" in script and "${pool}" in script,
           "the label list is built from the pool variable, so no image name can leak into it")
    report("apple runner: every uncertainty falls back to the hosted image",
           "APPLE_RUNNER_TOKEN is not set" in script
           and "could not be read" in script
           and script.count("hosted_reason") >= 4)
    # The fail-safe direction is the whole point: a selector that can fail CLOSED turns one expired
    # token into an Apple pipeline that never builds, and it fails as a queue, not as an error.
    report("apple runner: an unset token is not an error",
           re.search(r'if \[ -z "\$\{GH_TOKEN:-\}" \]; then\n  hosted_reason', script) is not None)

    for label, path in (("apple", APPLE),
                        ("macos core", os.path.join(WF, "client-macos.yml")),
                        ("apple tls", os.path.join(WF, "apple-tls-verify.yml"))):
        if not os.path.isfile(path):
            report("%s: the workflow exists" % label, False, path)
            continue
        text, workflow, on = load(path)
        jobs = workflow.get("jobs") or {}
        selector = jobs.get("select-runner") or {}
        steps = selector.get("steps") or []
        body = "\n".join(str(step.get("run") or "") for step in steps)
        env = "\n".join(str(step.get("env") or "") for step in steps)
        report("%s: select-runner runs off the macOS fleet" % label,
               str(selector.get("runs-on", "")) == "ubuntu-latest",
               "runs-on=%s" % selector.get("runs-on"))
        report("%s: select-runner runs the one chooser implementation" % label,
               "apple-runner.sh" in body)
        report("%s: select-runner receives the token and nothing else reads it" % label,
               "APPLE_RUNNER_TOKEN" in env and text.count("secrets.APPLE_RUNNER_TOKEN") == 1,
               "references=%d" % text.count("secrets.APPLE_RUNNER_TOKEN"))
        # A caller passing a secret by NAME is refused at startup when the called workflow does not
        # declare it - the run does not fail, it never starts, and the failure names no job. That
        # happened to this wiring once already. The declaration is part of the contract.
        declares = {"APPLE_RUNNER_TOKEN"}
        if label == "macos core":
            declares |= {"NAIVE_BENCH_USER", "NAIVE_BENCH_PASS"}
        declared = ((on.get("workflow_call") or {}).get("secrets") or {})
        report("%s: the called workflow declares every secret its caller names" % label,
               declares <= set(declared), "declared=%s" % sorted(declared))
        report("%s: no job names a hosted macOS image directly" % label,
               not [name for name, job in jobs.items()
                    if str(job.get("runs-on", "")).startswith("macos")],
               ", ".join(name for name, job in jobs.items()
                         if str(job.get("runs-on", "")).startswith("macos")) or "none")
        report("%s: every macOS job resolves its runner through the selector" % label,
               all(_macos_runner(job.get("runs-on"), jobs, script)
                   for job in jobs.values()
                   if str(job.get("runs-on", "")).strip() != "ubuntu-latest"),
               ", ".join("%s -> %s" % (name, job.get("runs-on"))
                         for name, job in jobs.items()
                         if str(job.get("runs-on", "")).strip() != "ubuntu-latest"))

    # The callers have to hand the secret over, or the selector is decorative in exactly the
    # pipeline that matters (a release) while working in the one that does not (a dispatch).
    for label, path, names in (
            ("kernel release", os.path.join(WF, "kernel-release.yml"), ("macos", "apple")),
            ("specialist verification", os.path.join(WF, "specialist-verification.yml"), ("apple-tls",))):
        if not os.path.isfile(path):
            report("%s: the workflow exists" % label, False, path)
            continue
        with open(path, encoding="utf-8") as handle:
            jobs = (yaml.safe_load(handle) or {}).get("jobs") or {}
        for name in names:
            job = jobs.get(name) or {}
            mapping = job.get("secrets")
            passed = mapping.get("APPLE_RUNNER_TOKEN") if isinstance(mapping, dict) else None
            report("%s: %s hands the runner token to the called workflow" % (label, name),
                   passed == "${{ secrets.APPLE_RUNNER_TOKEN }}",
                   "secrets=%s" % (mapping,))
            # `inherit` reads as "give the callee what the caller has", and what the caller has is
            # every secret in the repository - handed to a workflow that checks out submodules and
            # runs third-party actions. The explicit list is the whole point of the narrower form.
            report("%s: %s passes an explicit secret list, not `inherit`" % (label, name),
                   mapping != "inherit",
                   "secrets=%s" % (mapping,))
            if name == "macos":
                # client-macos.yml reads these in its deep checks; narrowing the mapping without
                # carrying them would fail a release build rather than a test.
                report("kernel release: macos keeps the bench credentials it used to inherit",
                       isinstance(mapping, dict)
                       and {"NAIVE_BENCH_USER", "NAIVE_BENCH_PASS"} <= set(mapping),
                       "secrets=%s" % (mapping,))


def check_apple_go_cache():
    """The Apple producers keep no Actions cache of the Go module tree.

    This is a cost contract, not a correctness one, and it exists because the cost was invisible:
    the pipeline looked busy rather than slow.

      * the macOS archive alone is 4.6 GB, and the repository's five entries sat at 9.97 GB
        against GitHub's 10 GB limit - so every upload evicted some other workflow's cache;
      * on this account's own Mac the POST-JOB upload took 7m48s of an 11m29s job, while the
        build that was supposedly being accelerated took 2m30s;
      * that Mac keeps ~/go/pkg/mod warm between runs, so the archive saved nothing there and
        was paid for twice - once uploading it, once evicting someone else.

    A hosted fallback pays a cold module download instead. That path is the exception, and it is
    still cheaper than paying the upload on every Mac job. The check is text-only: it does not
    measure size, it forbids the declaration whose size was measured.
    """
    for label, path in (("apple", APPLE),
                        ("macos core", os.path.join(WF, "client-macos.yml")),
                        ("apple tls", os.path.join(WF, "apple-tls-verify.yml"))):
        if not os.path.isfile(path):
            report("%s: the workflow exists for the cache check" % label, False, path)
            continue
        text, workflow, on = load(path)
        steps = [step for job in (workflow.get("jobs") or {}).values()
                 for step in (job.get("steps") or [])
                 if str(step.get("uses", "")).startswith("actions/setup-go")]
        values = [(step.get("with") or {}).get("cache") for step in steps]
        report("%s: every setup-go step disables the Go cache" % label,
               bool(steps) and all(str(value).lower() == "false" for value in values),
               "%d step(s), cache=%s" % (len(steps), values))
        # `cache-dependency-path` is inert once the cache is off, and leaving it behind is how a
        # reader concludes the key still matters and turns the cache back on to "fix" it.
        stale = [(step.get("with") or {}) for step in steps
                 if "cache-dependency-path" in (step.get("with") or {})]
        report("%s: no cache key configuration is left behind" % label,
               not stale, str(stale))


def check_kernel_release_graph():
    with open(os.path.join(WF, "kernel-release.yml"), encoding="utf-8") as handle:
        workflow = yaml.safe_load(handle)
    jobs = workflow["jobs"]
    producers = {"linux", "macos", "windows", "desktop", "android", "apple", "sfa"}
    checks = {"verify", "contract"}
    report("kernel release: producers and checks start from the same frozen candidate",
           all(jobs.get(name, {}).get("needs") == "freeze" for name in producers | checks),
           ", ".join(sorted(producers | checks)))
    report("kernel release: staging waits for every producer and check",
           set(jobs["stage"]["needs"]) == producers | checks | {"freeze"},
           str(jobs["stage"]["needs"]))
    report("kernel release: only promotion can write after staging",
           set(jobs["publish"]["needs"]) == {"freeze", "stage"}
           and jobs["publish"].get("if") == "${{ !cancelled() && needs.freeze.result == 'success' && needs.stage.result == 'success' && github.event.inputs.dry_run == 'false' && github.event.inputs.rehearse_producer_plan_failure == 'false' }}"
           and workflow["permissions"]["contents"] == "read"
           and all(job.get("permissions", {}).get("contents") != "write"
                   for name, job in jobs.items() if name != "publish"),
           str(jobs["publish"]["needs"]))
    report("kernel release: desktop builds in candidate mode before tagging",
           jobs["desktop"]["with"].get("candidate") is True,
           str(jobs["desktop"]["with"]))

    # SFA is a producer, but it is called rather than defined here: the same contract must also
    # be dispatchable by tagged recovery. The caller passes the signing secrets by NAME, never
    # `inherit`, and the two release-contract flags are read by both stage and publish.
    sfa = jobs.get("sfa") or {}
    report("kernel release: SFA is the reusable APK workflow",
           sfa.get("uses") == "./.github/workflows/sfa-apk-release.yml",
           str(sfa.get("uses")))
    report("kernel release: SFA starts from the frozen candidate",
           sfa.get("needs") == "freeze", str(sfa.get("needs")))
    secrets = sfa.get("secrets")
    expected_secrets = {
        "SFA_RELEASE_KEYSTORE_BASE64",
        "SFA_RELEASE_LOCAL_PROPERTIES",
        "SFA_RELEASE_CERT_SHA256",
    }
    report("kernel release: SFA receives the owner signing material by explicit name",
           isinstance(secrets, dict) and expected_secrets <= set(secrets) and secrets != "inherit",
           str(secrets))
    report("kernel release: SFA can check the configured variable against the original secret",
           isinstance(secrets, dict)
           and secrets.get("SFA_RELEASE_CERT_SHA256") == "${{ secrets.SFA_RELEASE_CERT_SHA256 }}",
           str(secrets.get("SFA_RELEASE_CERT_SHA256") if isinstance(secrets, dict) else None))
    report("kernel release: stage and publish agree on the SFA contract flag",
           str((jobs["stage"].get("env") or {}).get("RELEASE_SFA_APK")) == "true"
           and str((jobs["publish"].get("env") or {}).get("RELEASE_SFA_APK")) == "true",
           "stage=%r publish=%r" % (
               (jobs["stage"].get("env") or {}).get("RELEASE_SFA_APK"),
               (jobs["publish"].get("env") or {}).get("RELEASE_SFA_APK")))


def check_sfa_release_workflow():
    """The SFA APK producer: read-only, signed, provenance-bound, and without a debug fallback."""
    if not os.path.isfile(SFA):
        report("SFA APK workflow exists", False, SFA)
        return
    text, workflow, on = load(SFA)
    perms = workflow.get("permissions") or {}
    report("SFA APK: read-only", perms.get("contents") == "read", str(perms))
    report("SFA APK: only actions: read is added", perms.get("actions") == "read", str(perms))
    report("SFA APK: no write permission anywhere",
           "contents: write" not in text and "actions: write" not in text)
    report("SFA APK: callable by the kernel release and dispatchable for tagged recovery",
           "workflow_call" in on and "workflow_dispatch" in on, str(list(on)))
    declared = ((on.get("workflow_call") or {}).get("secrets") or {})
    report("SFA APK: declares every signing secret it requires",
           {"SFA_RELEASE_KEYSTORE_BASE64", "SFA_RELEASE_LOCAL_PROPERTIES",
            "SFA_RELEASE_CERT_SHA256"} <= set(declared), str(sorted(declared)))

    jobs = workflow.get("jobs") or {}
    job = jobs.get("sfa-apk") or {}
    steps = job.get("steps") or []
    body = "\n".join(str(step.get("run") or "") for step in steps)
    report("SFA APK: bounded job", isinstance(job.get("timeout-minutes"), int),
           str(job.get("timeout-minutes")))
    report("SFA APK: checks out the locked client submodule",
           "git submodule update --init --depth 1 clients/android" in body
           and "git rev-parse HEAD:clients/android" in body)
    report("SFA APK: verifies the binding and both frozen producers",
           "android-libbox-binding.py verify" in body
           and "--abi arm64" in body and "--abi x86_64" in body
           and "android_libbox_binding_abi.py" in body)
    report("SFA APK: builds the signed release variant, never assembleDebug",
           ":app:verifyLibboxProvenance :app:assembleOtherRelease" in body
           and "assembleDebug" not in body)
    report("SFA APK: shares one verifier with the release gate",
           "verify-sfa-apks.py build" in body)
    report("SFA APK: refuses to start without the signing material",
           "SFA_RELEASE_KEYSTORE_BASE64" in body
           and "SFA_RELEASE_LOCAL_PROPERTIES" in body
           and "SFA_RELEASE_CERT_SHA256" in body)
    report("SFA APK: deletes the tracked keystore before decoding the secret",
           'rm -f "$keystore"' in body and 'keystore="clients/android/app/release.keystore"' in body)
    cleanup = [step for step in steps
               if str(step.get("name", "")).startswith("Remove the temporary signing material")]
    report("SFA APK: removes the temporary signing material in an always() step",
           len(cleanup) == 1 and str(cleanup[0].get("if")) == "always()"
           and "clients/android/app/release.keystore" in str(cleanup[0].get("run", "")))
    uploads = [step for step in steps
               if str(step.get("uses", "")).startswith("actions/upload-artifact")]
    report("SFA APK: uploads exactly the SFA payload artifact name the contract downloads",
           len(uploads) == 1
           and str((uploads[0].get("with") or {}).get("name"))
           == "jiejiebox-sfa-apks-${{ github.sha }}"
           and str((uploads[0].get("with") or {}).get("if-no-files-found")) == "error",
           str([(step.get("with") or {}).get("name") for step in uploads]))

    release_text = open(RELEASE, encoding="utf-8").read()
    report("release.yml: decides the SFA contract from the tagged tree, not the current branch",
           "git cat-file -e \"HEAD:.github/workflows/sfa-apk-release.yml\"" in release_text)
    report("release.yml: historical tags keep the old asset set",
           "RELEASE_SFA_APK=false" in release_text)
    report("release.yml: tagged recovery re-checks the APK signature with build-tools",
           "SFA_REQUIRE_APKSIGNER=true" in release_text
           and "android-actions/setup-android" in release_text)


def check_apple_libbox_single_implementation():
    """The framework build exists once, and the suite that polices it agrees.

    This is here because of a real failure: `scripts/ci/test-apple-beta-publish.sh` counted the
    inline `build-apple-libbox.sh both` in the workflow, the build moved into a composite action,
    and the suite then failed every client-apple run. Verify did not run that suite, so `testing`
    carried a red Apple workflow that only a release candidate noticed.
    """
    workflow_path = APPLE
    action_path = os.path.join(REPO, ".github", "actions", "apple-libbox-build", "action.yml")
    suite_path = os.path.join(REPO, "scripts", "ci", "test-apple-beta-publish.sh")

    workflow = io.open(workflow_path, encoding="utf-8").read()
    action = io.open(action_path, encoding="utf-8").read() if os.path.isfile(action_path) else ""
    suite = io.open(suite_path, encoding="utf-8").read() if os.path.isfile(suite_path) else ""

    inline = workflow.count("build-apple-libbox.sh both")
    in_action = action.count("build-apple-libbox.sh both")
    calls = workflow.count("uses: ./.github/actions/apple-libbox-build")

    report("apple build: the workflow compiles Libbox nowhere inline", inline == 0,
           "%d inline invocation(s)" % inline)
    report("apple build: the shared action compiles it exactly once", in_action == 1,
           "%d invocation(s) in .github/actions/apple-libbox-build/action.yml" % in_action)
    report("apple build: the workflow reaches the action from both modes", calls == 2,
           "%d action call(s); iOS through libbox, macOS when libbox was skipped" % calls)

    # The same move took the pack with it, and left the same kind of assertion behind. Both halves
    # are policed together so a future move has one rule to satisfy, not two to discover.
    workflow_packs = workflow.count("apple-libbox-artifact.sh pack")
    action_packs = action.count("apple-libbox-artifact.sh pack")
    report("apple build: the artifact is packed by the action, not the workflow",
           workflow_packs == 0 and action_packs == 1,
           "workflow inline=%d action=%d (want 0 and 1)" % (workflow_packs, action_packs))
    # The suite may READ the workflow (to prove it compiles nothing inline), but its verdict must
    # require the action to hold the single implementation. The old form asserted inline == 1,
    # which is what broke when the build moved.
    # The suite may READ the workflow (to prove it compiles nothing inline), but it must be shaped
    # around the shared action: the action path, the action's own count, and the two call sites.
    # The old form had none of them - it counted the workflow and required exactly one inline build.
    report("apple build: the suite's verdict requires the action to own the build",
           "APPLE_LIBBOX_ACTION" in suite
           and "action_builds" in suite
           and "action_calls" in suite,
           "test-apple-beta-publish.sh must count the action and both call sites")


def check_q42_completion_gate():
    """Q42: Verify preflights a new pin set; actual release exits consume strict run evidence."""
    print("== Q42 completion gate: preflight vs strict final ==")
    _text, verify_document, _on = load(SOURCE_VERIFY)
    verify_steps = [step for job in (verify_document.get("jobs") or {}).values()
                    for step in (job.get("steps") or [])]
    preflight = [step for step in verify_steps
                 if "check-pin-runs.py" in (step.get("run") or "")]
    report("Q42 Verify: exactly one pin-run gate step", len(preflight) == 1, "%d found" % len(preflight))
    if preflight:
        body = preflight[0].get("run") or ""
        report("Q42 Verify: the push gate is explicit preflight, not strict final",
               "--preflight" in body and "--evidence" not in body,
               "the first Verify pass must be allowed to run while evidence is pending")
        report("Q42 Verify: preflight binds the repository identity",
               '--repository "$GITHUB_REPOSITORY"' in body, body.strip()[:160])

    entries = (
        ("tagged recovery", RELEASE),
        ("release preparation", PREPARE),
        ("kernel release", os.path.join(WF, "kernel-release.yml")),
        ("release approval", os.path.join(WF, "release-approval.yml")),
    )
    for label, path in entries:
        _text, workflow, _on = load(path)
        steps = [step for job in (workflow.get("jobs") or {}).values()
                 for step in (job.get("steps") or [])]
        collect = [step for step in steps
                   if "release-artifacts.sh pin-evidence" in (step.get("run") or "")]
        gates = [step for step in steps
                 if "check-pin-runs.py" in (step.get("run") or "")
                 and "--evidence" in (step.get("run") or "")]
        report("Q42 %s: collects real Verify run evidence" % label, len(collect) == 1,
               "%d pin-evidence step(s)" % len(collect))
        report("Q42 %s: has exactly one strict evidence gate" % label, len(gates) == 1,
               "%d evidence gate(s)" % len(gates))
        if gates:
            body = gates[0].get("run") or ""
            report("Q42 %s: strict final gate uses --at and --evidence, never --preflight"
                   % label,
                   "--at" in body and "--evidence" in body and "--preflight" not in body,
                   body.strip()[:180])
        if collect:
            env = collect[0].get("env") or {}
            report("Q42 %s: pin-evidence authenticates gh" % label,
                   any(str(key).upper() in ("GH_TOKEN", "GITHUB_TOKEN") for key in env),
                   "env=%s" % sorted(env))

    # Release preparation and approval must gate BEFORE their irreversible boundary.
    _text, prepare_document, _on = load(PREPARE)
    prepare_steps = (prepare_document.get("jobs") or {}).get("prepare", {}).get("steps") or []
    prepare_pin = next((index for index, step in enumerate(prepare_steps)
                        if "release-artifacts.sh pin-evidence" in (step.get("run") or "")), -1)
    prepare_tag = next((index for index, step in enumerate(prepare_steps)
                        if step.get("name") == "create the immutable release tag at the frozen candidate"),
                       -1)
    report("Q42 release preparation: strict pin gate runs before the tag is created",
           0 <= prepare_pin < prepare_tag, "pin=%d tag=%d" % (prepare_pin, prepare_tag))
    prepare_obs = next((index for index, step in enumerate(prepare_steps)
                        if "--update-observations" in (step.get("run") or "")), -1)
    prepare_change = next((index for index, step in enumerate(prepare_steps)
                           if step.get("id") == "change"), -1)
    report("Q42 release preparation: moved pins refresh observed_tips before change detection/"
           "commit",
           0 <= prepare_obs < prepare_change,
           "observation update=%d change=%d" % (prepare_obs, prepare_change))
    prepare_commit = next((step for step in prepare_steps if step.get("id") == "push"), {})
    report("Q42 release preparation: the refreshed pin-runs record is committed with the pin move",
           "release/pin-runs.json" in (prepare_commit.get("run") or ""),
           "git add list must include release/pin-runs.json")

    _text, approval_document, _on = load(os.path.join(WF, "release-approval.yml"))
    approval_steps = [step for job in (approval_document.get("jobs") or {}).values()
                      for step in (job.get("steps") or [])]
    approval_pin = next((index for index, step in enumerate(approval_steps)
                         if "release-artifacts.sh pin-evidence" in (step.get("run") or "")), -1)
    approval_write = next((index for index, step in enumerate(approval_steps)
                           if step.get("name") == "write the approval record"), -1)
    report("Q42 release approval: strict pin gate runs before the approval record is written",
           0 <= approval_pin < approval_write,
           "pin=%d write=%d" % (approval_pin, approval_write))

    _text, kernel_document, _on = load(os.path.join(WF, "kernel-release.yml"))
    kernel_jobs = kernel_document.get("jobs") or {}
    freeze_steps = kernel_jobs.get("freeze", {}).get("steps") or []
    stage_steps = kernel_jobs.get("stage", {}).get("steps") or []
    freeze_pin = next((step for step in freeze_steps
                       if "check-pin-runs.py" in (step.get("run") or "")
                       and "--evidence" in (step.get("run") or "")), None)
    stage_pin = next((index for index, step in enumerate(stage_steps)
                      if "check-pin-runs.py" in (step.get("run") or "")
                      and "--evidence" in (step.get("run") or "")), -1)
    stage_package = next((index for index, step in enumerate(stage_steps)
                          if step.get("name") == "Verify and package the complete candidate"), -1)
    report("Q42 kernel release: strict pin coverage still gates final acceptance, after recovery",
           0 <= stage_pin < stage_package and freeze_pin is None,
           "freeze_gate=%r stage_pin=%d stage_package=%d" % (freeze_pin, stage_pin, stage_package))

    _text, release_document, _on = load(RELEASE)
    release_jobs = release_document.get("jobs") or {}
    release_steps = [step for job in release_jobs.values() for step in (job.get("steps") or [])]
    release_pin = next((index for index, step in enumerate(release_steps)
                        if "release-artifacts.sh pin-evidence" in (step.get("run") or "")), -1)
    release_write = next((index for index, step in enumerate(release_steps)
                          if "publish-kernel-candidate.sh" in (step.get("run") or "")), -1)
    report("Q42 tagged recovery: strict pin gate runs before the shared publisher (first Release write)",
            0 <= release_pin < release_write, "pin=%d write=%d" % (release_pin, release_write))
    report("Q42 tagged recovery: the new gate is workflow-pinned so historical tags stay recoverable",
           "gate-tooling/scripts/ci/release-artifacts.sh pin-evidence" in
           (release_steps[release_pin].get("run") or "")
           if release_pin >= 0 else False,
           "old immutable tag tooling predates pin-evidence")
    gate_checkout = [step for step in release_steps
                     if step.get("uses", "").startswith("actions/checkout")
                     and (step.get("with") or {}).get("path") == "gate-tooling"]
    report("Q42 tagged recovery: gate-tooling checkout is pinned to github.workflow_sha",
           len(gate_checkout) == 1
           and "github.workflow_sha" in str((gate_checkout[0].get("with") or {}).get("ref", "")),
           "checkout=%s" % (gate_checkout[0].get("with") if gate_checkout else None))


def check_e09_live_evidence_and_reuse():
    """Guard the E09 live authority / evidence reuse contract.

    Offline release-approval.sh stays a pure record integrity check. The approval writer and every
    release authority instead consume the same immediate latest-attempt evidence-state. A skipped
    source job is allowed only behind a passed reuse flag; its consumers recheck live evidence.
    """
    print("== E09 live evidence, early approval, auditable reuse ==")
    approval_text, approval_doc, _ = load(os.path.join(WF, "release-approval.yml"))
    approval_steps = [step for job in (approval_doc.get("jobs") or {}).values()
                      for step in (job.get("steps") or [])]
    collect = next((step for step in approval_steps
                    if step.get("name") == "collect the latest-attempt gate evidence at this candidate"), {})
    collect_run = collect.get("run") or ""
    report("E09 approval: selects the immediate latest-attempt evidence, not success-first",
           "evidence-state" in collect_run
           and ".approval_evidence" in collect_run
           and all("--workflow %s" % wf in collect_run
                   for wf in ("verify.yml", "release-contract-verify.yml", "native-macos.yml"))
           and "gh run list" not in approval_text
           and 'select(.headSha' not in approval_text,
           "collect step uses evidence-state")

    reader = os.path.join(HERE, "release-approval.sh")
    reader_text = open(reader, encoding="utf-8").read()
    report("E09 approval: offline record reader keeps no network/evidence-state dependency",
           "gh api" not in reader_text and "git ls-remote" in reader_text
           and "evidence-state" not in reader_text,
           "static record integrity only")

    kernel_text, kernel, _ = load(os.path.join(WF, "kernel-release.yml"))
    jobs = kernel["jobs"]
    freeze = jobs["freeze"]
    outputs = freeze.get("outputs") or {}
    report("E09 kernel: freeze exposes audited per-gate reuse decisions",
           outputs.get("reuse_verify") == "${{ steps.authority.outputs.reuse_verify }}"
           and outputs.get("reuse_contract") == "${{ steps.authority.outputs.reuse_contract }}",
           str(outputs))
    authority = next((step for step in freeze.get("steps") or []
                      if step.get("id") == "authority"), {})
    authority_run = authority.get("run") or ""
    report("E09 kernel: approval is checked in freeze before independent gates/producers",
           "release-approval.sh check" in authority_run
           and "--workflow kernel-release.yml" in authority_run
           and "evidence-state" in authority_run
           and "--allow-not-ready" in authority_run
           and "reuse_verify=true" in authority_run and "reuse_contract=true" in authority_run
           and "reuse_verify=false" in authority_run and "reuse_contract=false" in authority_run
           and '--recovery-run "$GITHUB_RUN_ID" --recovery-attempt "$GITHUB_RUN_ATTEMPT"' in authority_run
           and 'native_decision" != passed' in authority_run,
           "authority step id=%r" % authority.get("id"))
    report("E09 kernel: dry runs neither require approval nor claim reusable evidence",
           'if [ "$DRY_RUN" = "true" ]' in authority_run
           and 'reuse: {verify: false, contract: false}' in authority_run,
           "dry-run branch")
    report("E09 kernel: Verify and contract can be skipped only on their passed reuse flag",
           jobs["verify"].get("if") == "${{ needs.freeze.outputs.reuse_verify != 'true' }}"
           and jobs["contract"].get("if") == "${{ needs.freeze.outputs.reuse_contract != 'true' }}"
           and jobs["verify"].get("uses") == "./.github/workflows/verify.yml"
           and jobs["contract"].get("uses") == "./.github/workflows/release-contract-verify.yml",
           "verify=%r contract=%r" % (jobs["verify"].get("if"), jobs["contract"].get("if")))
    stage_if = str(jobs["stage"].get("if") or "")
    report("E09 kernel: stage accepts skipped gates only with all producers successful",
           "needs.verify.result" in stage_if and "'skipped'" in stage_if
           and "needs.contract.result" in stage_if
           and all("needs.%s.result == 'success'" % name in stage_if
                   for name in ("freeze", "linux", "macos", "windows", "desktop", "android", "apple", "sfa")),
           stage_if.replace("\n", " ")[:160])
    stage_steps = jobs["stage"].get("steps") or []
    stage_names = [step.get("name") for step in stage_steps]
    stage_check = next((step for step in stage_steps
                        if step.get("name") == "Recheck approval and live exact-SHA evidence before staging"), {})
    stage_check_run = stage_check.get("run") or ""
    stage_e04 = next((step for step in stage_steps
                      if step.get("name") == "Enforce E04 strict pin coverage on the final evidence source"), {})
    stage_e04_run = stage_e04.get("run") or ""
    report("E09 kernel: E04 final gate accepts the real in-run recovery jobs, not a phantom run",
           '--recovery-run "$GITHUB_RUN_ID" --recovery-attempt "$GITHUB_RUN_ATTEMPT"' in stage_e04_run
           and "in-run-recovery" in stage_e04_run and "PIN_COVERAGE_JOBS" in stage_e04_run
           and "pin-evidence" in stage_e04_run and "check-pin-runs.py" in stage_e04_run
           and stage_names.index(stage_e04.get("name")) < stage_names.index(stage_check.get("name"))
           < stage_names.index("Verify and package the complete candidate"),
           "E04 final gate before approval recheck and packaging")
    report("E09 kernel: freeze no longer rejects a recoverable missing standalone Verify early",
           not any("check-pin-runs.py" in (step.get("run") or "")
                   and "--evidence" in (step.get("run") or "")
                   for step in freeze.get("steps") or []),
           "strict acceptance moved to the final source gate")
    report("E09 kernel: stage rechecks approval + strict live evidence before packaging",
           stage_check.get("if") == "${{ (inputs.dry_run == false || inputs.dry_run == 'false') && (inputs.rehearse_producer_plan_failure == false || inputs.rehearse_producer_plan_failure == 'false') }}"
           and "release-approval.sh check" in stage_check_run
           and "evidence-state" in stage_check_run and "--allow-not-ready" not in stage_check_run
           and '--recovery-run "$GITHUB_RUN_ID" --recovery-attempt "$GITHUB_RUN_ATTEMPT"' in stage_check_run
           and 0 <= stage_names.index(stage_check.get("name")) < stage_names.index("Verify and package the complete candidate"),
           "step order=%r" % stage_names[:3])
    publish_steps = jobs["publish"].get("steps") or []
    publish_names = [step.get("name") for step in publish_steps]
    approve = next((step for step in publish_steps
                    if step.get("name") == "Require an approved candidate before any release write"), {})
    approve_run = approve.get("run") or ""
    report("E09 kernel: publish rechecks live exact-SHA evidence after approval, before promoting",
           "release-approval.sh check" in approve_run and "evidence-state" in approve_run
           and "--allow-not-ready" not in approve_run
           and '--recovery-run "$GITHUB_RUN_ID" --recovery-attempt "$GITHUB_RUN_ATTEMPT"' in approve_run
           and approve_run.index("release-approval.sh check") < approve_run.index("evidence-state")
           and publish_names.index("Require an approved candidate before any release write")
           < publish_names.index("Promote the verified bundle to a stable Release"),
           "approval then live evidence then promote")
    artifact_paths = "\n".join(str((step.get("with") or {}).get("path") or "")
                               for step in freeze.get("steps") or []
                               if str(step.get("uses", "")).startswith("actions/upload-artifact"))
    report("E09 audit: reused run/attempt decisions are retained in the report artifact",
           "release-evidence-state.json" in artifact_paths
           and "release-reuse-decision.json" in artifact_paths,
           "state and decision paths")
    stage_artifacts = "\n".join(str((step.get("with") or {}).get("path") or "")
                                for step in stage_steps
                                if str(step.get("uses", "")).startswith("actions/upload-artifact"))
    report("E09 audit: final E04 recovery coverage records are retained as an artifact",
           "release-source-evidence.json" in stage_artifacts
           and "release-pin-coverage-decision.json" in stage_artifacts,
           "final source/recovery records")


def check_e11_testflight_authority_and_receipts():
    """Guard the E11 TestFlight write authority, live evidence and per-platform receipt contract."""
    print("== E11 TestFlight authorization, live evidence and per-platform receipts ==")
    text, doc, _ = load(os.path.join(WF, "apple-testflight.yml"))
    jobs = doc.get("jobs") or {}
    inputs = (doc.get(True) or doc.get("on"))["workflow_dispatch"]["inputs"]
    report("E11 TF: upload takes an explicit stable build number",
           "build_number" in inputs
           and "mode=upload requires an explicit numeric build_number" in text,
           "build_number input")
    report("E11 TF: workflow default and hosted/verify scopes stay read-only",
           (doc.get("permissions") or {}).get("actions") == "read"
           and (doc.get("permissions") or {}).get("contents") == "read",
           str(doc.get("permissions")))

    authorize = jobs.get("authorize") or {}
    asteps = authorize.get("steps") or []
    arun = "\n".join(str(step.get("run") or "") for step in asteps)
    report("E11 TF: hosted secret-free job verifies the source and authorizes before the Mac",
           authorize.get("runs-on") == "ubuntu-latest"
           and authorize.get("if") == "${{ inputs.mode != 'verify' }}"
           and "--verify-only" in arun
           and "apple-tf-gate.py verify-release" in arun
           and "apple-tf-gate.py authorize" in arun
           and "secrets." not in arun
           and "apple-tf-receipt.py fetch" in arun
           and (authorize.get("permissions") or {}).get("actions") == "read"
           and (authorize.get("permissions") or {}).get("contents") == "read",
           "authorize job runs on ubuntu-latest with no secrets")
    report("E11 TF: signing Mac needs the hosted authorization and no longer duplicates verify-only",
           jobs["testflight"].get("needs") == "authorize"
           and "needs.authorize.outputs.needs_signing == 'true'"
           in str(jobs["testflight"].get("if") or "")
           and "verify the frozen candidate before touching the signing environment"
           not in [step.get("name") for step in jobs["testflight"].get("steps") or []],
           str(jobs["testflight"].get("if")))
    tsteps = jobs["testflight"].get("steps") or []
    tnames = [step.get("name") for step in tsteps]
    recheck = "recheck the protected approval and live evidence before touching the signing environment"
    report("E11 TF: approval + live evidence are rechecked immediately before the keychain",
           recheck in tnames and "unlock the dedicated signing keychain" in tnames
           and tnames.index(recheck) < tnames.index("unlock the dedicated signing keychain")
           and "apple-tf-gate.py authorize" in
           str(next(step for step in tsteps if step.get("name") == recheck).get("run")),
           "recheck order")
    report("E11 TF: durable receipt prepare/finish live in the shared signing entry, not artifacts",
           "load the exact TestFlight upload receipt" not in tnames
           and "record the pre-upload intent in the receipt" not in tnames
           and "retain the pre-upload receipt intent" not in tnames
           and "sign, export and upload" in tnames
           and "finalize the per-platform TestFlight receipt and proof" in tnames
           and "retain the final TestFlight receipt and authorization proof" in tnames
           and tnames.index("sign, export and upload")
           < tnames.index("finalize the per-platform TestFlight receipt and proof"),
           "artifact is final proof only; durable intent/finish is inside publish-apple-beta.sh")
    sign = next(step for step in tsteps if step.get("name") == "sign, export and upload")
    senv = sign.get("env") or {}
    report("E11 TF: signing step receives the exact receipt, proof and store token",
           senv.get("APPLE_TF_RECEIPT") == "${{ runner.temp }}/apple-testflight-receipt.json"
           and senv.get("APPLE_TF_AUTH_DIR") == "${{ runner.temp }}/apple-tf-authorization"
           and senv.get("APPLE_TF_STORE_TOKEN") == "${{ github.token }}",
           str(sorted(k for k in senv if k.startswith("APPLE_TF_"))))
    report("E11 TF: only the signing job can write durable receipt refs",
           (jobs["testflight"].get("permissions") or {}).get("contents") == "write"
           and (jobs["testflight"].get("permissions") or {}).get("actions") == "read",
           str(jobs["testflight"].get("permissions")))
    report("E11 TF: no strict evidence read has an allow-not-ready escape",
           "--allow-not-ready" not in text,
           "strict evidence-state only")

    gate = open(os.path.join(HERE, "apple-tf-gate.py"), encoding="utf-8").read()
    authorize_source = gate[gate.index("def authorize("):gate.index("def main(")]
    report("E11 gate: protected approval covers apple-testflight.yml and the client plan per platform",
           "release-approval.sh" in gate and '"--workflow", WORKFLOW' in gate
           and 'WORKFLOW = "apple-testflight.yml"' in gate
           and "client_plan" in gate and "validate_approval_plan" in gate
           and "ios_testflight" in gate and "macos_testflight" in gate,
           "approval record + client_plan surface check")
    report("E11 gate: approval precedes strict latest-attempt evidence-state at the same commit",
           "evidence-state" in gate and "SOURCE_GATES" in gate
           and "validate_evidence_state" in gate
           and all(name in gate for name in ("verify.yml", "release-contract-verify.yml",
                                              "native-macos.yml"))
           and '"--allow-not-ready"' not in gate
           and authorize_source.index("_check_approval(")
           < authorize_source.index("_check_evidence("),
           "approval then evidence-state")
    report("E11 gate: candidate authorization requires the pinned producer to be the latest tuple",
           "candidate-evidence" in gate and "latest_at_kernel" in gate
           and "testflight-candidate-evidence" in gate,
           "latest producer run/attempt check")
    report("E11 gate: formal release source validation shares body + exact full asset contract",
           "verify-release" in gate and "body" in gate
           and "expected-asset-names" not in gate
           and "expected-assets" in gate
           and "validate_release_asset_contract" in gate
           and "isDraft" in gate and "isPrerelease" in gate,
           "shared public Release verifier")
    receipt = open(os.path.join(HERE, "apple-tf-receipt.py"), encoding="utf-8").read()
    report("E11 receipts: uploaded is distinct from ASC processing/processed/internal-testing",
           "upload-uncertain" in receipt and "internal-testing" in receipt
           and "processing" in receipt and "processed" in receipt
           and "not-checked" in receipt and "app-store-connect-build-readback" in receipt
           and "xcodebuild" in receipt,
           "explicit state machine with not-checked gap")
    report("E11 receipts: retries skip uploaded platforms and block unknown/uncertain states",
           "block-upload-uncertain" in receipt and "block-uploading" in receipt
           and "skip-uploaded" in receipt and "load_prior_receipt" in receipt
           and "validate_artifact_workflow" in receipt
           and "refusing to mix source paths or builds" in receipt,
           "fail-closed receipt identity")
    report("E11 receipts: pre and post artifacts share one identity prefix",
           'suffix in ("pre", "post")' in receipt
           and 'run{run_id}-attempt{attempt}-{suffix}' in receipt,
           "artifact naming")
    report("E11 receipts: one build ledger, atomic create + fast-forward-only ref CAS",
           "load_durable_chain" in receipt and "_store_try_append" in receipt
           and "store_branch" in receipt and "git/ref/heads/" in receipt
           and "git/commits" in receipt and "git/blobs" in receipt and "git/trees" in receipt
           and "git/refs" in receipt
           and '"PATCH"' in receipt and '"force": False' in receipt
           and '"force": True' not in receipt and '"DELETE"' not in receipt
           and "previous_commit" in receipt and "previous_message_sha256" in receipt
           and "STORE_MAX_SEQUENCE" in receipt and "MAX_STORE_ATTEMPTS" in receipt
           and "different source" in receipt and "kernel identity" in receipt,
           "commit chain with parent/hash links; no force/move/delete")
    fetch_source = receipt[receipt.index("def fetch("):receipt.index("def prepare(")]
    prepare_source = receipt[receipt.index("def prepare("):receipt.index("def ensure(")]
    finish_source = receipt[receipt.index("def finish("):receipt.index("def summary(")]
    import_source = receipt[receipt.index("def import_asc(args):"):receipt.index("def _auth_summary")]
    report("E11 receipts: hosted/manual prepare reads durable first and persists intent atomically",
           "durable = load_durable_receipt" in fetch_source
           and fetch_source.index("load_durable_receipt") < fetch_source.index("load_prior_receipt")
           and "load_durable_chain" in prepare_source
           and "_store_try_append" in prepare_source
           and "pre-upload intent" in prepare_source
           and "if appended is None:" in prepare_source
           and "for _attempt in range(MAX_STORE_ATTEMPTS)" in prepare_source
           and "for _attempt in range(MAX_STORE_ATTEMPTS)" in finish_source
           and "if appended is None:" in finish_source
           and "upload result:" in finish_source
           and "_same_recorded_outcome" in finish_source,
           "prepare/finish retry/re-decide and coalesce same outcomes")
    report("E11 receipts: ASC import appends the same ledger with identity/authorization checks",
           "def import_asc(args):" in receipt
           and "validate_asc_readback(evidence, identity)" in import_source
           and 'evidence.get("identity_sha256") == identity_sha256(identity)' in receipt
           and 'evidence.get("repository") == identity["repository"]' in receipt
           and 'evidence.get("source") == identity["source"]' in receipt
           and "pre-upload authorization" in import_source
           and 'entry.get("state") != "not-uploaded"' in import_source
           and "ASC readback imported to durable receipt" in import_source
           and "_store_try_append" in import_source
           and "for _attempt in range(MAX_STORE_ATTEMPTS)" in import_source
           and "evidence_sha256" in import_source,
           "durable ASC import bound to identity/pre-auth/platform state")
    publish = open(os.path.join(REPO, "scripts", "publish-apple-beta.sh"),
                   encoding="utf-8").read()
    candidate_start = publish.index("2a. explicit candidate source")
    verify_exit = publish.index('step "CANDIDATE VERIFIED - NO SIGNING, NO UPLOAD"', candidate_start)
    candidate_gate = publish.index("python3 scripts/ci/apple-tf-gate.py authorize", candidate_start)
    report("E11 publish: read-only candidate verify-only exits before any approval/signing gate",
           verify_exit < candidate_gate
           and "APPLE_USE_PREBUILT_LIBBOX=1 ./scripts/release-apple.sh" in publish,
           "verify-only remains read-only")
    report("E11 publish: every upload path checks approval/live evidence before and after signing",
           publish.count("apple-tf-gate.py authorize") >= 4
           and '--out "${APPLE_TF_AUTH_DIR:-build/apple-tf-authorization}/pre"' in publish
           and '--out "${APPLE_TF_AUTH_DIR:-build/apple-tf-authorization}/post"' in publish
           and "apple-tf-gate.py verify-release" in publish
           and "apple-tf-receipt.py prepare" in publish
           and "apple-tf-receipt.py finish" in publish
           and "APPLE_TF_RECEIPT_PREPARED=1" in publish
           and "tf_receipt_prepare" in publish and "tf_receipt_finish" in publish,
           "pre/post gate on both sources")
    follow_helper = open(os.path.join(HERE, "apple-release.py"), encoding="utf-8").read()
    report("E11 follow: the historical manual follow upload also runs the write gate",
           'str(gate), "authorize"' in follow_helper
           and "apple-follow-authorization" in follow_helper
           and follow_helper.count('str(gate), "authorize"') >= 2
           and "apple-tf-receipt.py" in follow_helper
           and '"prepare"' in follow_helper and '"finish"' in follow_helper
           and "APPLE_TF_RECEIPT_PREPARED" in follow_helper,
           "follow pre/post authorization + durable receipt")
    release_apple = open(os.path.join(REPO, "scripts", "release-apple.sh"),
                         encoding="utf-8").read()
    report("E11 Apple helpers: release-apple skips per-platform receipt states; builders record "
           "exact upload boundaries",
           "apple-tf-receipt.py" in release_apple
           and "tf_ios_action" in release_apple
           and "APPLE_TF_RECEIPT_PREPARED" in release_apple
           and '"${tf_prepared_flag[@]}"' in release_apple
           and "tf_receipt_restore_unstarted" in release_apple
           and release_apple.count("tf_ios_started=1") >= 2
           and release_apple.count("tf_macos_started=1") >= 2
           and "tf_receipt_mark uploading" in open(
               os.path.join(HERE, "build-ios-testflight.sh"), encoding="utf-8").read()
           and "tf_receipt_mark uploading" in open(
               os.path.join(HERE, "build-macos-testflight.sh"), encoding="utf-8").read(),
           "per-platform recovery")


def _kernel_condition(expression, *, dry_run, rehearse=False, results=None, outputs=None, step_outputs=None):
    """Evaluate one kernel-release `if:` expression (the subset that file actually uses)."""
    text = " ".join(str(expression or "").split())
    if not text:
        return True
    if text.startswith("${{") and text.endswith("}}"):
        text = text[3:-2].strip()
    if not text or text == "always()":
        return True
    text = text.replace("!cancelled()", "True").replace("cancelled()", "False")
    text = text.replace("&&", " and ").replace("||", " or ")
    text = text.replace("!=", " <> ").replace("==", " == ")
    text = text.replace("!", " not ").replace(" <> ", " != ")
    text = re.sub(r"needs\.([A-Za-z0-9_]+)\.result",
                  lambda m: "results[%r]" % m.group(1), text)
    text = re.sub(r"needs\.([A-Za-z0-9_]+)\.outputs\.([A-Za-z0-9_]+)",
                  lambda m: "outputs[%r]" % (m.group(1) + "." + m.group(2)), text)
    text = re.sub(r"steps\.([A-Za-z0-9_]+)\.outputs\.([A-Za-z0-9_]+)",
                  lambda m: "step_outputs[%r]" % (m.group(1) + "." + m.group(2)), text)
    text = text.replace("github.event.inputs.dry_run", repr("true" if dry_run else "false"))
    text = text.replace("github.event.inputs.rehearse_producer_plan_failure", repr("true" if rehearse else "false"))
    text = text.replace("inputs.dry_run", "dry_run")
    text = text.replace("inputs.rehearse_producer_plan_failure", "rehearse")
    if any(token in text for token in ("${{", "inputs.", "needs.", "steps.", "github.")):
        raise ValueError("unsupported expression: %s" % expression)
    return bool(eval(text, {"__builtins__": {}, "true": True, "false": False},
                     {"dry_run": dry_run, "rehearse": rehearse, "results": results or {}, "outputs": outputs or {},
                      "step_outputs": step_outputs or {}}))


def _kernel_dry_run_plan(workflow, *, dry_run, reuse_linux, rehearse=False):
    """Model which kernel-release jobs run from the YAML's own conditions.

    Active jobs are assumed to succeed; the real freeze/verify/contract reuse flags are false for
    dry-run (the E09 branch), and all other producers succeed. This is how the workflow's own
    dry-run/reuse statement is executed as a graph instead of being restated in prose. The
    `reuse_linux` output is the hypothetical freeze result; callers separately assert that dry-run
    reaches the plan/fetch/gate steps which can produce it.
    """
    jobs = workflow.get("jobs") or {}
    order, pending = [], list(jobs)
    while pending:
        progressed = False
        for name in list(pending):
            needs = jobs[name].get("needs") or []
            if isinstance(needs, str):
                needs = [needs]
            if all(dependency in order for dependency in needs):
                order.append(name)
                pending.remove(name)
                progressed = True
        if not progressed:
            raise ValueError("kernel-release job graph has a cycle or unknown needs")
    outputs = {"freeze.reuse_linux": "true" if reuse_linux else "false",
               "freeze.reuse_verify": "false", "freeze.reuse_contract": "false"}
    results = {}
    for name in order:
        active = _kernel_condition(jobs[name].get("if", ""), dry_run=dry_run, rehearse=rehearse,
                                   results=results, outputs=outputs)
        results[name] = "success" if active else "skipped"
    return results


def _kernel_step_names(steps, **context):
    return [step.get("name") or step.get("uses") or "<unnamed>" for step in steps
            if _kernel_condition(step.get("if", ""), **context)]


def check_e10_shared_publisher_and_recovery():
    """Guard E10: reviewed notes before writes, one draft-first publisher, recovery authorization."""
    print("== E10 reviewed notes, shared publisher, recovery authorization and identity ==")
    release_text, release_doc, _ = load(RELEASE)
    kernel_text, kernel_doc, _ = load(os.path.join(WF, "kernel-release.yml"))
    approval_text, approval_doc, approval_on = load(os.path.join(WF, "release-approval.yml"))
    publisher = open(os.path.join(HERE, "publish-kernel-candidate.sh"), encoding="utf-8").read()
    reader = open(os.path.join(HERE, "release-approval.sh"), encoding="utf-8").read()
    notes_path = os.path.join(HERE, "release-notes.py")
    notes = open(notes_path, encoding="utf-8").read() if os.path.isfile(notes_path) else ""
    artifacts = open(os.path.join(HERE, "release-artifacts.sh"), encoding="utf-8").read()

    report("E10 notes: CHANGELOG is the single reviewed release-body source",
           os.path.isfile(notes_path) and "CHANGELOG" in notes and "## [v" in notes
           and ".github/RELEASE_NOTES.md" not in publisher
           and ".github/RELEASE_NOTES.md" not in release_text
           and ".github/RELEASE_NOTES.md" not in kernel_text,
           "release-notes.py extracts the version section; the legacy notes file is not the body source")
    report("E10 notes: both release entries validate notes before the shared publisher",
           "release-notes.py" in release_text and "release-notes.py" in kernel_text
           and "release-notes.py" in publisher
           and release_text.index("release-notes.py")
           < release_text.index("publish-kernel-candidate.sh --mode recovery"))
    report("E10 notes: publisher creates the draft from the reviewed notes and rejects blank bodies",
           '--notes-file "$notes_file"' in publisher
           and "--notes-file .github/RELEASE_NOTES.md" not in publisher)
    report("E10 publisher: reuses a partial draft by uploading only missing assets",
           "readback true --allow-missing" in publisher
           and 'gh release upload "$tag" "${missing[@]}"' in publisher
           and "--clobber" not in publisher and "gh release delete" not in publisher)
    report("E10 publisher: proves the draft and the public release through the shared readback",
           '--expect-draft "$expect_draft"' in publisher
           and "readback true" in publisher and "readback false" in publisher
           and '--dir upload --notes-file "$notes_file"' in publisher
           and '--tag-sha "$sha"' in publisher
           and publisher.count("readback true") >= 2
           and publisher.index("readback true\n") < publisher.index("gh release edit")
           and publisher.index("gh release edit") < publisher.index("readback false\n"))
    report("E10 publisher: re-checks authority and live evidence immediately before promotion",
           publisher.count("check_authority") >= 3
           and publisher.index("check_authority\n\n# Tag only")
           > publisher.index('python3 "$notes_gate"')
           and publisher.index("check_authority") < publisher.index("git push origin")
           and publisher.index("check_authority\n  gh release edit") > publisher.index("readback true\n"))
    report("E10 publisher: candidate mode needs the kernel approval; recovery mode its own approval",
           '"$approval_gate" check \\' in publisher and "check-recovery" in publisher
           and "--workflow kernel-release.yml" in publisher
           and '--bundle-sha256 "$bundle_hashes"' in publisher
           and "evidence-state" in publisher and "--allow-not-ready" not in publisher)
    report("E10 publisher: never creates a tag for a recovery and never moves an existing tag",
           "recovery requires the existing tag" in publisher
           and 'git rev-parse "$tag^{commit}"' in publisher)
    kernel_publish = (kernel_doc.get("jobs") or {}).get("publish", {}) or {}
    promote = next((step for step in kernel_publish.get("steps") or []
                    if step.get("name") == "Promote the verified bundle to a stable Release"), {})
    report("E10 kernel: the normal publish job still invokes the shared publisher",
           "publish-kernel-candidate.sh" in (promote.get("run") or ""))
    report("E10 kernel: freeze validates the reviewed notes before spending producers",
           "release-notes.py" in kernel_text
           and kernel_text.index("release-notes.py") < kernel_text.index("uses: ./.github/workflows/verify.yml"))

    ains = inputs_of(approval_on)
    report("E10 approval: one protected writer issues a separate recovery record",
           ains.get("purpose", {}).get("default") == "candidate"
           and "recovery" in (ains.get("purpose", {}).get("options") or [])
           and "bundle_sha256" in ains
           and 'kind: "recovery"' in approval_text
           and "release-approval/recovery-v" in approval_text
           and "check-recovery" in approval_text)
    report("E10 approval: recovery record binds tag, peeled commit, lock and bundle digest",
           "tag_sha: $candidate" in approval_text
           and "bundle_sha256: $bundle" in approval_text
           and "tag: $tag" in approval_text)
    report("E10 approval: the reader checks the recovery record under its own ref and kind",
           "check_recovery()" in reader and "release-approval/recovery-v" in reader
           and '(.kind // "") == "recovery"' in reader and ".bundle_sha256" in reader
           and "gh api" not in reader and "evidence-state" not in reader)

    report("E10 readback: proves title/state/body/assets/digests/tag target through the API",
           "--expect-draft" in artifacts and "--notes-file" in artifacts
           and "does not match the reviewed release notes" in artifacts
           and "has no API SHA256 digest" in artifacts
           and "the tag $tag resolves to commit $peeled" in artifacts
           and "is prerelease=$actual_pre" in artifacts
           and "has title '$actual_title'" in artifacts)
    report("E10 identity: plan pins attempt/artifact ID/digest and download re-verifies them",
           "run_attempt, payload_artifact_id, payload_artifact_digest" in artifacts
           and "artifact_identity()" in artifacts and "verify_planned_artifact()" in artifacts
           and "A re-run is a different artifact set" in artifacts
           and "is no longer the artifact the plan selected" in artifacts)

    # E10 cross-dispatch producer reuse: only the input-safe linux producer, only from a frozen
    # plan that pins a FIRST attempt + artifact ID/digest, re-checked and re-downloaded by ID
    # before re-publication. SFA is never reused: its signing identity can rotate under the same SHA.
    freeze_job = (kernel_doc.get("jobs") or {}).get("freeze", {}) or {}
    freeze_steps = freeze_job.get("steps") or []
    reuse_step = next((step for step in freeze_steps if step.get("id") == "producer_reuse"), {})
    reuse_run = reuse_step.get("run") or ""
    freeze_outputs = freeze_job.get("outputs") or {}
    report("E10 reuse: freeze exposes per-producer reuse flags from the plan step",
           freeze_outputs.get("reuse_linux") == "${{ steps.reuse_gate.outputs.reuse_linux }}"
           and "reuse_sfa" not in freeze_outputs,
           str(freeze_outputs))
    report("E10 reuse: freeze plans only input-safe producers, in dry-run rehearsals too",
           not reuse_step.get("if")
           and "inputs.dry_run" not in reuse_run
           and "producer-reuse-plan" in reuse_run
           and "--workflow .github/workflows/server-linux-amd64.yml" in reuse_run
           and "--workflow .github/workflows/sfa-apk-release.yml" not in reuse_run
           and reuse_run.count("--workflow ") == 1
           and "echo \"planned_linux=$reuse_linux\" >> \"$GITHUB_OUTPUT\"" in reuse_run
           and "reuse_sfa" not in kernel_text
           and "artifact_digest" in reuse_run,
           "step id=%r" % reuse_step.get("id"))
    report("E10 reuse: the plan command whitelists only the input-safe linux producer",
           "cmd_producer_reuse_plan()" in artifacts
           and ".github/workflows/server-linux-amd64.yml)" in artifacts
           and "only server-linux-amd64.yml may be reused" in artifacts
           and "not an input-safe reuse target" in artifacts
           and "latest_run_row" in artifacts
           and "artifact_identity" in artifacts)
    report("E10 reuse: only a first, completed successful attempt may be reused; no attempt guessing",
           'reason="latest-attempt-not-first"' in artifacts
           and 'elif [ "$attempt" != "1" ]' in artifacts
           and "cmd_producer_reuse_recheck()" in artifacts
           and ".run_attempt == 1" in artifacts
           and 'and .run_attempt == $attempt' in artifacts
           and ".workflow_run.id == $run_id" in artifacts
           and ".workflow_run.head_sha == $sha" in artifacts
           and "producer-reuse-recheck" in artifacts)
    recheck_start = artifacts.index("cmd_producer_reuse_recheck()")
    recheck_body = artifacts[recheck_start:artifacts.index("\ncmd_plan() {", recheck_start)]
    report("E10 reuse: the re-check repeats the plan's latest-attempt selection, not only the pinned bytes",
           'plan_scope="$(jq -r \'.source_scope\' "$plan")"' in recheck_body
           and 'latest_source="$(latest_linux_source_row "$repo" "$sha" "$linux_wfid" "$kernel_wfid" "$plan_caller")"' in recheck_body
           and 'if [ "$l_kind" != "$source_kind" ] || [ "$l_source_wf" != "$source_wf" ] || [ "$l_rid" != "$run_id" ] || [ "$l_attempt" != "$run_attempt" ]' in recheck_body
           and "latest exact-SHA run of $wf is now run" in recheck_body
           and 'if ! latest_meta="$(artifact_identity "$repo" "$l_rid" "$artifact" "$wf"' in recheck_body
           and "not the planned id=$artifact_id digest=$artifact_digest" in recheck_body)
    report("E10 provenance: plan freezes source scope and caller; every recheck uses that exact scope",
           'source_scope: $source_scope' in artifacts
           and 'caller_run_id: (if $caller > 0 then $caller else null end)' in artifacts
           and 'source_scope="standalone-and-prior-kernel"' in artifacts
           and 'caller run id $caller_run_id does not match the frozen plan caller $plan_caller' in recheck_body
           and 'plan is frozen as standalone-linux-only but caller run id' in recheck_body
           and 'latest_linux_source_row "$repo" "$sha" "$linux_wfid" "$kernel_wfid" "$plan_caller"' in recheck_body)
    report("E10 artifact identity: recheck independently derives linux-amd64-<sha> and rejects another artifact",
           'expected_artifact="$(payload_artifact "$wf" "$sha")"' in recheck_body
           and '[ "$expected_artifact" = "linux-amd64-$sha" ]' in recheck_body
           and '[ "$artifact" = "$expected_artifact" ]' in recheck_body
           and 'and .artifact_name == ("linux-amd64-" + $sha)' in recheck_body
           and "is not the Linux payload '$expected_artifact' independently derived" in recheck_body)
    report("E10 in-flight: freeze explicitly requests bounded Linux follow and excludes its kernel run",
           "--caller-run-id \"${GITHUB_RUN_ID:-}\"" in reuse_run
           and "--wait-in-flight 7200 --poll-interval 15" in reuse_run
           and "latest_linux_source_row" in artifacts
           and "following in-flight standalone" in artifacts
           and 'reason="latest-attempt-in-flight"' in artifacts)
    report("E10 provenance: a prior kernel Linux artifact is an explicit rechecked source, never inferred by name alone",
           "kernel-release-linux-artifact" in artifacts
           and "artifact_source_kind" in artifacts
           and "artifact_source_workflow" in artifacts
           and "artifact_source_kind" in recheck_body
           and "artifact_source_workflow" in recheck_body
           and "latest_linux_source_row" in recheck_body
           and "plan_scope" in recheck_body
           and "requires the current kernel run id" in recheck_body)
    kernel_inputs = inputs_of(kernel_doc.get("on", kernel_doc.get(True)) or {})
    rehearsal_guard = next((step for step in freeze_steps
                            if step.get("name") == "Reject a producer reuse rehearsal outside dry-run"), {})
    report("E10 rehearsal: explicit dry-run-only input drives a real gh query failure only at the plan step",
           kernel_inputs.get("rehearse_producer_plan_failure", {}).get("type") == "boolean"
           and kernel_inputs.get("rehearse_producer_plan_failure", {}).get("default") is False
           and (reuse_step.get("env") or {}).get("REHEARSE_PLAN_FAILURE")
           == "${{ inputs.rehearse_producer_plan_failure }}"
           and (rehearsal_guard.get("env") or {}).get("REHEARSE_PLAN_FAILURE")
           == "${{ inputs.rehearse_producer_plan_failure }}"
           and "requires dry_run=true" in (rehearsal_guard.get("run") or "")
           and "plan_repo=\"rehearsal-plan-query-failure.invalid/nonexistent\"" in reuse_run
           and 'if [ "$DRY_RUN" != "true" ]' in reuse_run
           and "REHEARSE_PLAN_FAILURE" in reuse_run
           and "--repo \"$plan_repo\"" in reuse_run
           and "--repo \"$rehearsal-plan-query-failure" not in reuse_run
           and "exit 1" in (rehearsal_guard.get("run") or ""))
    rehearsal_live_graph = _kernel_dry_run_plan(
        kernel_doc, dry_run=False, reuse_linux=True, rehearse=True)
    rehearsal_fallback_graph = _kernel_dry_run_plan(
        kernel_doc, dry_run=True, reuse_linux=False, rehearse=True)
    report("E10 rehearsal: publish is unreachable when the rehearsal flag is set, even outside dry-run",
           "github.event.inputs.rehearse_producer_plan_failure == 'false'"
           in str((kernel_doc.get("jobs") or {}).get("publish", {}).get("if") or "")
           and rehearsal_live_graph.get("publish") == "skipped"
           and rehearsal_fallback_graph.get("linux") == "success"
           and rehearsal_fallback_graph.get("stage") == "success"
           and rehearsal_fallback_graph.get("publish") == "skipped")
    linux_job = (kernel_doc.get("jobs") or {}).get("linux", {}) or {}
    sfa_job = (kernel_doc.get("jobs") or {}).get("sfa", {}) or {}
    report("E10 reuse: linux is skipped only on its reuse flag; SFA always runs",
           linux_job.get("if") == "${{ needs.freeze.outputs.reuse_linux != 'true' }}"
           and "if" not in sfa_job,
           "linux=%r sfa=%r" % (linux_job.get("if"), sfa_job.get("if")))
    stage_if = str(((kernel_doc.get("jobs") or {}).get("stage", {}) or {}).get("if") or "")
    report("E10 reuse: stage accepts a skipped input-safe producer only with its reuse flag",
           "(needs.linux.result == 'success' || (needs.linux.result == 'skipped' && needs.freeze.outputs.reuse_linux == 'true'))" in stage_if
           and "&& needs.sfa.result == 'success'" in stage_if
           and "reuse_sfa" not in stage_if
           and all("needs.%s.result == 'success'" % name in stage_if
                   for name in ("macos", "windows", "desktop", "android", "apple")),
           "stage if accepts only the linux conditional skip")
    fetch_linux = next((step for step in freeze_steps
                        if step.get("name") == "Fetch the reusable linux producer artifact by ID and verify its digest"), {})
    reuse_gate = next((step for step in freeze_steps if step.get("id") == "reuse_gate"), {})
    upload_linux = next((step for step in freeze_steps
                          if step.get("name") == "Re-publish the verified reused linux artifact into this run"), {})
    fetch_run = fetch_linux.get("run") or ""
    gate_run = reuse_gate.get("run") or ""
    report("E10 reuse: a failed or stale re-check falls back to the real linux producer (dry-run included)",
           fetch_linux.get("id") == "fetch_linux"
           and fetch_linux.get("continue-on-error") is True
           and fetch_linux.get("if") == "${{ steps.producer_reuse.outputs.planned_linux == 'true' }}"
           and not reuse_gate.get("if")
           and "inputs.dry_run" not in gate_run
           and (reuse_gate.get("env") or {}).get("GH_TOKEN") == "${{ github.token }}"
           and "steps.fetch_linux.outcome" in str(reuse_gate.get("env"))
           and "steps.producer_reuse.outputs.planned_linux" in str(reuse_gate.get("env"))
           and "producer-reuse-gate" in gate_run
           and "producer-reuse-recheck" not in gate_run
           and "echo \"reuse_linux=$reuse\" >> \"$GITHUB_OUTPUT\"" in gate_run
           and 'echo "reuse_linux=' not in reuse_run,
           "gate id=%r" % reuse_gate.get("id"))
    report("E10 reuse: freeze re-checks the plan, re-downloads the pinned artifact ID, verifies its digest and re-checks",
           fetch_run.count("producer-reuse-recheck") == 2
           and fetch_run.index("producer-reuse-recheck") < fetch_run.index("actions/artifacts/$ARTIFACT_ID/zip")
           and fetch_run.index("actions/artifacts/$ARTIFACT_ID/zip") < fetch_run.index("sha256sum -c -")
           and fetch_run.rindex("producer-reuse-recheck") > fetch_run.index("unzip -q")
           and "actions/artifacts/$ARTIFACT_ID/zip" in fetch_run
           and "ARTIFACT_DIGEST" in str(fetch_linux.get("env"))
           and (upload_linux.get("with") or {}).get("name") == "linux-amd64-${{ github.sha }}"
           and "steps.reuse_gate.outputs.reuse_linux == 'true'" in str(upload_linux.get("if"))
           and "jiejiebox-sfa-apks-${{ github.sha }}" not in kernel_text.replace("release-pin-report", "")
           and "SFA producer artifact" not in kernel_text)
    stage_job = (kernel_doc.get("jobs") or {}).get("stage", {}) or {}
    publish_job = (kernel_doc.get("jobs") or {}).get("publish", {}) or {}
    for label, job, marker in (
            ("stage", stage_job, "stage-candidate"),
            ("publish", publish_job, "publish-kernel-candidate.sh")):
        steps = job.get("steps") or []
        names = [step.get("name") for step in steps]
        download = next((step for step in steps
                         if step.get("name") == "Download the frozen producer reuse plan"), {})
        recheck = next((step for step in steps
                        if str(step.get("name", "")).startswith(
                            "Re-check the frozen producer reuse plan against the latest exact-SHA fact")), {})
        marker_index = next((i for i, step in enumerate(steps)
                             if marker in (step.get("run") or "")), -1)
        report("E10 reuse: %s carries the frozen plan and re-checks the latest exact-SHA fact before consuming/writing" % label,
               download.get("uses") == "actions/download-artifact@v4"
               and (download.get("with") or {}).get("name") == "release-pin-report"
               and "needs.freeze.outputs.reuse_linux == 'true'" in str(download.get("if"))
               and "producer-reuse-recheck" in (recheck.get("run") or "")
               and "frozen-freeze-report/release-producer-reuse-plan.json" in (recheck.get("run") or "")
               and '--sha "$GITHUB_SHA"' in (recheck.get("run") or "")
               and "needs.freeze.outputs.reuse_linux == 'true'" in str(recheck.get("if"))
               and 0 <= names.index(download.get("name")) < names.index(recheck.get("name")) < marker_index,
               "marker=%s at %d" % (marker, marker_index))

    # E10 dry-run rehearsal: derive the job/step plan from the workflow's own `if:` expressions.
    # A dry run now executes the same input-safe Linux reuse plan/fetch/gate/re-upload and stage's
    # consumed frozen-plan recheck, but approval/live-evidence recheck and publish stay skipped.
    dry_hit = _kernel_dry_run_plan(kernel_doc, dry_run=True, reuse_linux=True)
    dry_fallback = _kernel_dry_run_plan(kernel_doc, dry_run=True, reuse_linux=False)
    live_hit = _kernel_dry_run_plan(kernel_doc, dry_run=False, reuse_linux=True)
    report("E10 dry-run: a reuse hit skips linux, still runs Verify/contract/stage, and never runs publish",
           dry_hit.get("freeze") == "success" and dry_hit.get("linux") == "skipped"
           and dry_hit.get("verify") == "success" and dry_hit.get("contract") == "success"
           and dry_hit.get("stage") == "success" and dry_hit.get("publish") == "skipped",
           str(dry_hit))
    report("E10 dry-run: a plan run/gate miss keeps the real linux producer and still never publishes",
           dry_fallback.get("linux") == "success" and dry_fallback.get("stage") == "success"
           and dry_fallback.get("publish") == "skipped",
           str(dry_fallback))
    report("E10 dry-run: non-dry-run positive control still reaches publish",
           live_hit.get("linux") == "skipped" and live_hit.get("publish") == "success",
           str(live_hit))

    stage_steps = stage_job.get("steps") or []
    dry_freeze_names = _kernel_step_names(
        freeze_steps, dry_run=True, outputs={},
        step_outputs={"producer_reuse.planned_linux": "true", "reuse_gate.reuse_linux": "true"})
    dry_stage_hit_names = _kernel_step_names(
        stage_steps, dry_run=True, outputs={"freeze.reuse_linux": "true"})
    dry_stage_miss_names = _kernel_step_names(
        stage_steps, dry_run=True, outputs={"freeze.reuse_linux": "false"})
    report("E10 dry-run: a reuse hit executes plan, fetch, gate, re-upload and stage's plan re-check",
           {
               "Plan reuse of existing standalone producer artifacts",
               "Fetch the reusable linux producer artifact by ID and verify its digest",
               "Decide whether the fetched reuse is still the current latest exact-SHA fact",
               "Re-publish the verified reused linux artifact into this run",
           } <= set(dry_freeze_names)
           and {
               "Download the frozen producer reuse plan",
               "Re-check the frozen producer reuse plan against the latest exact-SHA fact before staging",
               "Verify and package the complete candidate",
           } <= set(dry_stage_hit_names),
           "freeze=%r stage=%r" % (dry_freeze_names, dry_stage_hit_names))
    report("E10 dry-run: approval recheck stays skipped and stage still runs E04 plus stage-candidate; a miss skips the plan recheck",
           "Recheck approval and live exact-SHA evidence before staging" not in dry_stage_hit_names
           and "Recheck approval and live exact-SHA evidence before staging" not in dry_stage_miss_names
           and "Enforce E04 strict pin coverage on the final evidence source" in dry_stage_hit_names
           and "Enforce E04 strict pin coverage on the final evidence source" in dry_stage_miss_names
           and "Verify and package the complete candidate" in dry_stage_hit_names
           and "Verify and package the complete candidate" in dry_stage_miss_names
           and "Re-check the frozen producer reuse plan against the latest exact-SHA fact before staging"
           not in dry_stage_miss_names,
           "hit=%r miss=%r" % (dry_stage_hit_names, dry_stage_miss_names))
    dry_active_runs = "\n".join(
        str(step.get("run") or "") for step in freeze_steps
        if _kernel_condition(step.get("if", ""), dry_run=True, outputs={},
                             step_outputs={"producer_reuse.planned_linux": "true",
                                           "reuse_gate.reuse_linux": "true"}))
    dry_active_runs += "\n" + "\n".join(
        str(step.get("run") or "") for step in stage_steps
        if _kernel_condition(step.get("if", ""), dry_run=True,
                             outputs={"freeze.reuse_linux": "true"}))
    dry_write_markers = [marker for marker in
                         ("gh release ", "git push ", "publish-kernel-candidate.sh")
                         if marker in dry_active_runs]
    report("E10 dry-run: no active step can write a tag/Release or reach the shared publisher",
           not dry_write_markers and dry_hit.get("publish") == "skipped",
           "write markers in dry-run active steps: %s" % dry_write_markers)
    report("E10 dry-run: a producer-reuse plan query failure writes planned_linux=false and exits 0 only in dry-run",
           (reuse_step.get("env") or {}).get("DRY_RUN") == "${{ inputs.dry_run }}"
           and "plan_rc=0" in reuse_run
           and "|| plan_rc=$?" in reuse_run
           and 'if [ "$plan_rc" -ne 0 ]; then' in reuse_run
           and 'if [ "$DRY_RUN" = "true" ]; then' in reuse_run
           and 'echo "planned_linux=false" >> "$GITHUB_OUTPUT"' in reuse_run
           and "rm -f release-producer-reuse-plan.json" in reuse_run
           and 'exit "$plan_rc"' in reuse_run
           and "exit 0" in reuse_run,
           "DRY_RUN=%r" % (reuse_step.get("env") or {}).get("DRY_RUN"))
    dry_freeze_miss_names = _kernel_step_names(
        freeze_steps, dry_run=True, outputs={},
        step_outputs={"producer_reuse.planned_linux": "false", "reuse_gate.reuse_linux": "false"})
    report("E10 dry-run: after a false/absent plan the fetch and re-upload skip, the gate still runs and so does real linux",
           "Plan reuse of existing standalone producer artifacts" in dry_freeze_miss_names
           and "Decide whether the fetched reuse is still the current latest exact-SHA fact" in dry_freeze_miss_names
           and "Fetch the reusable linux producer artifact by ID and verify its digest" not in dry_freeze_miss_names
           and "Re-publish the verified reused linux artifact into this run" not in dry_freeze_miss_names
           and dry_fallback.get("linux") == "success" and dry_fallback.get("stage") == "success"
           and dry_fallback.get("publish") == "skipped",
           "miss freeze=%r" % dry_freeze_miss_names)

    sfa_text = open(os.path.join(WF, "sfa-apk-release.yml"), encoding="utf-8").read()
    report("E10 SFA: the producer always runs and its current signing identity is authoritative",
           "vars.SFA_RELEASE_CERT_SHA256 and secrets.SFA_RELEASE_CERT_SHA256 are both set but disagree" in sfa_text
           and "SFA_RELEASE_CERT_SHA256 is not set as a repository variable or secret" in sfa_text
           and "SFA_RELEASE_CERT_SHA256 is not a SHA-256" in sfa_text
           and '--cert-sha256 "$SFA_CERT_SHA256"' in sfa_text
           and "sfa-apk-release.yml" in kernel_text)

    # E09 x E10: the kernel run's own recovered reusable-workflow evidence must reach the shared
    # publisher's evidence-state rechecks with the same run id/attempt that stage and the
    # pre-publish check used. A tagged recovery run must not forward them.
    promote_env = promote.get("env") or {}
    report("E10 kernel: the promote step passes this kernel run's recovery identity to the publisher",
           promote_env.get("RELEASE_RECOVERY_RUN") == "${{ github.run_id }}"
           and promote_env.get("RELEASE_RECOVERY_ATTEMPT") == "${{ github.run_attempt }}",
           str(promote_env))
    report("E10 publisher: forwards the recovery identity to evidence-state in candidate mode only",
           'recovery_args=(--recovery-run "$RELEASE_RECOVERY_RUN" --recovery-attempt "$RELEASE_RECOVERY_ATTEMPT")'
           in publisher
           and '${recovery_args[@]+"${recovery_args[@]}"}' in publisher
           and "RELEASE_RECOVERY_RUN and RELEASE_RECOVERY_ATTEMPT must be set together" in publisher
           and "only valid for the kernel's own candidate run, not a tagged recovery" in publisher
           and "RELEASE_RECOVERY_RUN" not in release_text
           and "RELEASE_RECOVERY_ATTEMPT" not in release_text)
    report("E10 reuse: the candidate publisher receives the frozen plan only on the reuse path",
           "frozen-freeze-report/release-producer-reuse-plan.json" in str(promote_env.get("RELEASE_REUSE_PLAN"))
           and "needs.freeze.outputs.reuse_linux == 'true'" in str(promote_env.get("RELEASE_REUSE_PLAN"))
           and "RELEASE_REUSE_PLAN" not in release_text)
    authority_start = publisher.index("check_authority() {")
    authority_text = publisher[authority_start:publisher.index("\n}\n", authority_start)]
    reuse_call = '"$evidence_gate" producer-reuse-recheck --repo "$repo" --sha "$sha" --plan "$RELEASE_REUSE_PLAN"'
    report("E10 reuse: candidate-mode publisher re-checks the frozen plan in every authority check before promotion",
           "RELEASE_REUSE_PLAN" in authority_text
           and reuse_call in authority_text
           and "RELEASE_REUSE_PLAN is only valid for the kernel candidate mode, not a tagged recovery" in authority_text
           and '"$evidence_gate" evidence-state' in authority_text
           and authority_text.index('"$evidence_gate" evidence-state') < authority_text.index(reuse_call)
           # The frozen-plan re-check is the LAST check inside check_authority: after evidence-state
           # succeeded and with only the closing `if` remaining before check_authority returns to
           # the caller's draft-to-public promotion.
           and authority_text.rstrip().splitlines()[-2].strip() == reuse_call
           and "check_authority\n  gh release edit" in publisher
           and "check_authority\n\n# Tag only" in publisher)

    # Historical tag body compatibility: only an approved tagged recovery may use the controlled
    # manifest-bound note for a tag whose own CHANGELOG predates its version section.
    history_dir = os.path.join(HERE, "historical-release-notes")
    manifest_path = os.path.join(history_dir, "manifest.json")
    try:
        manifest = json.load(open(manifest_path, encoding="utf-8"))
    except (OSError, ValueError):
        manifest = {}
    entry = (manifest.get("notes") or {}).get("v0.1.67") or {}
    history_file = os.path.join(history_dir, entry.get("file", "missing"))
    history_body_ok = False
    if os.path.isfile(history_file):
        import hashlib
        raw = open(history_file, encoding="utf-8-sig").read()
        normalized = raw.replace("\r\n", "\n").replace("\r", "\n").strip() + "\n"
        history_body_ok = (
            hashlib.sha256(normalized.encode("utf-8")).hexdigest() == entry.get("body_sha256"))
    report("E10 historical notes: v0.1.67 body is manifest-bound to tag, peeled SHA and SHA256",
           manifest.get("schema") == 1
           and entry.get("version") == "0.1.67" and entry.get("tag") == "v0.1.67"
           and entry.get("tag_sha") == "da0687ff6ce7c7f8354a716b40de57b593930471"
           and history_body_ok,
           "file=%s" % entry.get("file"))
    report("E10 historical notes: fallback is recovery-only and checks tag/peeled commit/SHA256",
           "only accepted with --recovery" in notes
           and "historical-release-notes" in notes
           and 'entry.get("tag_sha") != tag_sha' in notes
           and 'entry.get("body_sha256")' in notes
           and "historical_body(" in notes)
    report("E10 notes: recovery workflow supplies the manifest binding; kernel never does",
           "--history-dir gate-tooling/scripts/ci/historical-release-notes" in release_text
           and "--recovery" in release_text and "--tag-sha" in release_text
           and "--history-dir" not in kernel_text
           and '--recovery --history-dir "$script_dir/historical-release-notes"' in publisher)


def main(argv=None):
    parser = argparse.ArgumentParser(
        prog="check-release-workflows.py",
        description="Structural checks on the release workflow files.")
    parser.add_argument(
        "--target-state",
        choices=["v6"],
        default=None,
        metavar="v6",
        help="check the V6 Stage 1-3 TARGET state instead of the current repository. "
             "Expected to FAIL until that work lands; it never changes the default verdict.")
    args = parser.parse_args(argv)

    needed = [RELEASE, DESKTOP, VERIFY, SOURCE_VERIFY, AUDIT, LINUX, MOBILE, APPLE, SFA]
    if args.target_state:
        needed = needed + [GATE]
    for path in needed:
        if not os.path.isfile(path):
            print("FAIL: missing %s" % path, file=sys.stderr)
            return 1

    if args.target_state == "v6":
        return check_target_state_v6()

    check_release()
    print()
    check_desktop()
    print()
    check_runtime_audit_split()
    print()
    check_audit_sha_pin()
    print()
    check_step_output_ids()
    print()
    check_apple_resolve_once()
    print()
    check_mobile_contract()
    print()
    check_mobile_concurrency()
    print()
    check_coverage_semantics()
    print()
    check_release_contract_workflow()
    print()
    # Defined above and, until this line, invoked by nothing - which is precisely the failure it
    # exists to catch, arriving in the checker that catches it. A helper nothing calls reports
    # nothing, so `check_release_workflows.py` stayed green while the new suite's execution was
    # unasserted.
    check_canonical_fixture_is_executed()
    print()
    check_source_verify()
    print()
    check_producer_concurrency()
    print()
    check_gh_token()
    print()
    check_q42_completion_gate()
    print()
    check_e09_live_evidence_and_reuse()
    print()
    check_e11_testflight_authority_and_receipts()
    print()
    check_e10_shared_publisher_and_recovery()
    print()
    check_release_prepare()
    print()
    check_apple_runner_selection()
    print()
    check_apple_go_cache()
    print()
    check_apple_single_runner_mode()
    check_kernel_release_graph()
    print()
    check_sfa_release_workflow()
    print()
    check_apple_libbox_single_implementation()
    print()
    check_shell_line_endings()
    print()
    check_executable_invocations()
    print()
    print("release workflow structure: %d passed, %d failed" % (passed, failed))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
