#!/usr/bin/env python3
"""Report packages that have tests but are executed by no workflow.

Why this exists: this repository has a lot of test files and a lot of workflows, and the two sets are
not the same. Three defects in the 2026-11 audit were found by *running* a suite that no job ran
(`e2e`, `protocol/*`, `service/oomkiller`'s guard test); in each case the test existed, was green when
run by hand, and would have caught the bug before a release. A gate that names the gap is cheaper than
remembering to look.

Granularity: "executed" means some workflow line runs `go test` with a pattern that matches the
package. `go test -run '^$' ./...` is COMPILE ONLY and deliberately does not count, because that is the
exact line that made the gap invisible in the first place.

# Nested modules: the structural blind spot this gate used to have

`go list ./...` does not descend into a directory that has its own `go.mod`, and neither does a
workflow's `go test ./...` run from the repository root. A nested module can therefore hold any number
of tests that NO line of ANY workflow even type-checks, while the package census above reports a clean
number: it cannot see them. That is not hypothetical here - `test/`, `test/jiejie/reference/` and
`scripts/perf/` are three such modules, and the 143 `go test` package patterns in this repository cover
none of them from the root.

So the census now walks the `go.mod` files under the root and reports every nested module explicitly:

    EXECUTED   some workflow runs `go test` with a pattern that covers at least one of its test
               directories (partial execution is reported as PARTIAL, with the uncovered directories
               counted).
    VET_ONLY   no `go test` runs it, but a `go vet` does. Vet type-checks the test files and links
               nothing; it is a visible status, not evidence that anything ran.
    UNCOVERED  neither. This is the "structurally invisible" state the gate exists to prevent.

Verdict policy, and why it is not all-or-nothing:

  * UNCOVERED fails the gate unless the module is named in the baseline as `nested:<path>` with a
    reason. A new nested module therefore cannot appear silently, and an accepted gap has to be
    written down where reviewers see it (this is the same ratchet as the package list).
  * VET_ONLY is a WARN, not a failure, by default. The one module in that state today (`test/`) is
    documented as not runnable on the Linux release runner because the module's TestMain trips a
    pre-existing systemd-resolved DBus goroutine leak (`verify.yml` carries the measurement). Turning
    that into a hard failure would either block every push or be switched off, and a gate that is
    switched off is worse than a visible warning. `--strict-nested` escalates WARN to FAIL for teams
    that want the stronger ratchet.
  * UNKNOWN (a module found but not readable) is a failure: "I could not look" must not read the same
    as "I looked and it was fine".

Usage:
    check-package-execution.py --list                    # print the uncovered packages and nested modules
    check-package-execution.py --baseline FILE           # fail if a NEW uncovered package/module appears
    check-package-execution.py --workflows DIR --packages FILE   # for the self-test
    check-package-execution.py --nested-modules FILE     # explicit nested set (self-test; disables discovery)

Exit codes: 0 ok, 1 a new uncovered package/nested module (or a bad baseline), 2 usage error.
"""

import argparse
import glob
import os
import posixpath
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
MODULE = "github.com/sagernet/sing-box"

# `go test` with this run expression builds the test binary and runs nothing. It must not count as
# execution; see the module docstring.
COMPILE_ONLY = re.compile(r"-run[= ]['\"]?\^?\$['\"]?")

# Directories that never contain a module this gate must report: VCS metadata, dependency caches, and
# the client submodules (their Go code, if any, is not part of the kernel's test surface).
NESTED_SKIP_DIRS = {".git", "node_modules", "vendor", "clients", "testdata"}


def packages_with_tests(root: str = ROOT) -> list[str]:
    """Every package under the module that has tests, as `./path` (or `./`)."""
    try:
        result = subprocess.run(
            ["go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./..."],
            cwd=root,
            capture_output=True,
            text=True,
        )
    except FileNotFoundError:
        print("FAIL: `go` is not on PATH; this gate needs the toolchain to enumerate packages", file=sys.stderr)
        sys.exit(2)
    if result.returncode != 0:
        print("FAIL: `go list` exited %d:\n%s" % (result.returncode, result.stderr), file=sys.stderr)
        sys.exit(2)
    out = result.stdout
    packages = []
    for line in out.splitlines():
        line = line.strip()
        if not line:
            continue
        if not line.startswith(MODULE):
            continue
        relative = line[len(MODULE):]
        packages.append("./" if relative == "" else "." + relative)
    return sorted(set(packages))


