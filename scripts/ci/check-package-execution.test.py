#!/usr/bin/env python3
"""The self-test for check-package-execution.py.

A gate that cannot be shown to fail is not a gate. These cases run the real script against synthetic
workflows and package lists, so every branch (covered, new gap, baselined gap, compile-only line,
shell continuation) is exercised in the same process that CI uses.

    python3 scripts/ci/check-package-execution.test.py
"""

import os
import shutil
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "check-package-execution.py")
REPO_ROOT = os.path.dirname(os.path.dirname(HERE))

PACKAGES = "./covered\n./new\n./joined\n"

# The packages that Verify run 51472324680 reported as newly uncovered after the Darwin unit
# commands moved behind `darwin-unit-reuse.py run-unit`. They are the real regression witness;
# `./common/windivert` was already the one accepted baseline gap and is deliberately not here.
DARWIN_UNIT_EXECUTED_PACKAGES = """\
./experimental/clashmode
./protocol/bridge
./protocol/group
./protocol/hysteria
./protocol/ikev2
./protocol/mixed
./protocol/naive/quic
./protocol/redirect
./protocol/snell
./protocol/socks
./protocol/ssh
./protocol/sstp
./protocol/trojan
./protocol/vless
./protocol/vless/encryption
./protocol/vmess
./service/api
./service/ccm
./service/origin_ca
./service/powerreport
./transport/trojan
./transport/v2raygrpc
./transport/v2raygrpclite
./transport/v2rayhttp
./transport/v2rayhttpupgrade
./transport/v2raywebsocket
"""


def write(directory: str, name: str, content: str) -> str:
    path = os.path.join(directory, name)
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(content)
    return path


def run(workflows: str, packages: str, baseline: str | None = None,
        extra: list[str] | None = None) -> tuple[int, str]:
    command = [sys.executable, SCRIPT, "--workflows", workflows, "--packages", packages]
    if baseline is not None:
        command += ["--baseline", baseline]
    if extra:
        command += extra
    result = subprocess.run(command, capture_output=True, text=True)
    return result.returncode, result.stdout + result.stderr


