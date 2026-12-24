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

The Darwin release-unit suite is invoked through `python3 scripts/ci/darwin-unit-reuse.py run-unit`.
The census recognizes that exact helper invocation and imports the same expected_contract() that
run-unit uses for its package list and build tags. It does not treat the helper as `./...`: a package
removed from the helper list, or a workflow that stops invoking the helper, is still reported as a
gap. The synthetic go-test command only feeds the existing coverage/tag analysis; the helper itself
is already checked by test-native-macos-release-gate.py.

# Build-tag vacuity: a match that compiles the package and runs nothing

A pattern match is necessary, not sufficient. When every `_test.go` file in a package carries a
`//go:build` constraint that the executing line does not satisfy, `go test` still exits 0: the package
compiles, its test files are filtered out, and the report says nothing ran. That is the same class of
false green as compile-only, one level harder to see, because the workflow line LOOKS like it runs the
suite. The recorded instance is `protocol/naive`: the literal command from the old task book printed
`ok ... [no tests to run]`, and only `-tags 'with_naive_outbound,with_purego'` executed the 33 tests.

So the census evaluates every matched package's test-file constraints against the tags the line actually
passes. Tag values are resolved through the places this repository uses: literal lists, `$(cat
release/DEFAULT_BUILD_TAGS*)`, and shell variables assigned earlier in the same run block. A value that
cannot be resolved statically (a `go run` tag generator, an environment variable set outside the run
block) disables the check for that line rather than guessing - the safe direction for a gate is to
report a gap, not to invent one.

A constraint identifier is decided when it is a REPOSITORY tag: the repository's own tags are enabled
when the workflow line passes them and disabled when it does not, so a line that passes none of the tag
a package's only test file requires is provably vacuous. Identifiers that Go itself defines (`windows`,
`linux`, `cgo`, `race`, `go1.27`, `goexperiment.*`) stay UNDECIDED, because the census runs on one host
and calling a Windows-only suite vacuous on Linux would train reviewers to ignore the check.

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
import importlib.util
import os
import posixpath
import re
import shlex
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
MODULE = "github.com/sagernet/sing-box"

# `go test` with this run expression builds the test binary and runs nothing. It must not count as
# execution; see the module docstring.
COMPILE_ONLY = re.compile(r"-run[= ]['\"]?\^?\$['\"]?")

# Darwin's release unit suite is executed by the shared helper rather than by a literal `go test`
# workflow line. Its run-unit command uses expected_contract() for both the package list and the
# effective build tags. Import that same contract only after a workflow line is proven to invoke
# the helper with the exact run-unit entry point at the repository root; synthesize the equivalent
# package command for the census. Removing a package from the helper list (or removing the helper
# call from workflows) therefore makes the package uncovered - there is no wildcard credit.
DARWIN_UNIT_HELPER = "scripts/ci/darwin-unit-reuse.py"
DARWIN_UNIT_COMMAND = "run-unit"

# The identifiers Go itself defines, plus the tags the Go toolchain adds for a platform, architecture,
# cgo, sanitizer, or release version. They are NOT repository tags: a census running on one host
# cannot decide them, so a constraint naming one stays UNDECIDED. Everything else in a `//go:build`
# line is a repository tag, and a workflow line decides it by passing it or not - that is what makes
# "the only test file needs a tag no runner passes" a provable vacuous match instead of a guess.
PLATFORM_TAGS = frozenset({
    "aix", "android", "darwin", "dragonfly", "freebsd", "illumos", "ios", "js", "linux",
    "netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows",
    "386", "amd64", "arm", "arm64", "loong64", "mips", "mips64", "mips64le", "mipsle",
    "ppc64", "ppc64le", "riscv64", "s390x", "wasm",
    "cgo", "gc", "gccgo", "race", "msan", "asan", "unix", "boringcrypto",
})
PLATFORM_TAG_PATTERN = re.compile(r"^(?:go1(?:\.[0-9]+)?|goexperiment\.[a-z0-9]+)$")
# Go's architecture feature levels (`amd64.v1`..`amd64.v4`, `arm64.v8.0`, ...) are added by the
# toolchain from GOAMD64/GOARM64, not by a workflow line. Treating them as repository tags made the
# census call an `amd64.v1`-gated suite vacuous even though it runs and passes - a false positive
# the second review reproduced. They belong to the undecidable set with the other platform tags.
ARCH_FEATURE_TAG_PATTERN = re.compile(r"^(?:amd64|arm64|arm|386|mips|mipsle|mips64|mips64le|ppc64|ppc64le|riscv64|s390x|loong64|wasm)\.[a-z0-9]+(?:\.[0-9]+)*$")