def discover_nested_modules(root: str) -> list[str]:
    """Every directory under root (not root itself) that carries a go.mod, as a posix rel path."""
    modules = []
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = sorted(
            name for name in dirnames if name not in NESTED_SKIP_DIRS and not name.startswith(".")
        )
        if os.path.abspath(dirpath) == os.path.abspath(root):
            continue
        if "go.mod" in filenames:
            modules.append(os.path.relpath(dirpath, root).replace(os.sep, "/"))
    return sorted(modules)


def read_nested_modules(path: str) -> list[str]:
    with open(path, "r", encoding="utf-8") as handle:
        return sorted({line.strip().replace("\\", "/") for line in handle if line.strip()})


def nested_test_directories(root: str, module: str) -> dict[str, int]:
    """The directories of one nested module that carry `_test.go` files, and how many each has.

    Filesystem-based on purpose: `go list` inside a nested module needs its dependency graph to
    resolve, which is exactly the toolchain work a census should not depend on, and a module whose
    metadata is broken must still be *reported* rather than skipped.
    """
    base = os.path.join(root, *module.split("/"))
    directories: dict[str, int] = {}
    for dirpath, dirnames, filenames in os.walk(base):
        dirnames[:] = sorted(
            name for name in dirnames if name not in NESTED_SKIP_DIRS and not name.startswith(".")
        )
        # A module nested inside this one owns its own tests; counting them here would attribute
        # them to the outer module and hide the inner one from its own row.
        if os.path.abspath(dirpath) != os.path.abspath(base) and "go.mod" in filenames:
            dirnames[:] = []
            continue
        test_files = [name for name in filenames if name.endswith("_test.go")]
        if test_files:
            relative = os.path.relpath(dirpath, root).replace(os.sep, "/")
            directories[relative] = len(test_files)
    return directories


def workflow_shell_commands(workflows_dir: str) -> list[tuple[str, str]]:
    """Every logical shell line of every workflow, with the directory it would run in.

    Returns `(working_directory, line)` pairs. The working directory is assembled from the step's
    `working-directory:` and the `cd` lines that precede the line inside the same `run:` block,
    because a nested module is only executed when the command runs FROM INSIDE it: a
    `go test ./test/...` line at the repository root resolves the nested module as "outside the main
    module" and runs nothing.

    Shell continuations are joined first: a `go test ... \\` followed by its package list on the next
    line is one command, and a line-based reader misses every package it runs. That false negative was
    visible in the first run of this script (`./transport/v2rayhttp` reported as uncovered although a
    race step runs it).
    """
    commands = []

    def clean_directory(value: str) -> str:
        value = value.strip().strip("'\"")
        if not value or value in (".", "./"):
            return ""
        if value.startswith("./"):
            value = value[2:]
        normalised = posixpath.normpath(value)
        return "" if normalised in (".", "") else normalised

    for path in sorted(glob.glob(os.path.join(workflows_dir, "*.yml")) + glob.glob(os.path.join(workflows_dir, "*.yaml"))):
        with open(path, "r", encoding="utf-8") as handle:
            lines = handle.read().splitlines()
        logical = []
        pending = ""
        for raw in lines:
            line = raw.strip()
            if not line or line.startswith("#"):
                continue
            if line.endswith("\\"):
                pending += line[:-1].strip() + " "
                continue
            logical.append((pending + line).strip())
            pending = ""
        if pending:
            logical.append(pending.strip())

        step_directory = ""
        run_directory = ""
        for line in logical:
            if line.startswith("- "):
                step_directory = ""
                run_directory = ""
                line = line[2:].lstrip()
            directory_match = re.match(r"working-directory:\s*(.+)$", line)
            if directory_match:
                step_directory = clean_directory(directory_match.group(1))
                continue
            if line.startswith("run:"):
                run_directory = ""
                rest = line[len("run:"):].strip()
                if rest in ("", "|", ">", "|-", ">-", "|+", ">+"):
                    continue
                line = rest
            # `cd <dir>` (possibly inside a subshell or an `&&` chain) changes the directory for the
            # lines that follow it in the same run block. The parenthesised form `( cd X` and the
            # one-line form `cd X && go test ...` are both handled; after the `cd` the rest of the
            # line is still processed, so a command on the same line is not lost.
            cd_match = re.search(r"(?:^|[(;&|]\s*)cd\s+([^'\"\s;&|)]+)", line)
            if cd_match:
                target = cd_match.group(1)
                if target not in ("$", "-", "~"):
                    run_directory = clean_directory(target)
                line = line[cd_match.end():].lstrip()
                if line.startswith(("&&", "||", ";", ")")):
                    line = line[2:].lstrip()
                if not line:
                    continue
            directory = posixpath.join(step_directory, run_directory).strip("/") if run_directory else step_directory
            commands.append((directory, line))
    return commands


