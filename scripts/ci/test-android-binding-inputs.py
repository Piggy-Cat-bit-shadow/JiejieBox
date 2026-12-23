#!/usr/bin/env python3
"""The build-input fingerprint must cover both workflows that compose an ABI's build.

R6's second hardening note: the selector covered `.github/workflows/android-core-arm64.yml` only, so a
change to `.github/workflows/android-core-x86_64.yml` left the x86_64 AAR's fingerprint unchanged. The
note also said this was harmless in that batch because the file had not moved - which is exactly the
shape of a hole: nothing fails until the day the file does move.

The case below fails against the old selector and passes against the current one. It builds a real
repository rather than mocking the selection, because the defect was in `is_build_input` and
`input_digest` reading a real `git ls-tree`; a fixture that stubbed either would not have caught it.

The second half pins the TRIG-01 push guard (`.github/workflows/android-core-arm64.yml` +
`scripts/ci/android-core-guard.py`). The old guard compared the digest of HEAD with the producer's
composite `build_inputs.digest`, which includes the client's NDK pin: `inputs` cannot produce that
value without a client checkout, so the two sides were different quantities and never compared equal.
The cases below are the negative controls for that defect and for the two neighbouring ones:
a guard that compares the composite digest, a selector that counts KNOWLEDGE/ as an input, and a
guard that always returns false. Each one must fail this file if it comes back.

Usage:
    python scripts/ci/test-android-binding-inputs.py
"""
import importlib.util
import os
import re
import subprocess
import sys
import tempfile

import yaml

ZERO_SHA = "0" * 40
SHA_RE = re.compile(r"^[0-9a-f]{40}$")


def load_module(root, name, filename):
    path = os.path.join(root, "scripts", "ci", filename)
    if not os.path.isfile(path):
        return None
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def load_binding_module(root):
    return load_module(root, "android_libbox_binding", "android-libbox-binding.py")


def load_guard_module(root):
    return load_module(root, "android_core_guard", "android-core-guard.py")


