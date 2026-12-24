#!/usr/bin/env python3
"""Behavioural tests for scripts/ci/release-freeze.py.

Every case builds a throwaway repository with real `git`, real `go.mod` files and real gitlinks,
then drives the tool with a RECORDED resolution (`resolve --from`), so the suite needs no network
and cannot pass because of what GitHub happened to answer today. The two things the tool shells
out to for network facts - `git ls-remote` and `gh api` - are replaced by fakes on PATH that read
their answers from a JSON file the case writes, and the fixture registers those answers from the
same table it builds the resolution from, so a case cannot forget one and read a spurious UNKNOWN.

Why the negatives are the point: a freeze that only proves "the pins I froze are the pins I
froze" would pass on a repository where a fork had diverged, where a branch had been deleted, or
where test/go.mod had quietly stopped replacing a fork. Each of those has its own case below, and
each asserts the tool FAILS with a message naming the target - a green run on a broken input is
the only outcome this suite treats as a defect in the tool.

Usage: scripts/ci/test-release-freeze.py
"""

import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
TOOL = os.path.join(HERE, "release-freeze.py")
PYTHON = sys.executable or "python3"
LIB_PREFIX = "github.com/sagernet/cronet-go/lib/"

PASSED = 0
FAILED = 0


def check(name, condition, detail=""):
    global PASSED, FAILED
    if condition:
        PASSED += 1
        print("PASS  %s" % name)
    else:
        FAILED += 1
        print("FAIL  %s%s" % (name, (": " + detail) if detail else ""))
    return condition


def sh(args, cwd, env=None, expect=0):
    result = subprocess.run(args, cwd=cwd, capture_output=True, text=True, env=env)
    if expect is not None and result.returncode != expect:
        raise RuntimeError("command failed (%d): %s\nstdout: %s\nstderr: %s"
                           % (result.returncode, " ".join(args),
                              result.stdout.strip(), result.stderr.strip()))
    return result


def force_rmtree(path):
    """Remove a tree even when Git has marked its object files read-only."""
    if not os.path.exists(path):
        return
    if os.name == "nt":
        for base, _dirs, files in os.walk(path):
            for name in files:
                try:
                    os.chmod(os.path.join(base, name), stat.S_IWRITE)
                except OSError:
                    pass
    shutil.rmtree(path, ignore_errors=True)