def workflow_commands(workflows_dir: str) -> list[tuple[str, str]]:
    """The `go test` lines: executed packages, compile-only lines excluded."""
    return [(directory, line) for directory, line in workflow_shell_commands(workflows_dir)
            if "go test" in line and not COMPILE_ONLY.search(line)]


def vet_commands(workflows_dir: str) -> list[tuple[str, str]]:
    """The `go vet` lines. Vet type-checks test files and links nothing: never execution."""
    return [(directory, line) for directory, line in workflow_shell_commands(workflows_dir) if "go vet" in line]


def patterns_in(command: str) -> list[str]:
    """The package arguments of one `go test` line.

    The arguments are the tokens after `go test` that look like package patterns (start with `./`, a
    module path, or `.`). Flags and their values are skipped; a value that looks like a path after a
    flag is only kept when it is a package pattern the caller meant (the heuristics are deliberately
    narrow, and an over-narrow list only means a package is reported as uncovered, which is the safe
    direction for a gate).
    """
    tokens = command.split()
    try:
        index = tokens.index("test")
    except ValueError:
        return []
    patterns = []
    for token in tokens[index + 1:]:
        token = token.strip("'\"")
        if token.startswith("-"):
            continue
        if token in ("&&", "||", "|", ";"):
            break
        if token.startswith("./") or token == "." or token.startswith(MODULE):
            patterns.append(token)
        elif "/" in token and not token.startswith("/") and re.match(r"^[A-Za-z0-9_.\-/]+$", token) is not None:
            # A relative package pattern such as `dns/...` (no leading `./`).
            patterns.append("./" + token)
    return patterns


def uncovered(packages: list[str], commands: list[tuple[str, str]]) -> list[str]:
    """Root-module packages no workflow executes.

    Directory-aware: a `go test ./...` that runs after `cd test` executes the NESTED module's
    packages, not the root module's. Treating the pattern as if it ran at the root was a false
    negative once the directory context was available (and is precisely the confusion that made
    nested modules invisible in the first place).
    """
    targets = []
    for directory, command in commands:
        for pattern in patterns_in(command):
            targets.append(repo_target(pattern, directory))
    result = []
    for package in packages:
        package_directory = "." if package == "./" else package[2:] if package.startswith("./") else package
        if not any(target_covers(target, package_directory) for target in targets):
            result.append(package)
    return result


def repo_target(pattern: str, directory: str) -> str:
    """Resolve one package pattern against the directory the command runs in.

    Returns either `<repo-relative subtree>/...` for a `...` pattern or the exact repo-relative
    directory. Both the working directory and the pattern are posix and relative to the repository
    root, so a nested module's directories can be compared with them directly.
    """
    if pattern.startswith(MODULE):
        pattern = "." + pattern[len(MODULE):]
    directory = directory.strip("/")
    if pattern == "./...":
        prefix = directory
        return (prefix + "/...") if prefix else "./..."
    if pattern.endswith("/..."):
        prefix = pattern[: -len("/...")]
        if prefix in (".", "./"):
            prefix = ""
        combined = posixpath.join(directory, prefix) if prefix else directory
        combined = posixpath.normpath(combined) if combined else "."
        return (combined + "/...") if combined != "." else "./..."
    if pattern == ".":
        return directory if directory else "."
    if pattern.startswith("./"):
        pattern = pattern[2:]
    combined = posixpath.normpath(posixpath.join(directory, pattern)) if directory else posixpath.normpath(pattern)
    return combined


def target_covers(target: str, directory: str) -> bool:
    if target == "./...":
        return True
    if target.endswith("/..."):
        prefix = target[: -len("/...")]
        return directory == prefix or directory.startswith(prefix + "/")
    return directory == target


