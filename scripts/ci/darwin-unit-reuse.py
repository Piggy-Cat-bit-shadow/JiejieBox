#!/usr/bin/env python3
"""One contract for the duplicated Darwin release-unit suite, and its one-way evidence handoff.

`native-macos.yml` runs the full release unit package list before approval and then attempts to
write one small report for that exact run attempt. Report writing/upload is optional: its I/O
failure never turns the two required test gates red, it just leaves no report to reuse. The
`client-macos.yml` copy of ONLY that unit step may be skipped when the kernel release explicitly
opts in and this module proves that:

  * the latest native-macos.yml attempt for the exact candidate is still green (the live state
    comes from release-artifacts.sh's existing latest-attempt selector, not from a success-first
    history search);
  * the report artifact belongs to that exact run id and attempt, is live and unexpired, and its
    zip bytes match the API digest and size;
  * the report source, workflow, job, both required step outcomes, tags, package list, target,
    GOPRIVATE and its non-secret runner/toolchain summary equal the client's. The report's
    one-way `environment_sha256` equals the client's fingerprint of the complete closed
    environment handed to both `go test` and every probe (including CPATH, deployment target,
    SDK/tool path and flags) and of the complete effective `go env -json` measured there
    (including GOARM64 and other architecture/CGO knobs). The sole canonicalization is the random
    go-build directory identity inside GOGCCFLAGS's `-ffile-prefix-map` source; its real flags and
    destination, and every other effective setting, remain compared.

The uploaded report never includes the raw controlled environment or raw go env: arbitrary GO*
values or URL userinfo can be credentials, so only an explicit non-secret summary and the
one-way fingerprint are serialized.

Anything missing, stale, ambiguous, unreadable or different returns skip=false, never an error
that turns a missing report into a green gate or a hard failure. The caller keeps every other
macOS product step (native TUN, before-red contrast, build, packaging, headless smoke, etc.).
Standalone client-macos dispatches never even enter this decision.
"""

from __future__ import annotations