def git(root, *args):
    result = subprocess.run(("git", "-C", root) + args, capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    if result.returncode != 0:
        raise AssertionError("git %s: %s" % (" ".join(args), result.stderr.strip()))
    return result.stdout


def git_sha(root):
    return git(root, "rev-parse", "HEAD").strip()


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(text)


def commit_all(root, message):
    git(root, "add", "-A")
    subprocess.run(("git", "-C", root, "-c", "user.name=test", "-c", "user.email=test@example.com",
                    "commit", "-q", "-m", message), check=True, capture_output=True)
    return git_sha(root)


def main():
    root = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    binding = load_binding_module(root)
    guard = load_guard_module(root)

    failures = []

    def check(label, condition, detail=""):
        if condition:
            print("PASS %s" % label)
        else:
            print("FAIL %s %s" % (label, detail))
            failures.append(label)

    # Both compositions are inputs; another workflow is not.
    check("the arm64 workflow is an input", binding.is_build_input(binding.WORKFLOW_PATH))
    check("the x86_64 workflow is an input", binding.is_build_input(binding.ADDITIONAL_WORKFLOW_PATH))
    check("an unrelated workflow is not an input",
          not binding.is_build_input(".github/workflows/verify.yml"))

    with tempfile.TemporaryDirectory() as work:
        git(work, "init", "-q")
        write(os.path.join(work, "go.mod"), "module example\n\ngo 1.27\n")
        write(os.path.join(work, "go.sum"), "")
        write(os.path.join(work, "release", "JIEJIE_VERSION"), "0.0.1\n")
        arm64 = os.path.join(work, binding.WORKFLOW_PATH)
        x86 = os.path.join(work, binding.ADDITIONAL_WORKFLOW_PATH)
        write(arm64, "name: arm64\non: push\njobs: {}\n")
        write(x86, "name: x86_64\non: push\njobs: {}\n")
        commit_all(work, "two compositions")

        base, _ = binding.input_digest(work, "HEAD")
        check("the fixture's digest resolves", bool(base), base)

        # The case the note is about: the x86_64 composition moves, nothing else does.
        write(x86, "name: x86_64\non: push\nenv:\n  ABI: x86_64\njobs: {}\n")
        commit_all(work, "x86_64 composition moves")
        moved, _ = binding.input_digest(work, "HEAD")
        check("a change to the x86_64 workflow changes the digest", moved != base,
              "digest unchanged: %s" % base)

        # The arm64 composition was already covered; keep the control so a future selector change that
        # drops it is caught by the same file.
        previous = moved
        write(arm64, "name: arm64\non: push\nenv:\n  ABI: arm64\njobs: {}\n")
        commit_all(work, "arm64 composition moves")
        moved_arm, _ = binding.input_digest(work, "HEAD")
        check("a change to the arm64 workflow changes the digest", moved_arm != previous,
              "digest unchanged: %s" % previous)

        # A control that must NOT move: a workflow that composes neither build.
        previous = moved_arm
        write(os.path.join(work, ".github", "workflows", "verify.yml"), "name: verify\non: push\njobs: {}\n")
        commit_all(work, "an unrelated workflow moves")
        unrelated, _ = binding.input_digest(work, "HEAD")
        check("an unrelated workflow does not change the digest", unrelated == previous,
              "digest moved to %s" % unrelated)

    # ---------------------------------------------------------------------------------------------
    # TRIG-01 push guard. The fixture is a real repository: the guard resolves digests through the
    # same `input_digest` the workflow uses, so a stubbed selector would hide the defect it checks.
    # ---------------------------------------------------------------------------------------------
    workflow_path = os.path.join(root, ".github", "workflows", "android-core-arm64.yml")
    with open(workflow_path, encoding="utf-8") as handle:
        workflow = handle.read()

    guard_source = ""
    if guard is not None:
        with open(os.path.join(root, "scripts", "ci", "android-core-guard.py"), encoding="utf-8") as handle:
            guard_source = handle.read()

    check("the push guard exists", guard is not None,
          "scripts/ci/android-core-guard.py is missing")
    check("the workflow calls the push guard", "scripts/ci/android-core-guard.py" in workflow,
          "android-core-arm64.yml does not invoke the guard")
    check("the guard job runs on pushes only", "github.event_name == 'push'" in workflow,
          "the guard job has no push-only condition")
    check("a dispatch still builds", "github.event_name != 'push'" in workflow,
          "the build job does not exempt workflow_dispatch")
    # The filter starts fail-closed from ** so a new product extension still reaches the guard;
    # only pure prose/ledger-owned docs and the historical pin-runs record are excluded, and
    # machine-read docs are explicitly restored. The digest guard still owns every real input
    # decision (including additive/removal changes of the selector's own scripts).
    check("the push filter stays fail-closed from '**' and restores machine-read docs",
          re.search(r"(?m)^      - '\*\*'$", workflow) is not None
          and "'!docs/**/*.md'" in workflow
          and "'!release/pin-runs.json'" in workflow
          and "'docs/fork/**'" in workflow
          and "'docs/APPLE-DEVELOPMENT-SIGNING.md'" in workflow,
          "push.paths no longer starts from ** or lost a machine-read doc re-inclusion")
    # The push half is fail-closed on the guard's VERDICT: a skipped, cancelled or failed guard
    # publishes no output, and `unchanged != 'true'` used to read that silence as "changed" and
    # start a native build on an answer nobody gave.
    check("the push build requires the guard to have run",
          "needs.inputs-unchanged.result == 'success'" in workflow,
          "a failed or skipped guard still lets the push build start")
    check("the push build requires an explicit unchanged=false",
          "needs.inputs-unchanged.outputs.unchanged == 'false'" in workflow,
          "the build starts on an empty guard output")
    check("a skipped guard job cannot skip the build", "always()" in workflow,
          "the build job needs a push-only job, so workflow_dispatch would be skipped with it")
    check("the guard never compares the composite digest", "build_inputs']['digest']" not in workflow,
          "the workflow reads build_inputs.digest, which inputs cannot reproduce")
    check("the fallback compares the source digest", "source_digest" in guard_source,
          "the guard's fallback does not name build_inputs.source_digest")

    if guard is not None:
        with tempfile.TemporaryDirectory() as work:
            git(work, "init", "-q")
            write(os.path.join(work, "go.mod"), "module example\n\ngo 1.27\n")
            write(os.path.join(work, "go.sum"), "")
            write(os.path.join(work, "release", "JIEJIE_VERSION"), "0.0.1\n")
            write(os.path.join(work, "protocol", "guard_fixture.go"), "package protocol\n")
            write(os.path.join(work, "KNOWLEDGE", "page.md"), "knowledge one\n")
            base = commit_all(work, "base")
            base_digest = guard.digest(work, base, binding)

            # Negative control 1: KNOWLEDGE/ must not be a build input. If the selector regresses,
            # this commit moves the digest and the case fails.
            write(os.path.join(work, "KNOWLEDGE", "page.md"), "knowledge two\n")
            knowledge = commit_all(work, "knowledge only")
            check("KNOWLEDGE/ does not move the build-input digest",
                  guard.digest(work, knowledge, binding) == base_digest,
                  "a KNOWLEDGE-only commit changed the digest")

            # Negative control 2: a source change must move the digest.
            write(os.path.join(work, "protocol", "guard_fixture.go"), "package protocol\n\nvar X = 1\n")
            source = commit_all(work, "source change")
            source_digest = guard.digest(work, source, binding)
            check("a product source change moves the digest", source_digest != base_digest,
                  "a protocol/ change did not move the digest")

            # A metadata-only commit after the source change: digest must not move again.
            write(os.path.join(work, "release", "pin-runs.json"), "{}\n")
            metadata = commit_all(work, "metadata only")
            metadata_digest = guard.digest(work, metadata, binding)
            check("a metadata-only commit keeps the digest", metadata_digest == source_digest,
                  "the release ledger moved the digest")

            # A push that does not change the inputs skips: HEAD digest equals the previous tip's.
            unchanged, reason = guard.decide(work, metadata, source, {"source_digest": metadata_digest,
                                                                      "digest": ZERO_SHA}, binding)
            check("a metadata-only push is unchanged", unchanged is True, reason)
            check("the push decision names the before commit", "push" in reason, reason)

            # Negative control 3: a guard that always returns false fails the previous case; this one
            # is the complementary direction - a source-changing push must build.
            changed, reason = guard.decide(work, source, knowledge, {"source_digest": base_digest,
                                                                     "digest": ZERO_SHA}, binding)
            check("a source-changing push builds", changed is False, reason)

            # Fallback: no usable `before` (new branch / force push) compares HEAD with the binding's
            # SOURCE digest. The composite digest here is deliberately different; a guard that mixed
            # the two fields - the defect TRIG-01 shipped with - returns False and fails this case.
            fallback_unchanged, fallback_reason = guard.decide(
                work, metadata, ZERO_SHA, {"source_digest": metadata_digest, "digest": "1" * 64}, binding)
            check("the fallback compares the source digest, not the composite one",
                  fallback_unchanged is True, fallback_reason)
            check("the fallback says it fell back", "fallback" in fallback_reason, fallback_reason)

            fallback_changed, fallback_reason = guard.decide(
                work, metadata, ZERO_SHA, {"source_digest": base_digest, "digest": metadata_digest}, binding)
            check("the fallback still builds when the source digest moved",
                  fallback_changed is False, fallback_reason)

            # A `before` that is not in the checkout takes the same fallback path.
            missing, missing_reason = guard.decide(
                work, metadata, "f" * 40, {"source_digest": metadata_digest, "digest": ZERO_SHA}, binding)
            check("an unreachable before falls back to the binding",
                  missing is True and "fallback" in missing_reason, missing_reason)

            # CLI contract: the workflow runs exactly this command and reads `unchanged=` from stdout.
            binding_path = os.path.join(work, "release", "android-libbox-binding.json")
            write(binding_path,
                  '{"build_inputs": {"digest": "%s", "source_digest": "%s"}}\n'
                  % (ZERO_SHA, metadata_digest))
            result = subprocess.run(
                (sys.executable, os.path.join(root, "scripts", "ci", "android-core-guard.py"),
                 "decide", "--root", work, "--head", "HEAD", "--before", ZERO_SHA,
                 "--binding-script", os.path.join(root, "scripts", "ci", "android-libbox-binding.py")),
                capture_output=True, text=True, encoding="utf-8", errors="replace")
            check("the guard CLI exits 0", result.returncode == 0, result.stderr.strip())
            check("the guard CLI prints unchanged=true",
                  "unchanged=true" in result.stdout, result.stdout.strip())

    # ---------------------------------------------------------------------------------------------
    # E05 workflow shape. The preflight job must stay cheap and come first; the expensive producer
    # byte verification must stay intact behind `bound == 'true'`, and the selector coverage graph
    # may only be skipped on a proof that the preflight job classified as valid.
    # ---------------------------------------------------------------------------------------------
    binding_workflow = os.path.join(root, ".github", "workflows", "android-libbox-binding.yml")
    with open(binding_workflow, encoding="utf-8") as handle:
        workflow = yaml.safe_load(handle.read())
    jobs = workflow.get("jobs") or {}
    preflight = jobs.get("preflight") or {}
    full_job = jobs.get("binding") or {}
    preflight_steps = preflight.get("steps") or []
    full_steps = full_job.get("steps") or []
    preflight_body = "\n".join(str(step.get("run") or "") for step in preflight_steps)
    full_body = "\n".join(str(step.get("run") or "") for step in full_steps)
    check("binding workflow has a cheap preflight job that needs no job",
          bool(preflight) and not preflight.get("needs"), str(preflight.get("needs")))
    check("preflight runs the binding classifier",
          "android-libbox-binding.py preflight" in preflight_body)
    check("preflight runs both the selftest and the status/proof/rebind fixture",
          "android-libbox-binding.py selftest" in preflight_body
          and "check-android-client-libbox-lock.py --selftest" in preflight_body
          and "test-android-binding-preflight.py" in preflight_body)
    check("preflight downloads no producer artifact",
          "gh run download" not in preflight_body)
    check("preflight asks the classifier to verify the recorded selector proof's run evidence",
          "--check-evidence" in preflight_body)
    check("preflight resolves no Go dependency graph",
          "go list" not in preflight_body and "go run" not in preflight_body)
    check("preflight publishes status, bound and selector_proof outputs",
          {"status", "bound", "selector_proof"} <= set(preflight.get("outputs") or {}),
          str(preflight.get("outputs")))
    check("full producer verification is gated on preflight bound == 'true'",
          full_job.get("needs") == "preflight"
          and "needs.preflight.outputs.bound == 'true'" in str(full_job.get("if")),
          "%r %r" % (full_job.get("needs"), full_job.get("if")))
    check("full job still downloads the frozen producer records and payloads",
          "gh run download" in full_body and "--pattern 'android-core-arm64*'" in full_body)
    check("full job still verifies the primary chain on the producer's own bytes",
          "android-libbox-binding.py verify" in full_body
          and "--manifest" in full_body and "--expected-producer" in full_body)
    check("full job still verifies the additional ABI records and payloads",
          "android_libbox_binding_abi.py" in full_body and "--payload" in full_body)
    check("full job still cross-checks the client lock against the manifest",
          "check-android-client-libbox-lock.py" in full_body)
    check("full job enables the Go module/build cache before its optional graph step",
          any(str(step.get("uses") or "").startswith("actions/setup-go@") for step in full_steps)
          and "cache: true" in open(binding_workflow, encoding="utf-8").read())
    cover_steps = [step for step in full_steps
                   if str(step.get("name")) == "Every resolved dependency file is inside the hashed input set"]
    check("the expensive covers step is conditional on a non-valid selector proof",
          len(cover_steps) == 1
          and cover_steps[0].get("if") == "needs.preflight.outputs.selector_proof != 'true'",
          str([step.get("if") for step in cover_steps]))
    proof_steps = [step for step in full_steps
                   if str(step.get("name")) == "Reuse the selector coverage proof recorded for this tree"]
    check("the proof-reuse alternative is declared with the complementary condition",
          len(proof_steps) == 1
          and proof_steps[0].get("if") == "needs.preflight.outputs.selector_proof == 'true'"
          and "gh run download" not in str(proof_steps[0].get("run") or ""))
    covers_body = str(cover_steps[0].get("run") or "") if cover_steps else ""
    check("the covers step emits the selector proof only after both profiles pass covers",
          "android-libbox-binding.py selector-proof" in covers_body
          and "--require-native --require-embed" in covers_body
          and "--out selector-proof.json" in covers_body
          and "GITHUB_RUN_ID" in covers_body and "GITHUB_RUN_ATTEMPT" in covers_body
          and "GITHUB_REPOSITORY" in covers_body)
    uploads = [step for step in full_steps
               if str(step.get("uses") or "").startswith("actions/upload-artifact")
               and str((step.get("with") or {}).get("name") or "").startswith("android-selector-proof-")]
    check("the emitted proof is uploaded as a candidate-keyed artifact",
          len(uploads) == 1
          and str((uploads[0].get("with") or {}).get("path")) == "selector-proof.json"
          and str((uploads[0].get("with") or {}).get("if-no-files-found")) == "error",
          str([(step.get("with") or {}).get("name") for step in uploads]))
    triggers = workflow.get("on") or workflow.get(True) or {}
    dispatch = (triggers.get("workflow_dispatch") or {}).get("inputs") or {}
    check("a manual binding dispatch is strict about pending-production by default",
          (dispatch.get("require_bound") or {}).get("type") == "boolean"
          and (dispatch.get("require_bound") or {}).get("default") is True,
          str(dispatch.get("require_bound")))

    print()
    if failures:
        print("REFUSED: %d case(s) failed" % len(failures))
        return 1
    print("PASS: the fingerprint covers both compositions and the push guard's negative controls")
    return 0


if __name__ == "__main__":
    sys.exit(main())