def nested_status(root: str, module: str, test_commands: list[tuple[str, str]], vet_commands_list: list[tuple[str, str]]) -> dict:
    """The execution/vet status of one nested module, and the test directories nothing reaches."""
    directories = nested_test_directories(root, module)
    stat = {
        "module": module,
        "test_files": sum(directories.values()),
        "directories": sorted(directories),
        "executed": [],
        "vet": [],
        "unknown": "",
    }
    if not os.path.isdir(os.path.join(root, *module.split("/"))):
        stat["unknown"] = "the module directory could not be read"
        stat["status"] = "UNKNOWN"
        return stat
    for directory, command in test_commands:
        in_module = directory == module or directory.startswith(module + "/")
        if not in_module:
            continue
        for pattern in patterns_in(command):
            target = repo_target(pattern, directory)
            for test_directory in stat["directories"]:
                if target_covers(target, test_directory) and test_directory not in stat["executed"]:
                    stat["executed"].append(test_directory)
    for directory, command in vet_commands_list:
        in_module = directory == module or directory.startswith(module + "/")
        if not in_module:
            continue
        tokens = command.split()
        try:
            start = tokens.index("vet")
        except ValueError:
            continue
        patterns = []
        for token in tokens[start + 1:]:
            token = token.strip("'\"")
            if token.startswith("-"):
                continue
            if token.startswith("./") or token == ".":
                patterns.append(token)
        for pattern in patterns:
            target = repo_target(pattern, directory)
            for test_directory in stat["directories"]:
                if target_covers(target, test_directory) and test_directory not in stat["vet"]:
                    stat["vet"].append(test_directory)
    if not stat["directories"]:
        stat["status"] = "EMPTY"
    elif len(stat["executed"]) == len(stat["directories"]):
        stat["status"] = "EXECUTED"
    elif stat["executed"] or stat["vet"]:
        stat["status"] = "PARTIAL" if stat["executed"] else "VET_ONLY"
    else:
        stat["status"] = "UNCOVERED"
    return stat