def main() -> int:
    failures = []
    with tempfile.TemporaryDirectory() as scratch:
        workflows = os.path.join(scratch, "workflows")
        os.makedirs(workflows)
        packages = write(scratch, "packages.txt", PACKAGES)

        # A workflow that runs one package, plus a compile-only `./...` line and a continued command
        # whose package list is on the next line.
        write(workflows, "a.yml", """jobs:
  test:
    steps:
      - run: go test -count=1 ./covered
      - run: go test -run '^$' ./...
      - run: |
          go test -count=1 \\
            ./joined
""")

        code, output = run(workflows, packages)
        if code != 0 or "./covered" in output or "./joined" in output:
            failures.append("a covered package (or a continued one) was reported as uncovered:\n" + output)
        if "./new" not in output:
            failures.append("the uncovered package was not reported:\n" + output)

        # Compile-only must not count: `./new` must still be uncovered even though `./...` appears.
        if "packages with tests that no workflow runs: 1" not in output:
            failures.append("the compile-only `./...` line was counted as execution:\n" + output)

        baseline = write(scratch, "baseline.txt", "./new\n")
        code, output = run(workflows, packages, baseline)
        if code != 0:
            failures.append("a baselined gap must pass, got exit %d:\n%s" % (code, output))

        baseline = write(scratch, "baseline-missing.txt", "./somewhere-else\n")
        code, output = run(workflows, packages, baseline)
        if code != 1:
            failures.append("a NEW gap must fail with exit 1, got %d:\n%s" % (code, output))
        if "./new" not in output:
            failures.append("the failure must name the new gap:\n" + output)

        # A baseline entry that became covered is reported for pruning, but is not a failure.
        baseline = write(scratch, "baseline-stale.txt", "./new\n./covered\n")
        code, output = run(workflows, packages, baseline)
        if code != 0 or "prune" not in output:
            failures.append("a stale baseline entry must be reported and not fail:\n" + output)

        # Nested modules: `go list ./...` and a root-level `go test ./...` cannot see them, so the
        # census has to report each one on its own. These fixtures are the filesystem equivalent of
        # `test/`, `test/jiejie/reference/` and `scripts/perf/`: one executed from inside, one only
        # vetted, one invisible to every workflow line.
        nested_root = os.path.join(scratch, "nested-root")
        for module, content in {
            "deep": "package deep\n",
            "vetonly": "package vetonly\n",
            "executed": "package executed\n",
        }.items():
            os.makedirs(os.path.join(nested_root, module))
            write(os.path.join(nested_root, module), "x_test.go", content)
        nested_list = write(scratch, "nested-modules.txt", "deep\nvetonly\nexecuted\n")
        write(workflows, "nested.yml", """jobs:
  test:
    steps:
      - run: |
          cd executed
          go test ./...
      - run: |
          cd vetonly
          go vet ./...
""")
        nested_extra = ["--root", nested_root, "--nested-modules", nested_list]

        code, output = run(workflows, packages, extra=nested_extra)
        if code != 0:
            failures.append("the nested report mode must not fail without a baseline, got %d:\n%s" % (code, output))
        for expected in ("deep", "UNCOVERED", "vetonly", "VET_ONLY", "executed", "EXECUTED"):
            if expected not in output:
                failures.append("the nested module report did not name %r:\n%s" % (expected, output))

        # An accepted nested gap must be baselined as `nested:<path>`; then the gate passes with a
        # visible warning rather than hiding it.
        baseline = write(scratch, "baseline-nested.txt", "./new\nnested:deep\n")
        code, output = run(workflows, packages, baseline, nested_extra)
        if code != 0:
            failures.append("a baselined nested module must pass, got exit %d:\n%s" % (code, output))
        if "UNCOVERED" not in output or "WARN" not in output:
            failures.append("a baselined nested module must still be reported visibly:\n" + output)

        # A NEW nested module with no execution coverage must fail and name itself.
        baseline = write(scratch, "baseline-no-nested.txt", "./new\n")
        code, output = run(workflows, packages, baseline, nested_extra)
        if code != 1:
            failures.append("a new nested module with no go test coverage must fail with exit 1, got %d:\n%s"
                            % (code, output))
        if "deep" not in output:
            failures.append("the nested-module failure must name the module:\n" + output)

        # `--strict-nested` escalates the vet-only warning: type-checking is not execution.
        baseline = write(scratch, "baseline-strict-nested.txt", "./new\nnested:deep\n")
        code, output = run(workflows, packages, baseline, nested_extra + ["--strict-nested"])
        if code != 1 or "vetonly" not in output:
            failures.append("--strict-nested must fail a vet-only nested module, got exit %d:\n%s"
                            % (code, output))

        # A baselined nested entry that is now executed is reported for pruning.
        baseline = write(scratch, "baseline-nested-stale.txt", "./new\nnested:deep\nnested:executed\n")
        code, output = run(workflows, packages, baseline, nested_extra)
        if code != 0 or "nested:executed" not in output:
            failures.append("a stale nested baseline entry must be reported and not fail:\n" + output)

        # Build-tag vacuity: a `go test` line that matches a package but passes none of the tags its
        # test files require compiles the package and runs nothing, and exits 0. The census must fail
        # it and must NOT fail the cases that only look similar:
        #   control      tag-off control with a matching line that passes the tag and one that does
        #                not: the package IS executed, so it is not a gap;
        #   platformonly `//go:build windows`: undecidable on this host, never a gap;
        #   racetagged   `//go:build race`: a Go toolchain tag, undecidable here, never a gap;
        #   gotagged     `//go:build go1.27`: a Go release tag, undecidable here, never a gap;
        #   unresolvable its only line's tags come from a `go run` generator: unknown, not a guess;
        #   fromenv      tags come from `$(cat "$TAGS_FILE")` with the file named in `env:`: resolvable,
        #                so it IS executed;
        #   negated      `//go:build !with_audit_unused_tag`: a repository tag the line does not pass,
        #                so the suite DOES compile - negation must not be mistaken for vacuity;
        #   customtag    `//go:build with_audit_unused_tag`: a repository tag NO line passes, so the
        #                package is provably vacuous even though no profile file declares the tag;
        #   combined     `//go:build with_audit_unused_tag && windows`: the repository half is
        #                definitely false, which settles the conjunction even though the platform half
        #                is undecidable.
        tag_root = os.path.join(scratch, "tag-root")
        os.makedirs(os.path.join(tag_root, "release"))
        write(os.path.join(tag_root, "release"), "DEFAULT_BUILD_TAGS_OTHERS", "with_utls,with_quic\n")
        for package, test_files in {
            "tagged": {"tagged_test.go": "//go:build with_utls\n\npackage tagged\n"},
            "control": {
                "off_test.go": "//go:build !with_utls\n\npackage control\n",
                "on_test.go": "//go:build with_utls\n\npackage control\n",
            },
            "platformonly": {"windows_test.go": "//go:build windows\n\npackage platformonly\n"},
            "racetagged": {"race_test.go": "//go:build race\n\npackage racetagged\n"},
            "gotagged": {"go_test.go": "//go:build go1.27\n\npackage gotagged\n"},
            "unresolvable": {"generated_test.go": "//go:build with_utls\n\npackage unresolvable\n"},
            "fromenv": {"env_test.go": "//go:build with_utls\n\npackage fromenv\n"},
            "negated": {"negated_test.go": "//go:build !with_audit_unused_tag\n\npackage negated\n"},
            "customtag": {"custom_test.go": "//go:build with_audit_unused_tag\n\npackage customtag\n"},
            "combined": {"combined_test.go": "//go:build with_audit_unused_tag && windows\n\npackage combined\n"},
        }.items():
            os.makedirs(os.path.join(tag_root, package))
            for name, content in test_files.items():
                write(os.path.join(tag_root, package), name, content)
        write(scratch, "vacuity-packages.txt",
              "./tagged\n./control\n./platformonly\n./racetagged\n./gotagged\n./unresolvable\n./fromenv\n"
              "./negated\n./customtag\n./combined\n")
        vacuity_workflows = os.path.join(scratch, "vacuity-workflows")
        os.makedirs(vacuity_workflows)
        write(vacuity_workflows, "vacuity.yml", """jobs:
  test:
    steps:
      - run: go test -count=1 ./tagged
      - run: |
          TAGS="$(cat release/DEFAULT_BUILD_TAGS_OTHERS)"
          go test -count=1 -tags "$TAGS" ./control
      - run: go test -count=1 -tags "with_utls" ./control
      - run: go test -count=1 ./platformonly
      - run: go test -count=1 ./racetagged
      - run: go test -count=1 ./gotagged
      - run: go test -count=1 -tags "$(go run ./cmd/internal/appletags -print)" ./unresolvable
      - env:
          TAGS_FILE: release/DEFAULT_BUILD_TAGS_OTHERS
        run: go test -count=1 -tags "$(cat "$TAGS_FILE")" ./fromenv
      - run: go test -count=1 ./negated
      - run: go test -count=1 ./customtag
      - run: go test -count=1 ./combined
""")
        vacuity_packages = os.path.join(scratch, "vacuity-packages.txt")

        code, output = run(vacuity_workflows, vacuity_packages, extra=["--root", tag_root])
        if code != 1:
            failures.append("a package whose only runner excludes every test file must fail, got %d:\n%s"
                            % (code, output))
        for expected in ("./tagged", "./customtag", "./combined"):
            if expected not in output or "executed by a workflow line whose build tags exclude" not in output:
                failures.append("the vacuity failure must name %s and the cause:\n%s" % (expected, output))
        vacuous_section = output.split("packages a workflow matches but cannot execute")
        vacuous_listing = vacuous_section[1].split("nested modules")[0] if len(vacuous_section) > 1 else ""
        for innocent in ("./control", "./platformonly", "./racetagged", "./gotagged", "./unresolvable",
                         "./fromenv", "./negated"):
            if "  " + innocent in vacuous_listing:
                failures.append("%s was reported vacuous although a runner can execute it or the tag is "
                                "undecidable:\n%s" % (innocent, output))

        # Passing the tag (or keeping the undecidable platform half) must clear the red control: the
        # census follows the workflow line rather than a hard-coded package list.
        write(vacuity_workflows, "vacuity.yml", """jobs:
  test:
    steps:
      - run: go test -count=1 -tags "with_utls" ./tagged
      - run: |
          TAGS="$(cat release/DEFAULT_BUILD_TAGS_OTHERS)"
          go test -count=1 -tags "$TAGS" ./control
      - run: go test -count=1 ./platformonly
      - run: go test -count=1 ./racetagged
      - run: go test -count=1 ./gotagged
      - run: go test -count=1 -tags "$(go run ./cmd/internal/appletags -print)" ./unresolvable
      - env:
          TAGS_FILE: release/DEFAULT_BUILD_TAGS_OTHERS
        run: go test -count=1 -tags "$(cat "$TAGS_FILE")" ./fromenv
      - run: go test -count=1 ./negated
      - run: go test -count=1 -tags "with_audit_unused_tag" ./customtag
      - run: go test -count=1 -tags "with_audit_unused_tag" ./combined
""")
        code, output = run(vacuity_workflows, vacuity_packages, extra=["--root", tag_root])
        if code != 0 or "cannot execute" not in output or "  ./tagged" in output.split("cannot execute")[1]:
            failures.append("a package given a runner with its tag must stop being vacuous, got %d:\n%s"
                            % (code, output))
        if "  ./customtag" in output.split("cannot execute")[1] or "  ./combined" in output.split("cannot execute")[1]:
            failures.append("a repository tag passed on the line must clear the control for ./customtag and "
                            "./combined:\n%s" % output)

        # Darwin's release unit command moved into darwin-unit-reuse.py run-unit. The census must
        # import the same expected_contract() (packages + tags) when the real workflows invoke that
        # exact helper entry point. This is the actual regression list from Verify run 51472324680.
        helper_packages = write(scratch, "helper-packages.txt", DARWIN_UNIT_EXECUTED_PACKAGES)
        helper_empty_baseline = write(scratch, "helper-empty-baseline.txt", "")
        real_workflows = os.path.join(REPO_ROOT, ".github", "workflows")
        code, output = run(real_workflows, helper_packages, helper_empty_baseline)
        if code != 0 or "packages with tests that no workflow runs: 0 of 26" not in output:
            failures.append("the real native/client workflows did not credit the shared Darwin unit "
                            "contract packages (%d):\n%s" % (code, output))
        if "cannot execute" in output and "cannot execute (build tags exclude every test file): 0" not in output:
            failures.append("a package executed through the Darwin helper was reported vacuous:\n" + output)

        # Synthetic root/workflow controls: a helper that drops one real package must lose coverage
        # for that package, and a workflow that does not invoke the exact helper entry point must
        # leave all packages uncovered. These deliberately do not weaken or extend the baseline.
        helper_src = os.path.join(HERE, "darwin-unit-reuse.py")
        tags_src = os.path.join(REPO_ROOT, "release", "DEFAULT_BUILD_TAGS")
        darwin_root = os.path.join(scratch, "darwin-root")
        os.makedirs(os.path.join(darwin_root, "scripts", "ci"))
        os.makedirs(os.path.join(darwin_root, "release"))
        shutil.copyfile(helper_src, os.path.join(darwin_root, "scripts", "ci", "darwin-unit-reuse.py"))
        shutil.copyfile(tags_src, os.path.join(darwin_root, "release", "DEFAULT_BUILD_TAGS"))
        real_helper_workflows = os.path.join(scratch, "real-helper-workflows")
        os.makedirs(real_helper_workflows)
        write(real_helper_workflows, "helper.yml", """jobs:
  test:
    steps:
      - run: python3 scripts/ci/darwin-unit-reuse.py run-unit
""")
        code, output = run(real_helper_workflows, helper_packages, helper_empty_baseline,
                           extra=["--root", darwin_root])
        if code != 0 or "packages with tests that no workflow runs: 0 of 26" not in output:
            failures.append("the helper invocation did not credit its shared contract packages:\n" + output)

        no_helper_workflows = os.path.join(scratch, "no-helper-workflows")
        os.makedirs(no_helper_workflows)
        write(no_helper_workflows, "nothing.yml", """jobs:
  test:
    steps:
      - run: echo no Darwin unit helper is invoked here
""")
        code, output = run(no_helper_workflows, helper_packages, helper_empty_baseline)
        if code != 1 or "./protocol/group" not in output:
            failures.append("missing Darwin helper invocation must leave its packages uncovered, got %d:\n%s"
                            % (code, output))

        dropped_root = os.path.join(scratch, "darwin-root-dropped-package")
        shutil.copytree(darwin_root, dropped_root)
        dropped_helper = os.path.join(dropped_root, "scripts", "ci", "darwin-unit-reuse.py")
        original_helper = open(dropped_helper, "r", encoding="utf-8").read()
        changed_helper = original_helper.replace('    "./experimental/clashmode",\n', "", 1)
        if changed_helper == original_helper:
            failures.append("could not build the helper-dropped-package fixture")
        else:
            write(os.path.dirname(dropped_helper), "darwin-unit-reuse.py", changed_helper)
        code, output = run(real_helper_workflows, helper_packages, helper_empty_baseline,
                           extra=["--root", dropped_root])
        if code != 1 or "./experimental/clashmode" not in output:
            failures.append("a package removed from the shared helper contract must be uncovered, got %d:\n%s"
                            % (code, output))

    if failures:
        for failure in failures:
            print("FAIL: " + failure, file=sys.stderr)
        return 1
    print("PASS: the package-execution gate catches a new gap, ignores compile-only lines, joins "
          "continuations, ratchets on its baseline, reports nested modules instead of ignoring them, "
          "and fails a package whose matched `go test` line excludes every test file by build tag")
    return 0


if __name__ == "__main__":
    sys.exit(main())