# Directories that never contain a module this gate must report: VCS metadata, dependency caches, and
# the client submodules (their Go code, if any, is not part of the kernel's test surface).
NESTED_SKIP_DIRS = {".git", "node_modules", "vendor", "clients", "testdata"}

BUILD_CONSTRAINT = re.compile(r"^//go:build\s+(.+?)\s*$")
ASSIGNMENT = re.compile(r"^(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$")
# One `-tags` argument, quoted or bare, allowing a `$(...)` substitution (which may itself contain
# spaces) inside the quotes. Applied after normalize_nested_quotes.
TAG_ARGUMENT = re.compile(r"-tags(?:=|\s+)(?:\"((?:[^\"]|\$\([^)]*\))*)\"|'([^']*)'|(\S+))")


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


def workflow_shell_commands(workflows_dir: str) -> list[tuple[str, str, dict[str, str]]]:
    """Every logical shell line of every workflow, with its directory and shell variables.

    Returns `(working_directory, line, assignments)` triples. The working directory is assembled from
    the step's `working-directory:` and the `cd` lines that precede the line inside the same `run:`
    block, because a nested module is only executed when the command runs FROM INSIDE it: a
    `go test ./test/...` line at the repository root resolves the nested module as "outside the main
    module" and runs nothing.

    `assignments` is the shell variables set earlier in the same `run:` block (`TAGS="$(cat
    release/DEFAULT_BUILD_TAGS_OTHERS)"` then `go test -tags "$TAGS"`). It is carried because the
    executing command's build tags decide whether a package's test files are compiled at all, and a
    variable name alone cannot answer that. Assignments are scoped to one `run:` block: a step with
    two `run:` keys does not leak the first block's variables into the second.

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
        # YAML `env:` values are a job/step-level tag source too (`TAGS_FILE:
        # release/DEFAULT_BUILD_TAGS`, then `-tags "$(cat "$TAGS_FILE")"`). Only ALL_CAPS keys are
        # collected: that is this repository's convention for environment variables, and it keeps
        # `name:`, `uses:` and `run:` out of the namespace.
        file_env: dict[str, str] = {}
        for raw in lines:
            match = re.match(r"^\s*([A-Z][A-Z0-9_]*):\s+(\S+)\s*$", raw)
            if match:
                file_env[match.group(1)] = match.group(2)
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
        assignments: dict[str, str] = dict(file_env)
        for line in logical:
            if line.startswith("- "):
                step_directory = ""
                run_directory = ""
                assignments = dict(file_env)
                line = line[2:].lstrip()
            directory_match = re.match(r"working-directory:\s*(.+)$", line)
            if directory_match:
                step_directory = clean_directory(directory_match.group(1))
                continue
            if line.startswith("run:"):
                run_directory = ""
                assignments = dict(file_env)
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
            assignment_match = ASSIGNMENT.match(line)
            if assignment_match:
                # An environment prefix is not an assignment: `JIEJIE_SING_BOX_BINARY=/tmp/x go test
                # ...` sets a variable AND runs the command on the same logical line. Treating the
                # whole line as an assignment silently dropped that `go test`, which is how this
                # parser first lost `test/jiejie/reference`.
                remainder = re.sub(
                    r"^(?:export\s+)?[A-Za-z_][A-Za-z0-9_]*=(?:'[^']*'|\"[^\"]*\"|\S+)\s+", "", line, count=1)
                if remainder != line and re.match(r"(?:go|bash|sh|python3?|\./)\b", remainder):
                    line = remainder
                else:
                    assignments[assignment_match.group(1)] = assignment_match.group(2).strip()
                    continue
            commands.append((directory, line, dict(assignments)))
    return commands


def darwin_unit_contract(root: str) -> dict | None:
    """Load the shared run-unit contract from its inspected root, without executing the helper."""
    helper_path = os.path.join(root, *DARWIN_UNIT_HELPER.split("/"))
    if not os.path.isfile(helper_path):
        return None
    try:
        spec = importlib.util.spec_from_file_location("_package_census_darwin_unit_reuse", helper_path)
        if spec is None or spec.loader is None:
            raise RuntimeError("cannot create an import spec")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        contract = module.expected_contract(root)
        packages = contract.get("packages") if isinstance(contract, dict) else None
        tags = contract.get("tags") if isinstance(contract, dict) else None
        if (not isinstance(packages, list) or not packages
                or not all(isinstance(item, str)
                           and re.fullmatch(r"\./[A-Za-z0-9_./-]+", item) for item in packages)
                or not isinstance(tags, str) or not tags):
            raise RuntimeError("expected_contract did not return a valid package/tag list")
        return {"packages": packages, "tags": tags}
    except Exception as exc:
        print("WARN: cannot read the shared Darwin unit contract at %s: %s"
              % (helper_path, exc), file=sys.stderr)
        return None


def darwin_unit_invocation(line: str, directory: str, root: str) -> str | None:
    """Return the synthetic go-test line for a proven helper run-unit invocation, else None.

    The line must be exactly `python[3] <repo-relative helper> run-unit` (after the shell parser's
    cd handling). Mentioning the helper inside a longer command, calling another subcommand, or
    placing it under a wrong directory does not earn package coverage.
    """
    try:
        tokens = shlex.split(line, posix=True)
    except ValueError:
        return None
    if (len(tokens) != 3 or tokens[0] not in ("python", "python3")
            or tokens[2] != DARWIN_UNIT_COMMAND):
        return None
    script = posixpath.normpath(posixpath.join(directory, tokens[1]))
    if script != DARWIN_UNIT_HELPER:
        return None
    contract = darwin_unit_contract(root)
    if contract is None:
        return None
    packages = contract["packages"]
    return "go test -tags %s -count=1 -timeout 25m %s" % (
        shlex.quote(contract["tags"]), " ".join(packages))


def workflow_commands(workflows_dir: str, root: str = ROOT) -> list[tuple[str, str, dict[str, str]]]:
    """The `go test` lines: direct commands plus proven shared Darwin helper invocations."""
    commands: list[tuple[str, str, dict[str, str]]] = []
    for directory, line, assignments in workflow_shell_commands(workflows_dir):
        if "go test" in line and not COMPILE_ONLY.search(line):
            commands.append((directory, line, assignments))
        synthesized = darwin_unit_invocation(line, directory, root)
        if synthesized is not None:
            commands.append((directory, synthesized, {}))
    return commands


def vet_commands(workflows_dir: str) -> list[tuple[str, str, dict[str, str]]]:
    """The `go vet` lines. Vet type-checks test files and links nothing: never execution."""
    return [(directory, line, assignments) for directory, line, assignments in workflow_shell_commands(workflows_dir)
            if "go vet" in line]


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
    for directory, command, _assignments in commands:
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


def and_all(values: list[bool | None]) -> bool | None:
    if any(value is False for value in values):
        return False
    if any(value is None for value in values):
        return None
    return True


def or_all(values: list[bool | None]) -> bool | None:
    if any(value is True for value in values):
        return True
    if any(value is None for value in values):
        return None
    return False


def evaluate_constraint(expression: str, tags: set[str]) -> bool | None:
    """Three-valued evaluation of a `//go:build` expression.

    True/False only when every identifier is a repository tag: those are enabled exactly when the
    executing line passes them, so "the only test file needs a tag this line does not pass" is a
    definite False. None when any identifier is one Go defines (platform, architecture, cgo,
    sanitizer, release version), because this census cannot decide another host's tags. The third
    value is what keeps the check honest: a suite gated on `windows` is not vacuous on a Linux census,
    it is undecidable there.
    """
    tokens = re.findall(r"\(|\)|&&|\|\||!|[A-Za-z0-9_.]+", expression)
    position = 0

    def parse_or() -> bool | None:
        nonlocal position
        values = [parse_and()]
        while position < len(tokens) and tokens[position] == "||":
            position += 1
            values.append(parse_and())
        return or_all(values)

    def parse_and() -> bool | None:
        nonlocal position
        values = [parse_unary()]
        while position < len(tokens) and tokens[position] == "&&":
            position += 1
            values.append(parse_unary())
        return and_all(values)

    def parse_unary() -> bool | None:
        nonlocal position
        if position < len(tokens) and tokens[position] == "!":
            position += 1
            value = parse_unary()
            return None if value is None else not value
        return parse_atom()

    def parse_atom() -> bool | None:
        nonlocal position
        if position >= len(tokens):
            return None
        token = tokens[position]
        position += 1
        if token == "(":
            value = parse_or()
            if position < len(tokens) and tokens[position] == ")":
                position += 1
            return value
        if token in ("&&", "||", ")"):
            return None
        if token in PLATFORM_TAGS or PLATFORM_TAG_PATTERN.match(token) or ARCH_FEATURE_TAG_PATTERN.match(token):
            return None
        return token in tags

    return parse_or()


def build_constraint(path: str) -> str | None:
    """The `//go:build` expression of one source file, or None when it is unconditional."""
    try:
        with open(path, "r", encoding="utf-8") as handle:
            for raw in handle:
                line = raw.strip()
                if line.startswith("package "):
                    break
                match = BUILD_CONSTRAINT.match(line)
                if match:
                    return match.group(1)
    except OSError:
        return None
    return None


def test_file_constraints(root: str, directory: str) -> list[str | None]:
    """Every `_test.go` constraint in one package directory (None = that file always compiles)."""
    base = os.path.join(root, *directory.split("/")) if directory not in (".", "") else root
    if not os.path.isdir(base):
        return []
    constraints: list[str | None] = []
    for name in sorted(os.listdir(base)):
        if name.endswith("_test.go") and not name.startswith("."):
            constraints.append(build_constraint(os.path.join(base, name)))
    return constraints


def expand_variables(text: str, assignments: dict[str, str], root: str, directory: str,
                     depth: int) -> str | None:
    """Substitute `$NAME` / `${NAME}` from the run block, or None when one is unknown."""
    variable = re.compile(r"\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)")
    while True:
        match = variable.search(text)
        if not match:
            return text
        name = match.group(1) or match.group(2)
        if name not in assignments:
            return None
        replacement = expand_tag_value(assignments[name].strip().strip("'\""), assignments, root, directory, depth + 1)
        if replacement is None:
            return None
        text = text[: match.start()] + replacement + text[match.end():]


def expand_tag_value(value: str, assignments: dict[str, str], root: str, directory: str,
                     depth: int = 0) -> str | None:
    """Resolve a workflow's `-tags` value to text, or None when it cannot be resolved statically.

    Supported because they are what this repository actually writes: a literal list, `$(cat
    release/DEFAULT_BUILD_TAGS*)` (the path may itself be an environment variable, as in
    `$(cat "$TAGS_FILE")`), and `$VAR` assigned earlier in the same `run:` block or declared in the
    workflow's `env:`. Anything else (`$(go run ./cmd/internal/appletags -mobile-only)`, a substitution
    this parser does not know) returns None and the caller skips the line - the gate must not guess a
    tag set.
    """
    if depth > 8:
        return None
    while True:
        match = re.search(r"\$\(([^()]*)\)", value)
        if not match:
            break
        content = expand_variables(match.group(1).strip(), assignments, root, directory, depth)
        if content is None or not content.startswith("cat "):
            return None
        path = content[len("cat "):].strip().strip("'\"")
        found = None
        for base in (os.path.join(root, directory) if directory else root, root):
            candidate = os.path.normpath(os.path.join(base, path))
            if os.path.isfile(candidate):
                with open(candidate, "r", encoding="utf-8") as handle:
                    found = handle.read().strip()
                break
        if found is None:
            return None
        value = value[: match.start()] + found + value[match.end():]
    value = expand_variables(value, assignments, root, directory, depth)
    if value is None or "$" in value:
        return None
    return value


def normalize_nested_quotes(command: str) -> str:
    """Drop the quotes inside `$(...)` so a naive splitter can still see the substitution.

    `-tags "$(cat "$TAGS_FILE")"` is ONE shell word, but the inner quotes belong to the command
    substitution's own context and reappear in the token stream if it is split first. Removing them
    inside `$(...)` keeps the one-word boundary and changes nothing about the value: the substitution
    body is parsed again by `expand_tag_value`.
    """
    return re.sub(r"\$\(([^()]*)\)", lambda match: "$(" + match.group(1).replace('"', "").replace("'", "") + ")", command)


def tags_of_command(command: str, assignments: dict[str, str], root: str, directory: str) -> set[str] | None:
    """The build tags one `go test` line passes, or None when they cannot be resolved."""
    tags: set[str] = set()
    found = False
    for match in TAG_ARGUMENT.finditer(normalize_nested_quotes(command)):
        found = True
        value = match.group(1) if match.group(1) is not None else match.group(2) if match.group(2) is not None else match.group(3)
        expanded = expand_tag_value(value, assignments, root, directory)
        if expanded is None:
            return None
        tags.update(tag for tag in re.split(r"[,\s]+", expanded) if tag)
    return tags if found else set()


def vacuous_matches(packages: list[str], commands: list[tuple[str, str, dict[str, str]]],
                    root: str) -> list[dict]:
    """Packages counted as executed although NO matching line can compile a test file.

    A package qualifies only when every line that matches it is provably vacuous: all of its
    `_test.go` files carry constraints that each such line's tags definitely exclude. One
    unconditional test file, one satisfied repository tag, one undecidable platform identifier, or one
    match whose tags cannot be resolved leaves the package alone. A package whose only test file needs
    a repository tag no runner passes IS vacuous - the tag is decidable (it is this repository's, not
    the host's), and no runner enables it. The subject is the PACKAGE, not the line: a package with a
    tag-off control has one line that excludes it and one that runs it, and only the package-level
    question ("does any runner execute it?") is the one this gate answers.
    """
    resolved = []
    for directory, command, assignments in commands:
        tags = tags_of_command(command, assignments, root, directory)
        resolved.append((directory, command, tags))
    matches: dict[str, list[dict]] = {}
    for directory, command, tags in resolved:
        for pattern in patterns_in(command):
            target = repo_target(pattern, directory)
            for package in packages:
                package_directory = "." if package == "./" else package[2:] if package.startswith("./") else package
                if not target_covers(target, package_directory):
                    continue
                constraints = test_file_constraints(root, package_directory)
                if not constraints:
                    continue
                entry = {"command": command, "constraints": constraints, "tags": sorted(tags) if tags is not None else None}
                if tags is None or any(constraint is None for constraint in constraints):
                    entry["verdict"] = "undecidable"
                else:
                    decisions = [evaluate_constraint(constraint, tags) for constraint in constraints]
                    entry["verdict"] = "vacuous" if all(decision is False for decision in decisions) else "executes"
                matches.setdefault(package, []).append(entry)
    found: dict[tuple[str, str], dict] = {}
    for package in sorted(matches):
        entries = matches[package]
        if any(entry["verdict"] != "vacuous" for entry in entries):
            continue
        for entry in entries:
            found[(package, entry["command"])] = {
                "package": package,
                "command": entry["command"],
                "constraints": entry["constraints"],
                "tags": entry["tags"] or [],
            }
    return [found[key] for key in sorted(found)]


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
    for directory, command, _assignments in test_commands:
        in_module = directory == module or directory.startswith(module + "/")
        if not in_module:
            continue
        for pattern in patterns_in(command):
            target = repo_target(pattern, directory)
            for test_directory in stat["directories"]:
                if target_covers(target, test_directory) and test_directory not in stat["executed"]:
                    stat["executed"].append(test_directory)
    for directory, command, _assignments in vet_commands_list:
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

    commands = workflow_commands(args.workflows, args.root)
    vets = vet_commands(args.workflows)
    missing = uncovered(packages, commands)
    vacuous = vacuous_matches(packages, commands, args.root)
    nested_stats = [nested_status(args.root, module, commands, vets) for module in nested]

    print("packages with tests that no workflow runs: %d of %d" % (len(missing), len(packages)))
    for package in missing:
        print("  " + package)
    print("packages a workflow matches but cannot execute (build tags exclude every test file): %d" % len(vacuous))
    for entry in vacuous:
        print("  " + entry["package"])
        print("    command:     " + entry["command"])
        print("    constraints: " + "; ".join(entry["constraints"]))
        print("    tags passed: " + (",".join(entry["tags"]) if entry["tags"] else "(none)"))
    nested_failures, nested_warnings = report_nested(nested_stats, args.strict_nested)
    if nested_failures:
        print("FAIL: %d nested module(s) are not executed by any workflow: %s" % (
            len(nested_failures), ", ".join(nested_failures)), file=sys.stderr)

    if vacuous:
        print("FAIL: these packages are counted as executed by a workflow line whose build tags exclude "
              "EVERY test file, so the step compiles the package and runs nothing:", file=sys.stderr)
        for entry in vacuous:
            print("  " + entry["package"] + "  <- " + entry["command"], file=sys.stderr)
        print("Pass the missing tag on that line (or give the suite its own line with the tag its profile "
              "declares). `go test` exits 0 here, so no test log will ever show the gap.", file=sys.stderr)
        return 1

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