import argparse
import copy
import datetime
import hashlib
import json
import os
import platform
import re
import shlex
import subprocess
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCHEMA = 1
KIND = "darwin-release-unit-report"
DECISION_KIND = "darwin-unit-reuse-decision"
WORKFLOW = "native-macos.yml"
JOB_KEY = "naive-uot"
JOB_NAME = "Release macOS unit suite and Naive UoT contract"
UNIT_STEP = "release macOS unit suite (Darwin tags)"
UOT_STEP = "the UoT write contract under the shipped Darwin profile"
STEPS = (UNIT_STEP, UOT_STEP)
REPORT_WRITE_STEP = "write the exact-attempt Darwin unit evidence report"
REPORT_UPLOAD_STEP = "upload the exact-attempt Darwin unit evidence report"
REPORT_STEPS = (REPORT_WRITE_STEP, REPORT_UPLOAD_STEP)
REPORT_ARTIFACT_PREFIX = "native-darwin-unit-report"
REPORT_FILENAME = "darwin-unit-report.json"
MAX_REPORT_BYTES = 1024 * 1024
SHA_RE = re.compile(r"^[0-9a-f]{40}$")
REPO_RE = re.compile(r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$")
# Match only the source half of Go's -ffile-prefix-map=<dir>/go-buildNN=<dest> token. Keep the
# token's prefix and destination verbatim; every other compiler flag is also left untouched.
_GO_BUILD_PREFIX_MAP_SOURCE = re.compile(
    r"(?P<prefix>(?:^|\s)-ffile-prefix-map=)(?:[^\s=]*/)?go-build[0-9]+(?==)"
)
_GO_BUILD_TEMP_PLACEHOLDER = "<go-build-temp>"

# This is the one owned release-unit contract. Both workflows call run-unit, and the report is
# validated against this same list/flags. `native-macos.yml`'s UoT -count=3 step is separate and
# is deliberately not part of (or skippable by) this handoff.
RELEASE_UNIT_PACKAGES = (
    "./option",
    "./transport/...",
    "./protocol/...",
    "./common/httpclient",
    "./common/tls",
    "./common/trafficclass",
    "./common/trafficsched",
    "./include",
    "./route",
    "./adapter/...",
    "./dns/...",
    "./service/...",
    "./experimental/clashmode",
)
GOOS = "darwin"
GOARCH = "arm64"
CGO_ENABLED = "1"
GO_TEST_COUNT = 1
GO_TEST_TIMEOUT = "25m"
REQUIRED_GOPRIVATE = "github.com/Piggy-Cat-bit-shadow/*"

# The complete effective `go env -json` is recorded and compared. This deliberately includes
# GOARM64, GOAMD64, GO386, GOARM, GOPPC64, GORISCV64, GOWASM, CGO_*, GOEXPERIMENT and every other
# value the toolchain reports for the exact environment handed to `go test`.
# The one exception is the per-invocation go-build directory that `go env` itself puts into the
# source half of GOGCCFLAGS' `-ffile-prefix-map`. Its random identity is not a build input; that
# source is canonicalized in the comparison view. Every other GOGCCFLAGS token and its prefix-map
# destination remain part of the fingerprint.
#
# We also stop inheriting the rest of the runner/job environment into the test process. The
# closed pass-through below is the ONLY inherited part; everything else is removed from the child.
# It is an explicit allowlist, not a prefix match: workflow orchestration variables such as
# GOOS_TARGET/GOARCH_TARGET/CGO_ENABLED_TARGET (or any future GO*-looking job metadata) must not
# enter the fingerprint. CPATH, MACOSX_DEPLOYMENT_TARGET, include/library/SDK/flags/dyld and the
# full known Go/CGO knob set remain so real drift is compared.
CONTROLLED_ENV_EXACT = frozenset({
    "PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "LANGUAGE", "TZ",
    "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "LC_NUMERIC", "LC_TIME", "LC_COLLATE", "LC_MONETARY",
    # C/C++/Objective-C compiler and linker driver inputs.
    "CC", "CXX", "CPP", "AR", "AS", "LD", "NM", "RANLIB", "STRIP", "LIBTOOL",
    "CFLAGS", "CXXFLAGS", "CPPFLAGS", "OBJCFLAGS", "OBJCXXFLAGS", "LDFLAGS",
    "ASFLAGS", "ARFLAGS",
    "CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "OBJC_INCLUDE_PATH",
    "OBJCPLUS_INCLUDE_PATH", "LIBRARY_PATH", "COMPILER_PATH", "GCC_EXEC_PREFIX",
    "SDKROOT", "MACOSX_DEPLOYMENT_TARGET", "MACOSX_RPATH", "DEVELOPER_DIR",
    "DEVELOPER_SDK_DIR", "TOOLCHAINS", "XCODE_XCCONFIG_FILE",
    "CCC_OVERRIDE_OPTIONS", "CCC_PRINT_OPTIONS", "CCC_PRINT_PHASES", "CCC_ADD_ARGS",
    "PKG_CONFIG", "PKG_CONFIG_PATH", "PKG_CONFIG_LIBDIR", "PKG_CONFIG_SYSROOT_DIR",
    "PKG_CONFIG_SYSTEM_INCLUDE_PATH", "PKG_CONFIG_SYSTEM_LIBRARY_PATH",
    "PKG_CONFIG_ALLOW_SYSTEM_CFLAGS", "PKG_CONFIG_ALLOW_SYSTEM_LIBS",
    "DYLD_LIBRARY_PATH", "DYLD_FALLBACK_LIBRARY_PATH", "DYLD_FRAMEWORK_PATH",
    "DYLD_FALLBACK_FRAMEWORK_PATH", "DYLD_INSERT_LIBRARIES", "DYLD_ROOT_PATH",
    "DYLD_SHARED_CACHE_DIR", "DYLD_SHARED_REGION", "DYLD_IMAGE_SUFFIX",
    "DYLD_PRINT_LIBRARIES", "DYLD_PRINT_RPATHS", "DYLD_PRINT_INITIALIZERS",
    "DYLD_PRINT_STATISTICS",
    "LD_LIBRARY_PATH", "LD_RUN_PATH", "LD_PRELOAD",
    "ASAN_OPTIONS", "TSAN_OPTIONS", "MSAN_OPTIONS", "UBSAN_OPTIONS",
    # Known Go command/runtime and CGO inputs. Deliberately no "GO*" wildcard:
    # GOOS_TARGET/GOARCH_TARGET/CGO_ENABLED_TARGET are client-only orchestration values.
    "GO111MODULE", "GO386", "GOAMD64", "GOARCH", "GOARM", "GOARM64", "GOAUTH", "GOBIN",
    "GOCACHE", "GOCACHEPROG", "GOCOVERDIR", "GOCROSSCOMPILECGO", "GODEBUG", "GOENV",
    "GOEXPERIMENT", "GOFIPS140", "GOFLAGS", "GOGC", "GOHOSTARCH", "GOHOSTOS",
    "GOINSECURE", "GOTELEMETRY",
    "GOMAXPROCS", "GOMEMLIMIT", "GOMIPS", "GOMIPS64", "GOMODCACHE", "GONOPROXY",
    "GONOSUMDB", "GOOS", "GOPATH", "GOPPC64", "GOPRIVATE", "GOPROXY", "GORACE",
    "GORISCV64", "GOROOT", "GOSUMDB", "GOTMPDIR", "GOTOOLCHAIN", "GOTRACEBACK",
    "GOVCS", "GOVERSION", "GOWASM", "GOWORK",
    "CGO_ENABLED", "CGO_CFLAGS", "CGO_CFLAGS_ALLOW", "CGO_CFLAGS_DISALLOW",
    "CGO_CPPFLAGS", "CGO_CPPFLAGS_ALLOW", "CGO_CPPFLAGS_DISALLOW",
    "CGO_CXXFLAGS", "CGO_CXXFLAGS_ALLOW", "CGO_CXXFLAGS_DISALLOW",
    "CGO_FFLAGS", "CGO_FFLAGS_ALLOW", "CGO_FFLAGS_DISALLOW",
    "CGO_LDFLAGS", "CGO_LDFLAGS_ALLOW", "CGO_LDFLAGS_DISALLOW",
})
# TMPDIR normally contains a per-VM random directory on macOS. Both test processes get the same
# usable directory instead, and that fixed value is part of the recorded controlled environment.
CONTROLLED_TMPDIR = "/tmp"

# The uploaded report must never contain the raw controlled environment or the complete go env:
# `GO*` can contain arbitrary credential names (e.g. GO_PROXY_TOKEN) and GOPROXY can be a URL with
# user:pass. Only these fixed, non-secret toolchain facts are serialized for audit; the complete
# local environment participates only through the one-way environment fingerprint.
PUBLIC_GO_ENV_KEYS = (
    "GOVERSION", "GOOS", "GOARCH", "CGO_ENABLED", "GOHOSTOS", "GOHOSTARCH",
    "GOTOOLCHAIN", "GOEXPERIMENT", "GOFIPS140", "GOMAXPROCS",
    "GOARM64", "GOAMD64", "GO386", "GOARM", "GOPPC64", "GORISCV64", "GOWASM",
)
PUBLIC_RUNNER_KEYS = ("environment", "os", "arch", "image_os", "image_version")
PUBLIC_HOST_KEYS = ("system", "machine", "release", "macos_product_version", "macos_build_version")
PUBLIC_COMPILER_KEYS = ("cc_version", "sdk_version", "sdk_path", "clang_path", "xcode_select_path")


class ReuseRejected(Exception):
    """The report must not be used; the caller runs the real unit suite."""


def _require(condition, message):
    if not condition:
        raise ReuseRejected(message)


def utc_now():
    return datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def canonical_bytes(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode("utf-8")


def json_sha256(value):
    return "sha256:" + hashlib.sha256(canonical_bytes(value)).hexdigest()


def _write_json(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(path.name + ".tmp")
    temporary.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    temporary.replace(path)


def _read_json(path, label):
    try:
        return json.loads(Path(path).read_text(encoding="utf-8"))
    except Exception as exc:
        raise ReuseRejected("cannot read %s: %s" % (label, exc)) from exc


def _positive_int(value):
    return isinstance(value, int) and not isinstance(value, bool) and value > 0


def _read_tags(root=ROOT):
    try:
        raw = (Path(root) / "release" / "DEFAULT_BUILD_TAGS").read_text(encoding="utf-8")
    except OSError as exc:
        raise ReuseRejected("cannot read release/DEFAULT_BUILD_TAGS: %s" % exc) from exc
    # Equivalent to shell command substitution, which strips trailing newlines only.
    tags = raw.rstrip("\r\n")
    _require(bool(tags), "release/DEFAULT_BUILD_TAGS is empty")
    _require("\n" not in tags and "\r" not in tags, "release/DEFAULT_BUILD_TAGS has more than one line")
    return tags


def expected_contract(root=ROOT):
    return {
        "suite": "darwin-release-unit",
        "goos": GOOS,
        "goarch": GOARCH,
        "cgo_enabled": CGO_ENABLED,
        "goprivate": os.environ.get("GOPRIVATE", ""),
        "tags": _read_tags(root),
        "packages": list(RELEASE_UNIT_PACKAGES),
        "count": GO_TEST_COUNT,
        "timeout": GO_TEST_TIMEOUT,
    }


def test_process_environment(contract=None):
    """The exact closed environment handed to `go test` and all toolchain probes.

    Only controlled pass-through names survive; runner/job metadata and unknown variables are
    removed, so they cannot change the test compilation or runtime without being in the recorded
    environment. Paths that vary per VM (TMPDIR/TMP/TEMP) are fixed to /tmp.
    """
    contract = expected_contract() if contract is None else contract
    env = {}
    for key, value in os.environ.items():
        if key in CONTROLLED_ENV_EXACT:
            env[key] = value
    env.update({"TMPDIR": CONTROLLED_TMPDIR, "TMP": CONTROLLED_TMPDIR,
                "TEMP": CONTROLLED_TMPDIR})
    env.update({
        "GOOS": str(contract["goos"]),
        "GOARCH": str(contract["goarch"]),
        "CGO_ENABLED": str(contract["cgo_enabled"]),
        "GOPRIVATE": contract["goprivate"],
    })
    return env


def _capture(args, timeout=30, env=None):
    result = subprocess.run(args, capture_output=True, text=True, timeout=timeout, env=env)
    if result.returncode != 0:
        raise RuntimeError("%s exited %d" % (" ".join(args[:3]), result.returncode))
    return result.stdout.strip()


def collect_environment(contract=None):
    """Return (environment, problems). Collection is best-effort; problems make reuse impossible.

    Record still writes a report with complete=false so a telemetry failure cannot turn a valid
    native test job red. A client rejects that report and runs the suite normally.
    """
    contract = expected_contract() if contract is None else contract
    test_env = test_process_environment(contract)
    problems = []

    def value(label, function):
        try:
            return function()
        except Exception:
            # Never serialize exception text here: a command line derived from CC/CXX or similar
            # could include a credential-looking argument. The label is fixed and non-sensitive.
            problems.append("%s unavailable" % label)
            return ""

    runner = {
        "name": os.environ.get("RUNNER_NAME", ""),
        "environment": os.environ.get("RUNNER_ENVIRONMENT", ""),
        "os": os.environ.get("RUNNER_OS", ""),
        "arch": os.environ.get("RUNNER_ARCH", ""),
        "image_os": os.environ.get("ImageOS", ""),
        "image_version": os.environ.get("ImageVersion", ""),
    }
    for key in ("name", "environment", "os", "arch"):
        if not runner[key]:
            problems.append("runner.%s is unavailable" % key)

    host = {
        "system": platform.system(),
        "machine": platform.machine(),
        "release": platform.release(),
        "macos_product_version": value(
            "macOS product version", lambda: _capture(["sw_vers", "-productVersion"], env=test_env)),
        "macos_build_version": value(
            "macOS build version", lambda: _capture(["sw_vers", "-buildVersion"], env=test_env)),
    }
    if host["system"] != "Darwin":
        problems.append("host system is %r, not Darwin" % host["system"])
    if host["machine"] != "arm64":
        problems.append("host machine is %r, not arm64" % host["machine"])

    go_env = {}
    raw_go = value("go env", lambda: _capture(["go", "env", "-json"], env=test_env))
    if raw_go:
        try:
            parsed = json.loads(raw_go)
            if not isinstance(parsed, dict):
                raise ValueError("go env -json is not an object")
            go_env = parsed
        except Exception as exc:
            problems.append("go env -json is unusable: %s" % exc)
    go_version = value(
        "go version", lambda: _capture(["go", "version"], env=test_env).splitlines()[0].strip())

    cc = go_env.get("CC") if isinstance(go_env.get("CC"), str) else os.environ.get("CC", "")
    cc_version = ""
    if not cc:
        problems.append("C compiler is unavailable")
    else:
        try:
            cc_parts = shlex.split(cc)
        except ValueError as exc:
            problems.append("C compiler command is unusable")
            cc_parts = []
        if cc_parts:
            cc_version = value(
                "C compiler version",
                lambda parts=cc_parts: _capture(
                    parts + ["--version"], env=test_env).splitlines()[0].strip(),
            )

    sdk_version = value(
        "macOS SDK version", lambda: _capture(["xcrun", "--show-sdk-version"], env=test_env))
    sdk_path = value(
        "macOS SDK path", lambda: _capture(["xcrun", "--show-sdk-path"], env=test_env))
    clang_path = value(
        "Clang path", lambda: _capture(["xcrun", "--find", "clang"], env=test_env))
    xcode_select_path = value(
        "xcode-select path", lambda: _capture(["xcode-select", "-p"], env=test_env))

    environment = {
        "runner": runner,
        "host": host,
        "go": go_env,
        "go_version": go_version,
        "compiler": {
            "cc": cc, "cc_version": cc_version, "sdk_version": sdk_version,
            "sdk_path": sdk_path, "clang_path": clang_path,
            "xcode_select_path": xcode_select_path,
        },
        # The complete controlled child environment, including every allowed pass-through knob.
        # No secret/job metadata is passed through (GITHUB_*, RUNNER_*, ACTIONS_*, INPUT_* are
        # not in the closed set above), so this is safe to retain as evidence and compare.
        "test_process_env": dict(sorted(test_env.items())),
    }
    # These are the inputs the contract is meant to attest, not optional telemetry.
    if go_version == "":
        problems.append("go version is unavailable")
    for required in ("GOVERSION", "GOOS", "GOARCH", "CGO_ENABLED", "GOHOSTOS", "GOHOSTARCH",
                     "GOROOT", "GOPRIVATE", "GOARM64"):
        if not go_env.get(required):
            problems.append("go env %s is unavailable" % required)
    if go_env.get("GOPRIVATE") and go_env["GOPRIVATE"] != REQUIRED_GOPRIVATE:
        problems.append("go env GOPRIVATE is not the required fork-module value")
    return environment, list(dict.fromkeys(problems))


def comparable_environment(environment):
    """The equivalence view: retain every execution property except ephemeral identities.

    Apart from the runner name, mask only the random go-build directory that the Go command embeds
    as the source of its `-ffile-prefix-map` token in GOGCCFLAGS. Keep every compiler flag and the
    map's destination: either changing still means a different build environment.
    """
    view = copy.deepcopy(environment)
    if isinstance(view.get("runner"), dict):
        view["runner"].pop("name", None)
    go = view.get("go")
    if isinstance(go, dict) and isinstance(go.get("GOGCCFLAGS"), str):
        go["GOGCCFLAGS"] = _canonicalize_go_build_prefix_map(go["GOGCCFLAGS"])
    return view


def _canonicalize_go_build_prefix_map(flags):
    return _GO_BUILD_PREFIX_MAP_SOURCE.sub(
        lambda match: match.group("prefix") + _GO_BUILD_TEMP_PLACEHOLDER,
        flags,
    )


def environment_fingerprint(environment):
    return json_sha256(comparable_environment(environment))


def public_environment(environment):
    """Return only fixed, non-secret audit fields; never the raw go env or process environment."""
    runner = environment.get("runner") if isinstance(environment.get("runner"), dict) else {}
    host = environment.get("host") if isinstance(environment.get("host"), dict) else {}
    go = environment.get("go") if isinstance(environment.get("go"), dict) else {}
    compiler = environment.get("compiler") if isinstance(environment.get("compiler"), dict) else {}
    return {
        "runner": {key: runner.get(key, "") for key in PUBLIC_RUNNER_KEYS},
        "host": {key: host.get(key, "") for key in PUBLIC_HOST_KEYS},
        "go": {key: go[key] for key in PUBLIC_GO_ENV_KEYS if key in go},
        "go_version": environment.get("go_version", ""),
        "compiler": {key: compiler.get(key, "") for key in PUBLIC_COMPILER_KEYS},
    }


def run_unit():
    contract = expected_contract()
    if contract["goprivate"] != REQUIRED_GOPRIVATE:
        raise SystemExit("darwin-unit-reuse: GOPRIVATE is %r, expected %r"
                         % (contract["goprivate"], REQUIRED_GOPRIVATE))
    env = test_process_environment(contract)
    print("unit test target: %s/%s CGO_ENABLED=%s"
          % (contract["goos"], contract["goarch"], contract["cgo_enabled"]), flush=True)
    print("tags: %s" % contract["tags"], flush=True)
    command = [
        "go", "test", "-tags", contract["tags"], "-count", str(contract["count"]),
        "-timeout", contract["timeout"], *contract["packages"],
    ]
    result = subprocess.run(command, env=env)
    if result.returncode != 0:
        return result.returncode if result.returncode > 0 else 1
    print("PASS: release macOS unit suite under the Darwin tags", flush=True)
    return 0


def build_report(contract, environment, environment_problems, repository, head_sha,
                 run_id, run_attempt, job_key, event_name, ref, outcomes):
    _require(isinstance(repository, str) and REPO_RE.fullmatch(repository),
             "report repository is not owner/repo")
    _require(isinstance(head_sha, str) and SHA_RE.fullmatch(head_sha),
             "report head SHA is not a full lowercase commit id")
    _require(_positive_int(run_id) and _positive_int(run_attempt),
             "report run id/attempt must be positive integers")
    _require(job_key == JOB_KEY, "report is not from the native unit job")
    _require(event_name == "workflow_dispatch", "native report is not from its workflow_dispatch trigger")
    _require(isinstance(ref, str) and ref.startswith("refs/"), "native report ref is missing")
    _require(len(outcomes) == 2, "report needs exactly two step outcomes")
    steps = []
    for name, outcome in zip(STEPS, outcomes):
        _require(outcome == "success", "required native step %r outcome is %r" % (name, outcome))
        steps.append({"name": name, "outcome": outcome})
    return {
        "schema": SCHEMA,
        "kind": KIND,
        "repository": repository,
        "head_sha": head_sha,
        "workflow": WORKFLOW,
        "job_key": JOB_KEY,
        "job_name": JOB_NAME,
        "event_name": event_name,
        "ref": ref,
        "run_id": run_id,
        "run_attempt": run_attempt,
        "result": "passed",
        "contract": copy.deepcopy(contract),
        "contract_sha256": json_sha256(contract),
        # Safe public facts only. The complete effective environment and raw go env stay local;
        # they enter the uploaded artifact solely through this irreversible fingerprint.
        "environment_summary": public_environment(environment),
        "environment_complete": not environment_problems,
        "environment_problems": list(environment_problems),
        "environment_sha256": environment_fingerprint(environment),
        "steps": steps,
        "created_at": utc_now(),
    }


def record_report(out):
    env = os.environ
    head_sha = env.get("GITHUB_SHA", "")
    try:
        actual_head = repository_head()
    except ReuseRejected as exc:
        raise SystemExit("darwin-unit-reuse record: %s" % exc)
    if actual_head != head_sha:
        raise SystemExit("darwin-unit-reuse record: checkout HEAD %s is not GITHUB_SHA %s"
                         % (actual_head, head_sha))
    try:
        run_id = int(env["GITHUB_RUN_ID"])
        run_attempt = int(env["GITHUB_RUN_ATTEMPT"])
    except (KeyError, ValueError) as exc:
        raise SystemExit("darwin-unit-reuse record: GITHUB_RUN_ID/GITHUB_RUN_ATTEMPT are unavailable")
    contract = expected_contract()
    environment, problems = collect_environment(contract)
    report = build_report(
        contract, environment, problems,
        repository=env.get("GITHUB_REPOSITORY", ""),
        head_sha=head_sha,
        run_id=run_id,
        run_attempt=run_attempt,
        job_key=env.get("GITHUB_JOB", ""),
        event_name=env.get("GITHUB_EVENT_NAME", ""),
        ref=env.get("GITHUB_REF", ""),
        outcomes=(env.get("DARWIN_UNIT_OUTCOME", ""), env.get("DARWIN_UOT_OUTCOME", "")),
    )
    _write_json(out, report)
    print("wrote %s (run %d attempt %d, environment_complete=%s)"
          % (out, run_id, run_attempt, report["environment_complete"]))
    return 0


def validate_native_evidence(state, repository, head_sha):
    _require(isinstance(state, dict), "native evidence-state is not a JSON object")
    _require(state.get("repo") == repository, "native evidence-state belongs to another repository")
    _require(state.get("head_sha") == head_sha, "native evidence-state belongs to another candidate SHA")
    rows = [row for row in (state.get("workflows") or [])
            if isinstance(row, dict) and row.get("workflow") == WORKFLOW]
    _require(len(rows) == 1, "native evidence-state does not contain exactly one native-macos.yml row")
    row = rows[0]
    _require(row.get("workflow_path") == ".github/workflows/native-macos.yml",
             "native evidence row is not the native-macos.yml workflow path")
    decision = row.get("decision")
    _require(decision == "passed",
             "latest native-macos.yml attempt is %s, not passed; refusing a stale green report"
             % (decision if decision else "unknown"))
    _require(state.get("state") == "passed", "latest native evidence-state is %r, not passed"
             % state.get("state"))
    _require(row.get("status") == "completed" and row.get("conclusion") == "success",
             "latest native-macos.yml attempt is not a completed success")
    _require(row.get("head_sha") == head_sha, "native row is for a different head SHA")
    run_id, attempt = row.get("run_id"), row.get("run_attempt")
    _require(_positive_int(run_id) and _positive_int(attempt),
             "native evidence row has no valid run id/attempt")
    jobs = row.get("jobs") or []
    _require(isinstance(jobs, list) and jobs, "native evidence row has no readable jobs")
    for job in jobs:
        _require(isinstance(job, dict) and job.get("status") == "completed"
                 and job.get("conclusion") in ("success", "neutral"),
                 "native evidence row includes a non-successful job; refusing partial evidence")
    for job in jobs:
        if not isinstance(job, dict):
            continue
        by_name = {}
        for step in job.get("steps") or []:
            if isinstance(step, dict):
                by_name.setdefault(step.get("name"), []).append(step)
        if all(name in by_name for name in STEPS):
            _require(job.get("status") == "completed" and job.get("conclusion") == "success",
                     "native release job is not a completed success")
            for name in STEPS:
                matches = by_name[name]
                _require(len(matches) == 1, "native release job does not have one %r step" % name)
                _require(matches[0].get("status") == "completed"
                         and matches[0].get("conclusion") == "success",
                         "native evidence does not record %r as completed/success" % name)
            for name in REPORT_STEPS:
                matches = by_name.get(name) or []
                _require(len(matches) == 1 and matches[0].get("status") == "completed"
                         and matches[0].get("conclusion") == "success",
                         "native evidence does not record optional report step %r as completed/success; "
                         "report reuse is ineligible" % name)
            return row, job, run_id, attempt
    raise ReuseRejected("native evidence lacks a successful release job with both required steps")


def _parse_artifacts(raw, run_id):
    """Parse `gh api --paginate --slurp` output for one run's artifact list."""
    try:
        doc = json.loads(raw)
    except Exception as exc:
        raise ReuseRejected("artifact listing is not JSON: %s" % exc) from exc
    pages = []

    def visit(value):
        if isinstance(value, list):
            for item in value:
                visit(item)
        elif isinstance(value, dict) and isinstance(value.get("artifacts"), list):
            pages.append(value)

    visit(doc)
    _require(bool(pages), "artifact listing has no run artifact page")
    artifacts = []
    for page in pages:
        count = page.get("total_count")
        _require(isinstance(count, int) and not isinstance(count, bool) and count >= 0,
                 "artifact listing has no non-negative integer total_count")
        artifacts.extend(page["artifacts"])
    _require(len(artifacts) == pages[0].get("total_count"),
             "artifact listing is truncated: %d read from total_count=%r"
             % (len(artifacts), pages[0].get("total_count")))
    seen = set()
    for item in artifacts:
        _require(isinstance(item, dict) and _positive_int(item.get("id")),
                 "artifact listing has an entry without a positive id")
        _require(item["id"] not in seen, "artifact listing repeats artifact id %s" % item["id"])
        seen.add(item["id"])
        workflow_run = item.get("workflow_run")
        _require(isinstance(workflow_run, dict) and workflow_run.get("id") == run_id,
                 "artifact %s does not belong to native run %s" % (item.get("id"), run_id))
    return artifacts


def select_artifact(artifacts, run_id, attempt, head_sha, now=None):
    name = "%s-%d-%d" % (REPORT_ARTIFACT_PREFIX, run_id, attempt)
    matches = [item for item in artifacts
               if isinstance(item, dict) and item.get("name") == name]
    _require(len(matches) == 1,
             "native run %d attempt %d has no unique %s report artifact" % (run_id, attempt, name))
    item = matches[0]
    _require(not item.get("expired"),
             "native report artifact %s is expired" % item.get("id"))
    _require(isinstance(item.get("size_in_bytes"), int) and not isinstance(item.get("size_in_bytes"), bool)
             and item["size_in_bytes"] > 0,
             "native report artifact has no positive integer size_in_bytes")
    digest = str(item.get("digest") or "")
    _require(re.fullmatch(r"sha256:[0-9a-f]{64}", digest) is not None,
             "native report artifact has no sha256:<hex> digest")
    workflow_run = item.get("workflow_run") or {}
    _require(workflow_run.get("id") == run_id
             and str(workflow_run.get("head_sha", "")).lower() == head_sha,
             "native report artifact is not bound to the exact run and candidate SHA")
    expires = item.get("expires_at")
    try:
        expiry = datetime.datetime.fromisoformat(str(expires).replace("Z", "+00:00"))
        if expiry.tzinfo is None:
            raise ValueError("expires_at has no timezone")
    except Exception as exc:
        raise ReuseRejected("native report artifact has no parseable expires_at: %s" % exc) from exc
    now = now or datetime.datetime.now(datetime.timezone.utc)
    _require(expiry > now, "native report artifact expired at %s" % expires)
    return item, name


def extract_report(zip_path, artifact):
    zip_path = Path(zip_path)
    _require(zip_path.is_file() and not zip_path.is_symlink(), "downloaded report zip is missing")
    body = zip_path.read_bytes()
    _require(len(body) == artifact["size_in_bytes"],
             "downloaded report zip is %d bytes, API says %d"
             % (len(body), artifact["size_in_bytes"]))
    actual = "sha256:" + hashlib.sha256(body).hexdigest()
    _require(actual == artifact["digest"],
             "downloaded report zip digest %s differs from API digest %s"
             % (actual, artifact["digest"]))
    try:
        with zipfile.ZipFile(zip_path) as archive:
            names = archive.namelist()
            _require(names == [REPORT_FILENAME],
                     "report artifact must contain exactly %s, got %r" % (REPORT_FILENAME, names))
            info = archive.getinfo(REPORT_FILENAME)
            _require(not info.is_dir() and info.file_size <= MAX_REPORT_BYTES,
                     "report member is a directory or exceeds %d bytes" % MAX_REPORT_BYTES)
            data = archive.read(info)
    except ReuseRejected:
        raise
    except Exception as exc:
        raise ReuseRejected("cannot read report artifact zip: %s" % exc) from exc
    _require(len(data) <= MAX_REPORT_BYTES, "report JSON exceeds %d bytes" % MAX_REPORT_BYTES)
    try:
        report = json.loads(data.decode("utf-8"))
    except Exception as exc:
        raise ReuseRejected("native report member is not UTF-8 JSON: %s" % exc) from exc
    _require(isinstance(report, dict), "native report is not a JSON object")
    return report, "sha256:" + hashlib.sha256(data).hexdigest()


def _gh(args, timeout=120):
    try:
        return subprocess.run(
            ["gh", *args], capture_output=True, timeout=timeout, check=False,
        )
    except Exception as exc:
        raise ReuseRejected("cannot run gh api: %s" % exc) from exc


def list_run_artifacts(repository, run_id):
    result = _gh(["api", "--paginate", "--slurp",
                  "repos/%s/actions/runs/%s/artifacts?per_page=100" % (repository, run_id)])
    if result.returncode != 0:
        stderr = result.stderr.decode("utf-8", "replace").strip().splitlines()
        raise ReuseRejected("cannot list artifacts for native run %s: %s"
                            % (run_id, stderr[-1] if stderr else "gh api failed"))
    try:
        raw = result.stdout.decode("utf-8")
    except Exception as exc:
        raise ReuseRejected("artifact listing is not UTF-8: %s" % exc) from exc
    return _parse_artifacts(raw, run_id)


def download_report(repository, artifact, work_dir):
    destination = Path(work_dir) / ("artifact-%s.zip" % artifact["id"])
    destination.parent.mkdir(parents=True, exist_ok=True)
    if destination.exists():
        destination.unlink()
    try:
        with destination.open("wb") as handle:
            result = subprocess.run(
                ["gh", "api", "repos/%s/actions/artifacts/%s/zip" % (repository, artifact["id"])],
                stdout=handle, stderr=subprocess.PIPE, timeout=180, check=False,
            )
    except Exception as exc:
        raise ReuseRejected("cannot download report artifact: %s" % exc) from exc
    if result.returncode != 0:
        stderr = result.stderr.decode("utf-8", "replace").strip().splitlines()
        raise ReuseRejected("cannot download report artifact %s: %s"
                            % (artifact["id"], stderr[-1] if stderr else "gh api failed"))
    return destination


def fetch_remote_report(repository, head_sha, run_id, attempt, work_dir):
    artifacts = list_run_artifacts(repository, run_id)
    artifact, _ = select_artifact(artifacts, run_id, attempt, head_sha)
    zip_path = download_report(repository, artifact, work_dir)
    report, report_digest = extract_report(zip_path, artifact)
    return {
        "report": report,
        "artifact": {
            "id": artifact["id"],
            "name": artifact["name"],
            "digest": artifact["digest"],
            "size_in_bytes": artifact["size_in_bytes"],
            "expires_at": artifact["expires_at"],
        },
        "report_sha256": report_digest,
        "zip_sha256": artifact["digest"],
    }


def _diff_keys(left, right):
    if not isinstance(left, dict) or not isinstance(right, dict):
        return ["value"]
    return sorted(key for key in set(left) | set(right) if left.get(key) != right.get(key))


def validate_reuse(report, evidence, contract, environment, repository, head_sha):
    """Pure validation of a fetched report. Raises ReuseRejected; returns audit details."""
    row, job, run_id, attempt = validate_native_evidence(evidence, repository, head_sha)
    _require(isinstance(report, dict), "native report is not a JSON object")
    _require(report.get("schema") == SCHEMA and type(report.get("schema")) is int,
             "native report has an unsupported schema")
    _require(report.get("kind") == KIND, "native report has the wrong kind")
    _require(report.get("repository") == repository, "native report is for another repository")
    _require(report.get("head_sha") == head_sha, "native report is for another candidate SHA")
    _require(report.get("workflow") == WORKFLOW, "native report is not from native-macos.yml")
    _require(report.get("job_key") == JOB_KEY and report.get("job_name") == JOB_NAME,
             "native report is not from the release unit job")
    _require(report.get("event_name") == "workflow_dispatch",
             "native report is not from the native workflow_dispatch")
    _require(type(report.get("run_id")) is int and report.get("run_id") == run_id,
             "native report run_id is not the latest evidence run id")
    _require(type(report.get("run_attempt")) is int and report.get("run_attempt") == attempt,
             "native report run_attempt is not the latest evidence attempt")
    _require(report.get("result") == "passed", "native report result is not passed")
    _require(report.get("steps") == [{"name": UNIT_STEP, "outcome": "success"},
                                      {"name": UOT_STEP, "outcome": "success"}],
             "native report does not record both required steps as success")
    if canonical_bytes(report.get("contract")) != canonical_bytes(contract):
        raise ReuseRejected("native report contract differs from the client's exact-SHA inputs: %s"
                            % ", ".join(_diff_keys(report.get("contract"), contract)))
    _require(report.get("contract_sha256") == json_sha256(report.get("contract")),
             "native report contract digest is inconsistent")
    _require(report.get("environment_complete") is True and report.get("environment_problems") == [],
             "native report environment measurement is incomplete")
    expected_summary = public_environment(environment)
    if canonical_bytes(report.get("environment_summary")) != canonical_bytes(expected_summary):
        raise ReuseRejected("native report environment summary differs from the client's effective "
                            "environment: %s"
                            % ", ".join(_diff_keys(report.get("environment_summary"), expected_summary)))
    _require(report.get("environment_sha256") == environment_fingerprint(environment),
             "native report environment fingerprint differs from the client's complete effective "
             "environment")
    return {
        "workflow": WORKFLOW,
        "workflow_path": ".github/workflows/native-macos.yml",
        "run_id": run_id,
        "run_attempt": attempt,
        "job_id": job.get("id"),
        "job_name": job.get("name"),
        "head_sha": head_sha,
        "decision": "passed",
        "steps": [{"name": name, "conclusion": "success"} for name in STEPS],
    }


def repository_head():
    try:
        result = subprocess.run(
            ["git", "rev-parse", "HEAD"], cwd=str(ROOT), capture_output=True, text=True, timeout=30)
    except Exception as exc:
        raise ReuseRejected("cannot read the client checkout HEAD: %s" % exc) from exc
    if result.returncode != 0:
        raise ReuseRejected("cannot read the client checkout HEAD")
    return result.stdout.strip()


def decide(repository, head_sha, evidence_path, work_dir, out, github_output):
    """Write a skip decision, always failing closed to skip=false. Return process status zero."""
    decision = {
        "schema": SCHEMA,
        "kind": DECISION_KIND,
        "repository": repository,
        "head_sha": head_sha,
        "skip": False,
        "reason": "report reuse was not proven",
        "checked_at": utc_now(),
    }
    try:
        _require(isinstance(repository, str) and REPO_RE.fullmatch(repository),
                 "invalid repository for report reuse")
        _require(isinstance(head_sha, str) and SHA_RE.fullmatch(head_sha),
                 "invalid candidate SHA for report reuse")
        _require(repository_head() == head_sha,
                 "client checkout HEAD is not the requested candidate SHA")
        contract = expected_contract(ROOT)
        _require(contract["goprivate"] == REQUIRED_GOPRIVATE,
                 "client GOPRIVATE is not the required fork-module value")
        environment, problems = collect_environment(contract)
        if problems:
            raise ReuseRejected("client environment measurement is incomplete: %s" % problems[0])
        evidence = _read_json(evidence_path, "native evidence-state")
        row, job, run_id, attempt = validate_native_evidence(evidence, repository, head_sha)
        remote = fetch_remote_report(repository, head_sha, run_id, attempt, work_dir)
        audit = validate_reuse(remote["report"], evidence, contract, environment, repository, head_sha)
        decision.update({
            "skip": True,
            "reason": "latest exact-SHA native attempt is green; report contract and environment match",
            "native_evidence": audit,
            "report_artifact": remote["artifact"],
            "report_sha256": remote["report_sha256"],
            "contract_sha256": json_sha256(contract),
            "environment_sha256": environment_fingerprint(environment),
        })
    except Exception as exc:
        reason = str(exc).replace("\r", " ").replace("\n", " ").strip() or exc.__class__.__name__
        decision["reason"] = "report not reused: " + reason
    _write_json(out, decision)
    with open(github_output, "a", encoding="utf-8") as handle:
        handle.write("skip=%s\n" % ("true" if decision["skip"] else "false"))
    print(json.dumps({
        "darwin_unit_reuse": "skip" if decision["skip"] else "run",
        "reason": decision["reason"],
        "run_id": (decision.get("native_evidence") or {}).get("run_id"),
        "run_attempt": (decision.get("native_evidence") or {}).get("run_attempt"),
        "artifact_id": (decision.get("report_artifact") or {}).get("id"),
    }, sort_keys=True), flush=True)
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(prog="darwin-unit-reuse.py")
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("contract", help="print the shared Darwin release-unit contract")
    sub.add_parser("run-unit", help="run the exact native Darwin release-unit contract")
    record = sub.add_parser("record", help="write the native exact-attempt unit report")
    record.add_argument("--out", required=True)
    decide_parser = sub.add_parser("decide", help="decide whether client-macos may skip its unit step")
    decide_parser.add_argument("--repo", required=True)
    decide_parser.add_argument("--sha", required=True)
    decide_parser.add_argument("--evidence-state", required=True)
    decide_parser.add_argument("--work-dir", required=True)
    decide_parser.add_argument("--out", required=True)
    decide_parser.add_argument("--github-output", required=True)
    args = parser.parse_args(argv)
    if args.command == "contract":
        print(json.dumps(expected_contract(), indent=2, sort_keys=True))
        return 0
    if args.command == "run-unit":
        return run_unit()
    if args.command == "record":
        return record_report(args.out)
    return decide(args.repo, args.sha, args.evidence_state, args.work_dir,
                  args.out, args.github_output)


if __name__ == "__main__":
    sys.exit(main())