def report_nested(stats: list[dict], strict: bool) -> tuple[list[str], list[str], list[str]]:
    """Render the nested module table; return (failures, warnings, stale_prune_hints not here)."""
    failures: list[str] = []
    warnings: list[str] = []
    if not stats:
        print("nested modules (not visible to `go list ./...` from the repository root): none found")
        return failures, warnings
    print("nested modules (not visible to `go list ./...` from the repository root): %d" % len(stats))
    for stat in stats:
        directories = len(stat["directories"])
        executed = len(stat["executed"])
        if stat["unknown"]:
            line = "  %-28s UNKNOWN  %s" % (stat["module"], stat["unknown"])
            failures.append(stat["module"])
            print(line)
            continue
        if stat["status"] == "EMPTY":
            print("  %-28s no test files" % stat["module"])
            continue
        detail = "%d/%d test directories executed" % (executed, directories)
        if stat["vet"] and executed < directories:
            detail += ", %d vet-covered" % len(stat["vet"])
        print("  %-28s %-10s %s (%d test files)" % (stat["module"], stat["status"], detail, stat["test_files"]))
        if stat["status"] == "UNCOVERED":
            warned = "no workflow runs `go test` or `go vet` inside %s, so its %d test file(s) are " \
                     "structurally invisible to the package census" % (stat["module"], stat["test_files"])
            if strict:
                failures.append(stat["module"])
                print("    FAIL: " + warned)
            else:
                warnings.append(stat["module"])
                print("    WARN: " + warned)
        elif stat["status"] == "VET_ONLY":
            message = "no workflow runs `go test` inside %s; `go vet` only type-checks its %d test " \
                      "file(s), it does not execute them" % (stat["module"], stat["test_files"])
            if strict:
                failures.append(stat["module"])
                print("    FAIL: " + message)
            else:
                warnings.append(stat["module"])
                print("    WARN: " + message)
        elif stat["status"] == "PARTIAL":
            uncovered_directories = [d for d in stat["directories"] if d not in stat["executed"]]
            print("    WARN: %d test director(ies) in %s are executed by no workflow: %s" % (
                len(uncovered_directories), stat["module"], ", ".join(uncovered_directories[:5]) +
                (" ..." if len(uncovered_directories) > 5 else "")))
            warnings.append(stat["module"])
    return failures, warnings


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--baseline", help="file of the uncovered packages that are known and accepted; "
                                           "the gate fails only when one appears that is NOT in it. Nested "
                                           "modules use a `nested:<path>` line, same ratchet.")
    parser.add_argument("--list", action="store_true", help="print the uncovered packages and exit 0")
    parser.add_argument("--workflows", default=os.path.join(ROOT, ".github", "workflows"))
    parser.add_argument("--packages", help="file with one package per line (for the self-test)")
    parser.add_argument("--root", default=ROOT, help="repository root for nested-module discovery")
    parser.add_argument("--nested-modules", help="file with one nested module path per line (self-test; "
                                                 "disables discovery under --root)")
    parser.add_argument("--strict-nested", action="store_true",
                        help="treat VET_ONLY and UNCOVERED nested modules as failures")
    args = parser.parse_args()

    if args.packages:
        with open(args.packages, "r", encoding="utf-8") as handle:
            packages = sorted({line.strip() for line in handle if line.strip()})
        nested = read_nested_modules(args.nested_modules) if args.nested_modules else []
    else:
        packages = packages_with_tests(args.root)
        nested = read_nested_modules(args.nested_modules) if args.nested_modules else discover_nested_modules(args.root)

    commands = workflow_commands(args.workflows)
    vets = vet_commands(args.workflows)
    missing = uncovered(packages, commands)
    nested_stats = [nested_status(args.root, module, commands, vets) for module in nested]

    print("packages with tests that no workflow runs: %d of %d" % (len(missing), len(packages)))
    for package in missing:
        print("  " + package)
    nested_failures, nested_warnings = report_nested(nested_stats, args.strict_nested)
    if nested_failures:
        print("FAIL: %d nested module(s) are not executed by any workflow: %s" % (
            len(nested_failures), ", ".join(nested_failures)), file=sys.stderr)

    if args.list or not args.baseline:
        if nested_warnings:
            print("WARN: %d nested module(s) are only partially executed or only type-checked: %s" % (
                len(nested_warnings), ", ".join(nested_warnings)))
        # The report modes are informational: they print the gaps and exit 0. The baseline mode below
        # is the gate. `--strict-nested` is the one escalation that also fails a report-mode run,
        # because a caller asking for strictness is not asking for a report.
        return 1 if (args.strict_nested and nested_failures) else 0

    with open(args.baseline, "r", encoding="utf-8") as handle:
        baseline_entries = {line.strip() for line in handle if line.strip() and not line.startswith("#")}
    baseline = {entry for entry in baseline_entries if not entry.startswith("nested:")}
    baseline_nested = {entry[len("nested:"):] for entry in baseline_entries if entry.startswith("nested:")}

    new_gaps = [package for package in missing if package not in baseline]
    recovered = sorted(baseline - set(missing))

    # A nested module with no execution at all is a gap of the same kind; it can be accepted only by a
    # `nested:<path>` line, so the reason lives next to it in the baseline instead of being implicit.
    new_nested_gaps = [stat["module"] for stat in nested_stats
                       if stat["status"] in ("UNCOVERED", "UNKNOWN") and stat["module"] not in baseline_nested]
    recovered_nested = sorted(baseline_nested - {stat["module"] for stat in nested_stats
                                                 if stat["status"] in ("UNCOVERED", "UNKNOWN")})

    print("packages with tests: %d" % len(packages))
    print("packages no workflow runs: %d (baseline: %d)" % (len(missing), len(baseline)))
    if recovered:
        print("no longer a gap (prune these from the baseline):")
        for package in recovered:
            print("  " + package)
    if recovered_nested:
        print("nested modules no longer a gap (prune these from the baseline):")
        for module in recovered_nested:
            print("  nested:" + module)
    if new_gaps:
        print("FAIL: these packages gained tests and no workflow runs them:", file=sys.stderr)
        for package in new_gaps:
            print("  " + package, file=sys.stderr)
        print("Add a job that runs them (or, for work that needs a device/root, an explicit line in the "
              "baseline with the reason next to it).", file=sys.stderr)
    if new_nested_gaps:
        print("FAIL: these nested modules have tests and no workflow runs them:", file=sys.stderr)
        for module in new_nested_gaps:
            print("  " + module, file=sys.stderr)
        print("`go list ./...` and `go test ./...` do not descend into a nested module, so a root-level "
              "job cannot cover it. Add a job that cds into the module and runs `go test` (or, when the "
              "suite cannot run in CI, a `nested:<path>` line in the baseline with the reason next to it).",
              file=sys.stderr)
    if new_gaps or new_nested_gaps:
        return 1
    if args.strict_nested and nested_failures:
        print("FAIL: --strict-nested treats these nested modules as failures:", file=sys.stderr)
        for module in nested_failures:
            print("  " + module, file=sys.stderr)
        return 1
    if nested_warnings:
        print("PASS (with %d nested-module warning(s) - visible above, not failures): %s" % (
            len(nested_warnings), ", ".join(nested_warnings)))
    else:
        print("PASS: no package or nested module gained tests without a workflow that runs them")
    return 0


if __name__ == "__main__":
    sys.exit(main())