def make_fake(directory, name, script_text):
    """Write a fake command that works on this host: a .cmd shim on Windows, a shebang elsewhere."""
    script = os.path.join(directory, name + ".py")
    with open(script, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(script_text)
    if os.name == "nt":
        shim = os.path.join(directory, name + ".cmd")
        with open(shim, "w", encoding="utf-8", newline="\r\n") as handle:
            handle.write('@"%s" "%s" %%*\r\n' % (PYTHON, script))
        return shim
    shim = os.path.join(directory, name)
    with open(shim, "w", encoding="utf-8", newline="\n") as handle:
        handle.write("#!/usr/bin/env python3\n")
        handle.write(script_text)
    os.chmod(shim, os.stat(shim).st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    return shim


FAKE_GH = r'''
import json, os, sys

args = sys.argv[1:]
if not args or args[0] != "api":
    sys.stderr.write("fake gh: only `api` is implemented\n")
    sys.exit(1)
path = args[1]
answers = json.load(open(os.environ["FAKE_GH_ANSWERS"], encoding="utf-8"))


def emit(value):
    sys.stdout.write(str(value) + "\n")
    sys.exit(0)


if "/commits/" in path:
    short = path.rsplit("/commits/", 1)[1].split("?")[0]
    emit(answers["commits"].get(short, short.ljust(40, "0")))

if "/compare/" in path:
    comparison = path.rsplit("/compare/", 1)[1].split("?")[0]
    base, head = comparison.split("...")
    for row in answers.get("compare", []):
        if row["base"] == base and row["head"] == head:
            emit(row["status"])
    sys.stderr.write("fake gh: no answer for compare %s...%s\n" % (base, head))
    sys.exit(1)

sys.stderr.write("fake gh: unhandled path %s\n" % path)
sys.exit(1)
'''

FAKE_GO = r'''
import json, os, sys

args = sys.argv[1:]
if args[:3] != ["list", "-m", "-json"]:
    sys.stderr.write("fake go: only `list -m -json` is implemented\n")
    sys.exit(1)
module, sha = args[-1].rsplit("@", 1)
if len(sha) != 40:
    sys.stderr.write("fake go: %s is not a commit SHA\n" % sha)
    sys.exit(1)
# A pseudo-version is computed from the repository the commit lives in - the replace TARGET - so
# asking for the replaced module path is a defect, not a variant. The first dry run of the release
# workflow did exactly that and failed with "unknown revision"; the fake refuses it now.
if not module.startswith("github.com/Piggy-Cat-bit-shadow/"):
    sys.stderr.write("fake go: %s is the replaced module path, not the fork\n" % module)
    sys.exit(1)
answers = json.load(open(os.environ["FAKE_GO_ANSWERS"], encoding="utf-8"))
version = answers.get(module) or "v0.0.0-20261028000000-%s" % sha[:12]
print(json.dumps({"Path": module, "Version": version}))
'''


def full(short):
    return short if len(short) == 40 else short.ljust(40, "0")


class Fixture:
    """A throwaway repository shaped like the parts of this one the freeze reads."""

    MODULES = [
        ("github.com/sagernet/sing", "Piggy-Cat-bit-shadow/sing", "dev", "111111111111"),
        ("github.com/sagernet/sing-tun", "Piggy-Cat-bit-shadow/sing-tun", "dev", "222222222222"),
        ("github.com/metacubex/utls", "Piggy-Cat-bit-shadow/utls", "main", "333333333333"),
        ("github.com/sagernet/cronet-go", "Piggy-Cat-bit-shadow/cronet-go", "main",
         "444444444444"),
        ("github.com/sagernet/cronet-go/all", "Piggy-Cat-bit-shadow/cronet-go", "main",
         "444444444444"),
    ]
    LIB_MODULES = [
        "github.com/sagernet/cronet-go/lib/android_arm64",
        "github.com/sagernet/cronet-go/lib/linux_amd64",
        "github.com/sagernet/cronet-go/lib/windows_amd64",
    ]
    LIB_PIN = "aaaaaaaaaaaa"
    CLIENTS = [
        ("clients/apple", "Piggy-Cat-bit-shadow/sing-box-for-apple", "main", "555555555555"),
        ("clients/android", "Piggy-Cat-bit-shadow/sing-box-for-android", "main",
         "666666666666"),
        ("clients/desktop", "Piggy-Cat-bit-shadow/sing-box-for-desktop", "main",
         "777777777777"),
    ]
    NESTED = ("clients/desktop", "dashboard", "Piggy-Cat-bit-shadow/sing-box-dashboard", "main",
              "cccccccccccc")
    MIRROR = ("MetaCubeX/utls", "v1.9.0-mod-meta", "dddddddddddd")

    def __init__(self, skip_test_replace=(), with_nested_submodule=True, version="0.1.99"):
        self.dir = tempfile.mkdtemp(prefix="freeze-")
        self.bin = os.path.join(self.dir, "bin")
        os.makedirs(self.bin)
        self.repo = os.path.join(self.dir, "repo")
        os.makedirs(os.path.join(self.repo, "release"))
        with open(os.path.join(self.repo, "release", "JIEJIE_VERSION"), "w",
                  encoding="utf-8", newline="\n") as handle:
            handle.write(version + "\n")

        self.answers = {"commits": {}, "compare": []}
        self.go_answers = {}
        self.skip_test_replace = skip_test_replace
        self.with_nested_submodule = with_nested_submodule
        self.gh_answers_path = os.path.join(self.dir, "gh-answers.json")
        self.go_answers_path = os.path.join(self.dir, "go-answers.json")

        self._write_manifest()
        self._write_go_mods()
        self._write_clients()
        self._commit()
        self._install_fakes()

    # -- the pin table ----------------------------------------------------------

    def pins(self):
        table = {}
        for _module, slug, branch, pin in self.MODULES:
            table[(slug, branch)] = pin
        for _path, slug, branch, pin in self.CLIENTS:
            table[(slug, branch)] = pin
        parent, _nested, slug, branch, pin = self.NESTED
        table[(slug, branch)] = pin
        slug, branch, pin = self.MIRROR
        table[(slug, branch)] = pin
        return table

    def _name_for(self, key):
        for module, slug, branch, _pin in self.MODULES:
            if (slug, branch) == key:
                return module
        for path, slug, branch, _pin in self.CLIENTS:
            if (slug, branch) == key:
                return path
        _parent, _nested, slug, branch, _pin = self.NESTED
        if (slug, branch) == key:
            return "nested"
        return None

    # -- construction ------------------------------------------------------------

    def _write_manifest(self):
        parent, nested_path, nested_slug, nested_branch, _pin = self.NESTED
        data = {
            "schema": 1,
            "go_modules": [
                {"module": module, "slug": slug, "branch": branch, "policy": "update"}
                for module, slug, branch, _pin in self.MODULES
            ],
            "cronet_native": {
                "module_prefix": LIB_PREFIX,
                "slug": "Piggy-Cat-bit-shadow/cronet-go",
                "expected_modules": len(self.LIB_MODULES),
                "policy": "controlled",
            },
            "clients": [
                {"path": path, "slug": slug, "branch": branch, "policy": "update"}
                for path, slug, branch, _pin in self.CLIENTS
            ],
            "nested": [
                {"parent": parent, "path": nested_path, "slug": nested_slug,
                 "branch": nested_branch, "policy": "report"}
            ],
            "upstream_mirrors": [
                {"slug": self.MIRROR[0], "branch": self.MIRROR[1],
                 "mirror_branch": "mirror/meta-v1.9.0"}
            ],
        }
        with open(os.path.join(self.repo, "release", "dependencies.json"), "w",
                  encoding="utf-8", newline="\n") as handle:
            json.dump(data, handle, indent=2)
            handle.write("\n")

    def _replace_lines(self, skip=()):
        lines = []
        for module, slug, _branch, pin in self.MODULES:
            if module in skip:
                continue
            lines.append("replace %s => github.com/%s v0.0.0-20261028000000-%s"
                         % (module, slug, pin))
        for module in self.LIB_MODULES:
            lines.append("replace %s => github.com/Piggy-Cat-bit-shadow/cronet-go "
                         "v0.0.0-20260929202119-%s" % (module, self.LIB_PIN))
        return lines

    def _write_go_mods(self):
        root = ["module github.com/sagernet/sing-box", "", "go 1.25.5", ""]
        root += self._replace_lines()
        root.append("")
        with open(os.path.join(self.repo, "go.mod"), "w", encoding="utf-8",
                  newline="\n") as handle:
            handle.write("\n".join(root))

        os.makedirs(os.path.join(self.repo, "test"))
        nested = ["module github.com/sagernet/sing-box/test", "", "go 1.25.5", "",
                  "replace github.com/sagernet/sing-box => ../"]
        nested += self._replace_lines(self.skip_test_replace)
        nested.append("")
        with open(os.path.join(self.repo, "test", "go.mod"), "w", encoding="utf-8",
                  newline="\n") as handle:
            handle.write("\n".join(nested))

    def _write_clients(self):
        for path, _slug, _branch, _pin in self.CLIENTS:
            os.makedirs(os.path.join(self.repo, path), exist_ok=True)
            with open(os.path.join(self.repo, path, ".keep"), "w", encoding="utf-8",
                      newline="\n") as handle:
                handle.write("placeholder; the gitlink is what matters\n")
        if self.with_nested_submodule:
            parent, nested_path, _slug, _branch, pin = self.NESTED
            desktop = os.path.join(self.repo, parent)
            sh(["git", "init", "-q"], desktop)
            with open(os.path.join(desktop, ".keep"), "w", encoding="utf-8",
                      newline="\n") as handle:
                handle.write("desktop\n")
            self._commit_in(desktop, "desktop")
            sh(["git", "update-index", "--add", "--cacheinfo", "160000", full(pin),
                nested_path], desktop)
            self._commit_in(desktop, "desktop dashboard pin", stage=False)

    def _stage_gitlinks(self):
        # The superproject tracks clients/* as gitlinks and nothing else, so a client that holds
        # only placeholder files is removed before the gitlink is written. The Desktop client is
        # the exception on purpose: it is a real (embedded) repository here, because the freeze
        # reads the nested dashboard pin out of it. `git add` stages an embedded repository as a
        # gitlink on its own, and the cacheinfo write below then pins the SHA the case chose.
        for path, _slug, _branch, _pin in self.CLIENTS:
            target = os.path.join(self.repo, path)
            if os.path.exists(os.path.join(target, ".git")):
                continue
            force_rmtree(target)
        sh(["git", "add", "-A"], self.repo)
        for path, _slug, _branch, pin in self.CLIENTS:
            sh(["git", "update-index", "--add", "--cacheinfo", "160000", full(pin), path],
               self.repo)

    def _commit(self):
        sh(["git", "init", "-q", "-b", "testing"], self.repo)
        self._stage_gitlinks()
        # No `git add -A` here: the client paths exist in the index only, and `add -A` would
        # stage their deletion - which is how the first version of this fixture produced a
        # repository with no gitlinks at all and a suite that proved nothing.
        self._commit_in(self.repo, "fixture", stage=False)

    def _commit_in(self, directory, message, stage=True):
        if stage:
            sh(["git", "add", "-A"], directory)
        sh(["git", "-c", "user.email=fixture@example.invalid", "-c", "user.name=fixture",
            "-c", "commit.gpgsign=false", "commit", "-q", "-m", message], directory)

    def _install_fakes(self):
        self._flush_answers()
        gh = make_fake(self.bin, "gh", FAKE_GH)
        go = make_fake(self.bin, "go", FAKE_GO)
        self.env = dict(os.environ)
        # By absolute path rather than by shadowing PATH: Windows resolves a bare command name to
        # `.exe` only, so a `gh.cmd` earlier on PATH would be skipped and the REAL gh would answer
        # - which is how the first version of this suite silently talked to GitHub.
        self.env["RELEASE_FREEZE_GH"] = gh
        self.env["RELEASE_FREEZE_GO"] = go
        self.env["FAKE_GH_ANSWERS"] = self.gh_answers_path
        self.env["FAKE_GO_ANSWERS"] = self.go_answers_path

    def _flush_answers(self):
        with open(self.gh_answers_path, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(self.answers, handle)
        with open(self.go_answers_path, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(self.go_answers, handle)

    # -- resolution -------------------------------------------------------------

    def write_resolution(self, changes=None, statuses=None, name="resolve.tsv"):
        """Write a recorded resolution and register the ancestry answers it implies.

        `changes` maps a module path, a client path, "nested", or a (slug, branch) tuple to a
        SHORT SHA. `statuses` maps the same key to the compare status the fake API answers with;
        the default for a changed target is "ahead", meaning the tip contains the pin.
        """
        changes = dict(changes or {})
        statuses = dict(statuses or {})
        rows = []
        for key, pin in self.pins().items():
            slug, branch = key
            short, status = self._override(key, changes, statuses, pin)
            rows.append((slug, branch, full(short)))
            self._register_answer(pin, short, status)
        path = os.path.join(self.dir, name)
        with open(path, "w", encoding="utf-8", newline="\n") as handle:
            for slug, branch, sha in rows:
                handle.write("%s\t%s\t%s\n" % (slug, branch, sha or "-"))
        return path

    def _override(self, key, changes, statuses, pin):
        for selector in (key, key[0], self._name_for(key)):
            if selector is not None and selector in changes:
                status = statuses.get(selector, statuses.get(key, "ahead"))
                return changes[selector], status
        return pin, None

    def _register_answer(self, pin, short, status):
        if short is None or status is None:
            return
        base = full(pin)
        head = full(short)
        if base == head:
            return
        for row in self.answers["compare"]:
            if row["base"] == base and row["head"] == head:
                row["status"] = status
                self._flush_answers()
                return
        self.answers["compare"].append({"base": base, "head": head, "status": status})
        self._flush_answers()

    # -- invocation -------------------------------------------------------------

    def run(self, *args, expect=0):
        result = subprocess.run([PYTHON, TOOL, "--repo", self.repo] + list(args),
                                capture_output=True, text=True, env=self.env)
        if expect is not None and result.returncode != expect:
            print("      command: %s" % " ".join(args))
            print("      exit   : %d (expected %d)" % (result.returncode, expect))
            print("      stdout : %s" % result.stdout.strip()[:4000])
            print("      stderr : %s" % result.stderr.strip()[:2000])
        return result

    def read(self, relative):
        with open(os.path.join(self.repo, relative), "r", encoding="utf-8",
                  newline="") as handle:
            return handle.read()

    def write(self, relative, text):
        with open(os.path.join(self.repo, relative), "w", encoding="utf-8",
                  newline="\n") as handle:
            handle.write(text)

    def go_shas(self, path="go.mod"):
        out = []
        for line in self.read(path).splitlines():
            if line.startswith("replace ") and LIB_PREFIX not in line:
                out.append(line.rsplit("-", 1)[-1])
        return out

    def client_pin(self, path):
        # The index, because `apply` writes gitlinks with `git update-index` and the assertion is
        # about what the next commit will contain.
        fields = sh(["git", "ls-files", "-s", "--", path], self.repo).stdout.split()
        return fields[1] if len(fields) >= 3 else None

    def nested_pin(self):
        return sh(["git", "-C", os.path.join(self.repo, self.NESTED[0]), "ls-tree", "HEAD",
                   self.NESTED[1]], self.repo).stdout.split()[2]

    def cleanup(self):
        force_rmtree(self.dir)


# ------------------------------------------------------------------------------------------------
# Cases
# ------------------------------------------------------------------------------------------------

def case_no_updates_are_idempotent():
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        result = fixture.run("check", "--resolve", resolve, expect=0)
        check("no-updates: check reports nothing to move",
              "no pin needs to move" in result.stdout, result.stdout[-400:])

        before = fixture.read("go.mod")
        result = fixture.run("apply", "--resolve", resolve, expect=0)
        check("no-updates: apply writes nothing",
              "no pin needs to move" in result.stdout and fixture.read("go.mod") == before,
              result.stdout[-400:])

        first = os.path.join(fixture.dir, "lock-a.json")
        second = os.path.join(fixture.dir, "lock-b.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", first, expect=0)
        fixture.run("snapshot", "--resolve", resolve, "--out", second, expect=0)
        with open(first, "rb") as one, open(second, "rb") as two:
            check("no-updates: the snapshot is byte-identical when nothing changed",
                  one.read() == two.read())
        result = fixture.run("verify", "--lock", first, expect=0)
        check("no-updates: verify accepts the snapshot it just wrote",
              "PASS: every pin in the tree" in result.stdout, result.stdout[-400:])
    finally:
        fixture.cleanup()


def case_one_client_behind():
    fixture = Fixture()
    try:
        new_apple = "5" * 11 + "f"
        resolve = fixture.write_resolution({"clients/apple": new_apple})
        result = fixture.run("check", "--resolve", resolve, expect=0)
        check("one-client: check names exactly one update",
              "1 pin(s) are behind" in result.stdout and "clients/apple" in result.stdout,
              result.stdout[-600:])

        fixture.run("apply", "--resolve", resolve, expect=0)
        check("one-client: apply moved the apple gitlink",
              fixture.client_pin("clients/apple") == full(new_apple),
              fixture.client_pin("clients/apple"))
        check("one-client: android and desktop gitlinks did not move",
              fixture.client_pin("clients/android") == full("666666666666")
              and fixture.client_pin("clients/desktop") == full("777777777777"))
        check("one-client: go modules were not touched",
              fixture.go_shas() == ["111111111111", "222222222222", "333333333333",
                                    "444444444444", "444444444444"],
              str(fixture.go_shas()))

        result = fixture.run("apply", "--resolve", resolve, expect=0)
        check("one-client: apply is idempotent", "no pin needs to move" in result.stdout,
              result.stdout[-300:])
    finally:
        fixture.cleanup()


def case_go_module_behind_moves_both_modules():
    fixture = Fixture()
    try:
        new_sha = "1" * 11 + "b"
        # Keyed by the FORK module path: that is the repository the pseudo-version comes from.
        fixture.go_answers["github.com/Piggy-Cat-bit-shadow/sing"] = \
            "v0.9.6-0.20261028120000-%s" % new_sha
        fixture._flush_answers()
        resolve = fixture.write_resolution({"github.com/sagernet/sing": new_sha})
        fixture.run("apply", "--resolve", resolve, expect=0)

        want = "v0.9.6-0.20261028120000-%s" % new_sha
        check("go-module: the root replace carries the canonical pseudo-version",
              want in fixture.read("go.mod"), want)
        check("go-module: the nested test module carries the same version",
              want in fixture.read("test/go.mod"), want)
        check("go-module: no other module moved",
              "222222222222" in fixture.read("go.mod") and "333333333333" in fixture.read("go.mod"))
    finally:
        fixture.cleanup()


def case_diverged_fails_closed():
    fixture = Fixture()
    try:
        tip = "9" * 11 + "e"
        resolve = fixture.write_resolution({"github.com/sagernet/sing": tip},
                                           statuses={"github.com/sagernet/sing": "diverged"})
        before_root = fixture.read("go.mod")
        before_test = fixture.read("test/go.mod")

        result = fixture.run("check", "--resolve", resolve, expect=1)
        check("diverged: check fails and names the divergent module",
              "DIVERGED" in result.stdout and "github.com/sagernet/sing" in result.stdout,
              result.stdout[-600:])

        result = fixture.run("apply", "--resolve", resolve, expect=1)
        check("diverged: apply refuses and changes nothing",
              fixture.read("go.mod") == before_root
              and fixture.read("test/go.mod") == before_test,
              result.stdout[-400:])

        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=1)
        check("diverged: snapshot refuses to freeze and writes no lock",
              not os.path.exists(lock))
    finally:
        fixture.cleanup()


def case_controlled_divergence_is_reported_not_fatal():
    """A pin whose entry DECLARES a rewritten line AND whose archive resolves may diverge.

    The cronet publish line (`go`) is rewritten every time the next generation is built: the
    pinned publish commit stops being an ancestor of the branch tip while the pin is still the
    generation this tree consumes. Treating that as fatal left two bad options - re-run a
    Chromium toolchain, or stop checking - and the pin is exactly the thing `controlled` says
    preparation must not move.

    The exemption is narrow by construction, and each half has its own negative control:
      * the declaration is per ENTRY (`rewritten_line: true`), not per policy, because
        `controlled` also covers pins that are never rewritten (wireguard-go);
      * the declaration is only usable with its evidence - the `archived_ref` must resolve to the
        commit the tree pins. A missing declaration, a missing archive row, and an archive row
        pointing at another commit each still fail closed.
    """
    archive_ref = "refs/tags/archive/pin-444444444444"
    archive_sha = full("444444444444")

    def manifest_with(declare=True, keep_policy=True):
        fixture = Fixture()
        manifest_path = os.path.join(fixture.repo, "release", "dependencies.json")
        with open(manifest_path, "r", encoding="utf-8") as handle:
            manifest = json.load(handle)
        for row in manifest["go_modules"]:
            if row["module"] in ("github.com/sagernet/cronet-go",
                                 "github.com/sagernet/cronet-go/all"):
                if keep_policy:
                    row["policy"] = "controlled"
                if declare:
                    row["rewritten_line"] = True
                    row["archived_ref"] = archive_ref
        with open(manifest_path, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(manifest, handle, indent=2)
            handle.write("\n")
        return fixture

    def append_archive(resolve_path, sha):
        with open(resolve_path, "a", encoding="utf-8", newline="\n") as handle:
            handle.write("Piggy-Cat-bit-shadow/cronet-go\t%s\t%s\n" % (archive_ref, sha))

    def diverged_resolution(fixture):
        tip = "7" * 11 + "d"
        return fixture.write_resolution(
            {"github.com/sagernet/cronet-go": tip,
             "github.com/sagernet/cronet-go/all": tip},
            statuses={"github.com/sagernet/cronet-go": "diverged",
                      "github.com/sagernet/cronet-go/all": "diverged"})

    # 1. declared + archived correctly: reported, never fatal.
    fixture = manifest_with()
    try:
        resolve = diverged_resolution(fixture)
        append_archive(resolve, archive_sha)
        before_root = fixture.read("go.mod")

        result = fixture.run("check", "--resolve", resolve, expect=0)
        check("rewritten-line: check passes and still reports the row",
              "DIVERGED" in result.stdout and "github.com/sagernet/cronet-go" in result.stdout,
              result.stdout[-600:])

        result = fixture.run("apply", "--resolve", resolve, expect=1)
        check("rewritten-line: apply still refuses to move it",
              fixture.read("go.mod") == before_root, result.stdout[-400:])

        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        with open(lock, "r", encoding="utf-8") as handle:
            data = json.load(handle)
        frozen = [row for row in data["go_modules"]
                  if row["module"] == "github.com/sagernet/cronet-go"]
        check("rewritten-line: the lock keeps the generation the tree builds",
              frozen and frozen[0]["pinned"] == "444444444444",
              str(frozen))
    finally:
        fixture.cleanup()

    # 2. a controlled pin with NO declaration still fails closed (the wireguard-go shape).
    fixture = manifest_with(declare=False)
    try:
        resolve = diverged_resolution(fixture)
        append_archive(resolve, archive_sha)
        result = fixture.run("check", "--resolve", resolve, expect=1)
        check("rewritten-line: controlled without a declaration still fails closed",
              "DIVERGED" in result.stdout and "github.com/sagernet/cronet-go" in result.stdout,
              result.stdout[-600:])
    finally:
        fixture.cleanup()

    # 2b. declared AND archived correctly, but the entry is not `controlled`: an update pin that
    # diverged must never be silently frozen, however well documented it looks.
    fixture = manifest_with(keep_policy=False)
    try:
        resolve = diverged_resolution(fixture)
        append_archive(resolve, archive_sha)
        report = os.path.join(fixture.dir, "update-policy.json")
        fixture.run("check", "--resolve", resolve, "--json", report, expect=1)
        with open(report, "r", encoding="utf-8") as handle:
            blocked = json.load(handle)
        reasons = " ".join(row.get("reason", "") for row in blocked.get("release_blockers", []))
        check("rewritten-line: a non-controlled entry is not exempt",
              "DIVERGED" in result.stdout or "human merge" in reasons, reasons or result.stdout[-400:])
    finally:
        fixture.cleanup()

    # 2c. the archive row exists but resolves to NOTHING (an empty sha): `pinned.startswith("")`
    # is True, so the old comparison granted the exemption for an empty value. A resolution that
    # names no commit cannot be evidence that a commit is reachable.
    fixture = manifest_with()
    try:
        resolve = diverged_resolution(fixture)
        with open(resolve, "a", encoding="utf-8", newline="\n") as handle:
            handle.write("Piggy-Cat-bit-shadow/cronet-go\t%s\t\n" % archive_ref)
        report = os.path.join(fixture.dir, "empty-archive.json")
        fixture.run("check", "--resolve", resolve, "--json", report, expect=1)
        with open(report, "r", encoding="utf-8") as handle:
            blocked = json.load(handle)
        reasons = " ".join(row.get("reason", "") for row in blocked.get("release_blockers", []))
        check("rewritten-line: an empty archive resolution fails closed",
              "not a 40-hex commit" in reasons, reasons)
    finally:
        fixture.cleanup()

    # 3. declared, but no archive row was resolved: the evidence is missing, so no exemption.
    fixture = manifest_with()
    try:
        resolve = diverged_resolution(fixture)
        report = os.path.join(fixture.dir, "no-archive.json")
        fixture.run("check", "--resolve", resolve, "--json", report, expect=1)
        with open(report, "r", encoding="utf-8") as handle:
            blocked = json.load(handle)
        reasons = " ".join(row.get("reason", "") for row in blocked.get("release_blockers", []))
        check("rewritten-line: a declaration whose archive did not resolve fails closed",
              "archived_ref" in reasons and "does not resolve" in reasons, reasons)
    finally:
        fixture.cleanup()

    # 3b. declared but archived_ref explicitly null (the current H2 record): there is no archive
    # of the pinned commit, so the exemption must not apply and a diverged tip is fatal.
    fixture = manifest_with()
    try:
        manifest_path = os.path.join(fixture.repo, "release", "dependencies.json")
        with open(manifest_path, "r", encoding="utf-8") as handle:
            manifest = json.load(handle)
        for row in manifest["go_modules"]:
            if row["module"] in ("github.com/sagernet/cronet-go",
                                 "github.com/sagernet/cronet-go/all"):
                row["archived_ref"] = None
        with open(manifest_path, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(manifest, handle, indent=2)
            handle.write("\n")
        resolve = diverged_resolution(fixture)
        report = os.path.join(fixture.dir, "null-archive.json")
        fixture.run("check", "--resolve", resolve, "--json", report, expect=1)
        with open(report, "r", encoding="utf-8") as handle:
            blocked = json.load(handle)
        reasons = " ".join(row.get("reason", "") for row in blocked.get("release_blockers", []))
        check("rewritten-line: an explicit null archive does not exempt a diverged pin",
              "archived_ref" in reasons and "has to stay reachable" in reasons, reasons)
    finally:
        fixture.cleanup()

    # 4. declared, archive row present but pointing at ANOTHER commit: still fatal.
    fixture = manifest_with()
    try:
        resolve = diverged_resolution(fixture)
        append_archive(resolve, full("9" * 11 + "e"))
        report = os.path.join(fixture.dir, "wrong-archive.json")
        fixture.run("check", "--resolve", resolve, "--json", report, expect=1)
        with open(report, "r", encoding="utf-8") as handle:
            blocked = json.load(handle)
        reasons = " ".join(row.get("reason", "") for row in blocked.get("release_blockers", []))
        check("rewritten-line: an archive pointing at another commit fails closed",
              "archived_ref" in reasons and "not the pinned" in reasons, reasons)
    finally:
        fixture.cleanup()


def case_report_carries_the_release_verdict():
    """The JSON the release workflow reads must carry the verdict, not only the rows.

    kernel-release.yml used to re-derive "is this tree releasable" with a jq expression of its own,
    and the two answers drifted: this tool treats a `behind` pin with policy=update as something
    `apply` moves (exit 0), while that expression treated it as fatal. On a fixed SHA the release
    job went red while `check` printed PASS. The workflow now reads `release_blockers`, so this case
    fixes what that field means for both states.
    """
    fixture = Fixture()
    try:
        new_apple = "5" * 11 + "f"
        resolve = fixture.write_resolution({"clients/apple": new_apple})
        report = os.path.join(fixture.dir, "behind.json")
        fixture.run("check", "--resolve", resolve, "--json", report, expect=0)
        with open(report, "r", encoding="utf-8") as handle:
            behind = json.load(handle)
        check("verdict: a behind pin is not a release blocker",
              behind.get("release_blockers") == [], str(behind.get("release_blockers")))
        check("verdict: the behind pin is still reported for `apply`",
              any("clients/apple" in entry for entry in behind.get("behind_updates") or []),
              str(behind.get("behind_updates")))

        diverged = fixture.write_resolution(
            {"github.com/sagernet/sing": "9" * 11 + "e"},
            statuses={"github.com/sagernet/sing": "diverged"})
        report = os.path.join(fixture.dir, "diverged.json")
        fixture.run("check", "--resolve", diverged, "--json", report, expect=1)
        with open(report, "r", encoding="utf-8") as handle:
            blocked = json.load(handle)
        check("verdict: a diverged pin is a release blocker",
              any(entry.get("target") == "github.com/sagernet/sing"
                  for entry in blocked.get("release_blockers") or []),
              str(blocked.get("release_blockers")))
    finally:
        fixture.cleanup()


def case_missing_branch_fails():
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        rows = []
        with open(resolve, "r", encoding="utf-8") as handle:
            for line in handle.read().splitlines():
                fields = line.split("\t")
                if fields[0] == "Piggy-Cat-bit-shadow/sing-tun":
                    fields[2] = "-"
                rows.append("\t".join(fields))
        with open(resolve, "w", encoding="utf-8", newline="\n") as handle:
            handle.write("\n".join(rows) + "\n")
        result = fixture.run("check", "--resolve", resolve, expect=1)
        check("missing-branch: check fails and names the repository",
              "MISSING" in result.stdout and "sing-tun" in result.stdout,
              result.stdout[-600:])
    finally:
        fixture.cleanup()


def case_nested_lag_is_reported_not_fatal():
    fixture = Fixture()
    try:
        dashboard_tip = "a" * 11 + "d"
        resolve = fixture.write_resolution({"nested": dashboard_tip})
        result = fixture.run("check", "--resolve", resolve, expect=0)
        check("nested-lag: check passes even though the nested pin is behind",
              "PASS: every target is comparable" in result.stdout, result.stdout[-500:])

        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        with open(lock, "r", encoding="utf-8") as handle:
            data = json.load(handle)
        nested = data["nested"][0]
        check("nested-lag: the lock records the nested pin and not the branch tip",
              nested["pinned"] == full("cccccccccccc") and "resolved" not in nested
              and "relation" not in nested, json.dumps(nested))
        check("nested-lag: the audit view still reports the lag",
              "clients/desktop:dashboard" in result.stdout
              and "behind" in result.stdout.lower(), result.stdout[-400:])
        check("nested-lag: the nested pin in the desktop repository was not rewritten",
              fixture.nested_pin() == full("cccccccccccc"), fixture.nested_pin())
    finally:
        fixture.cleanup()


def case_verify_catches_drift():
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        fixture.run("verify", "--lock", lock, expect=0)

        fixture.write("go.mod", fixture.read("go.mod").replace("111111111111", "111111111999"))
        result = fixture.run("verify", "--lock", lock, expect=1)
        check("drift: verify fails and names the module",
              "github.com/sagernet/sing" in result.stdout and "FAIL" in result.stdout,
              result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_verify_catches_version_drift():
    # The audit found a lock whose commit was right and whose pseudo-version carried the PREVIOUS
    # timestamp. The commit-only comparison reported PASS, because the two records agreed on
    # everything it looked at. A pseudo-version names a commit through its timestamp AND its suffix,
    # so a lock that disagrees with go.mod on either half is a record that contradicts itself.
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        fixture.run("verify", "--lock", lock, expect=0)

        # Only the timestamp changes; the commit stays exactly what the tree pins.
        with open(lock, encoding="utf-8") as handle:
            frozen = handle.read()
        drifted = frozen.replace("v0.0.0-20261028000000-222222222222",
                                 "v0.0.0-20250101000000-222222222222")
        check("version-drift: the fixture actually changed the timestamp",
              drifted != frozen, "the lock did not contain the expected pseudo-version")
        with open(lock, "w", encoding="utf-8", newline="\n") as handle:
            handle.write(drifted)

        result = fixture.run("verify", "--lock", lock, expect=1)
        check("version-drift: verify fails when the timestamp disagrees but the commit matches",
              "github.com/sagernet/sing-tun" in result.stdout and "FAIL" in result.stdout,
              result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_verify_catches_client_drift():
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        sh(["git", "update-index", "--cacheinfo", "160000", full("7" * 11 + "e"),
            "clients/desktop"], fixture.repo)
        sh(["git", "-c", "user.email=fixture@example.invalid", "-c", "user.name=fixture",
            "-c", "commit.gpgsign=false", "commit", "-q", "-m", "move desktop"], fixture.repo)
        result = fixture.run("verify", "--lock", lock, expect=1)
        check("client-drift: verify fails when a gitlink stops matching the frozen source",
              "clients/desktop" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_verify_catches_root_test_mismatch():
    fixture = Fixture(skip_test_replace=("github.com/sagernet/sing-tun",))
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        result = fixture.run("verify", "--lock", lock, expect=1)
        check("root/test: verify fails when the nested module stops replacing a fork",
              "test/go.mod does not replace it" in result.stdout, result.stdout[-600:])
    finally:
        fixture.cleanup()


def case_verify_catches_cronet_native_split():
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        fixture.write("go.mod", fixture.read("go.mod").replace(
            "v0.0.0-20260929202119-%s" % Fixture.LIB_PIN,
            "v0.0.0-20260929202119-%s" % ("b" * 12), 1))
        result = fixture.run("verify", "--lock", lock, expect=1)
        check("cronet: verify fails when one native module moves alone",
              "per-module pins disagree with the tree" in result.stdout, result.stdout[-600:])
    finally:
        fixture.cleanup()


def case_verify_accepts_recorded_mixed_cronet_native():
    """A reduced-set generation can rebuild one consumer slice while the other lib modules keep
    their old pin. The lock records the module -> SHA mapping (not just the unordered SHA set), so
    snapshot accepts it, verify passes while the mapping is exact, and a further single-module
    move without a new snapshot still fails."""
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        old_pin = "v0.0.0-20260929202119-%s" % Fixture.LIB_PIN
        rebuilt_pin = "v0.0.0-20260929202119-%s" % ("b" * 12)
        for path in ("go.mod", "test/go.mod"):
            original = fixture.read(path)
            first = original.replace(old_pin, rebuilt_pin, 1)
            check("cronet-mixed: fixture actually changed %s" % path, first != original,
                  "the expected lib pin was not present")
            fixture.write(path, first)
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        with open(lock, encoding="utf-8") as handle:
            frozen = json.load(handle)
        recorded = frozen["cronet_native"].get("module_shas") or {}
        check("cronet-mixed: lock records a per-module mapping with two generations",
              len(set(recorded.values())) == 2 and len(recorded) == len(Fixture.LIB_MODULES),
              json.dumps(frozen["cronet_native"], sort_keys=True))
        fixture.run("verify", "--lock", lock, expect=0)

        # The next move is not in the lock: the mapping must catch it, even when both its old and
        # new SHA already appear in the aggregate set.
        for path in ("go.mod", "test/go.mod"):
            original = fixture.read(path)
            fixture.write(path, original.replace(
                "v0.0.0-20260929202119-%s" % Fixture.LIB_PIN,
                "v0.0.0-20260929202119-%s" % ("b" * 12), 1))
        result = fixture.run("verify", "--lock", lock, expect=1)
        check("cronet-mixed: verify fails when the module-level mapping changes",
              "per-module pins disagree with the tree" in result.stdout, result.stdout[-800:])
    finally:
        fixture.cleanup()


def case_verify_catches_missing_fork_pin():
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        with open(lock, "r", encoding="utf-8") as handle:
            data = json.load(handle)
        data["go_modules"].append({"module": "github.com/sagernet/sing-quic",
                                   "pinned": "0" * 12, "relation": "identical"})
        with open(lock, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(data, handle, indent=2, sort_keys=True)
        result = fixture.run("verify", "--lock", lock, expect=1)
        check("missing-pin: verify fails when the lock records a module the tree does not pin",
              "github.com/sagernet/sing-quic" in result.stdout, result.stdout[-600:])
    finally:
        fixture.cleanup()


def case_apply_never_moves_controlled_pins():
    fixture = Fixture()
    try:
        new_root = "4" * 11 + "a"
        fixture.go_answers["github.com/Piggy-Cat-bit-shadow/cronet-go"] = \
            "v0.0.1-143.0.7499.109-2.0.20261028130000-%s" % new_root
        fixture.go_answers["github.com/Piggy-Cat-bit-shadow/cronet-go/all"] = \
            "v0.0.0-20261028130000-%s" % new_root
        fixture._flush_answers()
        resolve = fixture.write_resolution({
            "github.com/sagernet/cronet-go": new_root,
            "github.com/sagernet/cronet-go/all": new_root,
        })
        fixture.run("apply", "--resolve", resolve, expect=0)
        native_lines = [line for line in fixture.read("go.mod").splitlines()
                        if LIB_PREFIX in line and line.startswith("replace ")]
        check("cronet: all native replaces keep the controlled pin",
              native_lines and all(Fixture.LIB_PIN in line for line in native_lines),
              "\n".join(native_lines))
        check("cronet: the root module did move",
              new_root in fixture.read("go.mod"), fixture.read("go.mod")[-300:])
    finally:
        fixture.cleanup()


def case_verify_skips_nested_without_submodule():
    fixture = Fixture(with_nested_submodule=False)
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        with open(lock, "r", encoding="utf-8") as handle:
            data = json.load(handle)
        nested = data["nested"][0]
        check("nested-absent: the lock records no nested pin it could not read",
              nested["pinned"] is None, json.dumps(nested))
        result = fixture.run("verify", "--lock", lock, expect=0)
        check("nested-absent: verify reports SKIPPED rather than a pass",
              "SKIPPED" in result.stdout, result.stdout[-400:])
    finally:
        fixture.cleanup()


def case_verify_names_the_nested_pin_it_cannot_read():
    """A lock pin that this checkout cannot read must not be covered by a full PASS.

    This is the push-gate case, and it is not hypothetical: `verify.yml` checks out no
    submodules, so on every push `clients/desktop:dashboard` used to be listed as SKIPPED under a
    line that said "every pin in the tree is the pin the lock records". The pin was in the lock,
    the gitlink was never read, and the gate claimed it anyway. `--strict` is what the release
    path uses where the submodule IS present, so the same code has to fail there and pass there.
    """
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        parent = os.path.join(fixture.repo, fixture.NESTED[0])
        aside = parent + ".not-checked-out"
        os.rename(parent, aside)

        result = fixture.run("verify", "--lock", lock, expect=0)
        check("nested-unchecked: the gate does not claim a full pass over a pin it did not read",
              "PASS-PARTIAL" in result.stdout
              and "PASS: every pin in the tree" not in result.stdout, result.stdout[-500:])
        check("nested-unchecked: the unchecked pin is named in the verdict",
              "clients/desktop:dashboard" in result.stdout
              and "NOT CHECKED" in result.stdout, result.stdout[-500:])

        strict = fixture.run("verify", "--lock", lock, "--strict", expect=1)
        check("nested-unchecked: --strict fails closed on the pin it cannot read",
              "FAIL" in strict.stdout and "clients/desktop:dashboard" in strict.stdout,
              strict.stdout[-500:])

        os.rename(aside, parent)
        result = fixture.run("verify", "--lock", lock, "--strict", expect=0)
        check("nested-unchecked: --strict passes once the parent is checked out and matches",
              "PASS: every pin in the tree" in result.stdout, result.stdout[-400:])
    finally:
        fixture.cleanup()


def case_verify_nested_mismatch_still_fails_strict():
    """The strict path must fail for the right reason: a moved nested pin, not only a missing one."""
    fixture = Fixture()
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        parent = os.path.join(fixture.repo, fixture.NESTED[0])
        nested_path = fixture.NESTED[1]
        # Move the nested gitlink inside the Desktop repository only: the lock still records the
        # old pin, so a verifier that reads the gitlink HAS to disagree with it.
        sh(["git", "update-index", "--add", "--cacheinfo", "160000",
            full("eeeeeeeeeeee"), nested_path], parent)
        result = fixture.run("verify", "--lock", lock, "--strict", expect=1)
        check("nested-mismatch: --strict names the nested gitlink that moved",
              "clients/desktop:dashboard" in result.stdout and "FAIL" in result.stdout,
              result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_resolve_from_recorded_file():
    fixture = Fixture()
    try:
        recorded = fixture.write_resolution()
        out = os.path.join(fixture.dir, "resolved.tsv")
        result = fixture.run("resolve", "--from", recorded, "--out", out, expect=0)
        check("resolve: a recorded resolution is replayed without the network",
              "no network" in result.stdout and os.path.exists(out), result.stdout[-300:])
        with open(out, "r", encoding="utf-8") as handle:
            rows = [line.split("\t") for line in handle.read().splitlines() if line]
        declared = {(slug, branch) for slug, branch, _sha in rows}
        expected = set(fixture.pins().keys())
        check("resolve: every declared (repository, branch) is in the output",
              declared == expected, "missing %s, unexpected %s"
              % (sorted(expected - declared), sorted(declared - expected)))
    finally:
        fixture.cleanup()


def case_lock_records_the_release_version():
    fixture = Fixture(version="0.1.42")
    try:
        resolve = fixture.write_resolution()
        lock = os.path.join(fixture.dir, "lock.json")
        fixture.run("snapshot", "--resolve", resolve, "--out", lock, expect=0)
        with open(lock, "r", encoding="utf-8") as handle:
            data = json.load(handle)
        check("version: the lock names the release it was frozen for",
              data["release_version"] == "0.1.42", str(data.get("release_version")))

        # A version bump without a new freeze is a NOTE, not a failure: ordinary development
        # must not have to re-freeze on every version edit. The release workflow is what
        # requires the two to agree.
        fixture.write("release/JIEJIE_VERSION", "0.1.43\n")
        result = fixture.run("verify", "--lock", lock, expect=0)
        check("version: a newer JIEJIE_VERSION is reported without failing verify",
              "regenerate it before a release" in result.stdout, result.stdout[-400:])
    finally:
        fixture.cleanup()


def case_parse_block_form():
    fixture = Fixture()
    try:
        script = os.path.join(fixture.dir, "blockcheck.py")
        with open(script, "w", encoding="utf-8", newline="\n") as handle:
            handle.write(
                "import importlib.util\n"
                "spec = importlib.util.spec_from_file_location('rf', r'%s')\n"
                "m = importlib.util.module_from_spec(spec)\n"
                "spec.loader.exec_module(m)\n"
                "text = ('module x\\n\\nreplace (\\n\\tgithub.com/a/b => github.com/c/d '\n"
                "        'v1.2.3\\n)\\n\\nreplace github.com/e/f => github.com/g/h '\n"
                "        'v0.0.1-20260101000000-abcdefabcdef\\n')\n"
                "got = m.parse_replaces(text)\n"
                "ok = (got.get('github.com/a/b') == ('github.com/c/d', 'v1.2.3')\n"
                "      and got.get('github.com/e/f')[1].endswith('abcdefabcdef'))\n"
                "print('OK' if ok else 'BAD ' + repr(got))\n" % TOOL)
        result = sh([PYTHON, script], fixture.dir)
        check("parser: both the single-line and the block replace form are read",
              result.stdout.strip() == "OK", result.stdout.strip())
    finally:
        fixture.cleanup()



def case_lock_is_stable_when_only_a_branch_tip_moves():
    fixture = Fixture()
    try:
        first_resolve = fixture.write_resolution(name="resolve-a.tsv")
        first = os.path.join(fixture.dir, "lock-a.json")
        fixture.run("snapshot", "--resolve", first_resolve, "--out", first, expect=0)

        # The utls branch moves; nothing in this tree does. A preparation must not produce a commit
        # for that - which is only true if the lock does not record the branch tip.
        moved = fixture.write_resolution({"github.com/metacubex/utls": "3" * 11 + "f"},
                                         name="resolve-b.tsv")
        second = os.path.join(fixture.dir, "lock-b.json")
        fixture.run("snapshot", "--resolve", moved, "--out", second, expect=0)
        with open(first, "rb") as one, open(second, "rb") as two:
            check("idempotency: a branch-tip move alone does not change the committed lock",
                  one.read() == two.read())
    finally:
        fixture.cleanup()


def main():
    cases = [
        case_no_updates_are_idempotent,
        case_one_client_behind,
        case_go_module_behind_moves_both_modules,
        case_diverged_fails_closed,
        case_controlled_divergence_is_reported_not_fatal,
        case_missing_branch_fails,
        case_nested_lag_is_reported_not_fatal,
        case_verify_catches_drift,
        case_verify_catches_version_drift,
        case_verify_catches_client_drift,
        case_verify_catches_root_test_mismatch,
        case_verify_catches_cronet_native_split,
        case_verify_accepts_recorded_mixed_cronet_native,
        case_verify_catches_missing_fork_pin,
        case_apply_never_moves_controlled_pins,
        case_verify_skips_nested_without_submodule,
        case_verify_names_the_nested_pin_it_cannot_read,
        case_verify_nested_mismatch_still_fails_strict,
        case_resolve_from_recorded_file,
        case_lock_records_the_release_version,
        case_parse_block_form,
        case_lock_is_stable_when_only_a_branch_tip_moves,
        case_report_carries_the_release_verdict,
    ]
    for case in cases:
        print("--- %s" % case.__name__)
        try:
            case()
        except Exception as error:  # noqa: BLE001 - a case that raises is a failed case
            check(case.__name__ + " (raised)", False, "%s: %s" % (type(error).__name__, error))
    print()
    print("%d passed, %d failed" % (PASSED, FAILED))
    return 1 if FAILED else 0


if __name__ == "__main__":
    sys.exit(main())
