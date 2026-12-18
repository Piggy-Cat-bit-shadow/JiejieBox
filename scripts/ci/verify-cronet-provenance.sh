#!/usr/bin/env bash
# Proves which cronet native archive a release build actually links.
#
# # Why this is a release gate and not a formality
#
# cronet-go is not one module. The repository root, `all`, and every `lib/<os>_<arch>` are separate
# Go modules, and a `replace` written for one of them is not inherited by the others. A fork can
# therefore be pinned in the root - source says fork - while a nested module still resolves to
# upstream, and the link quietly puts a fork wrapper on a native archive it was never tested with.
#
# The construction this repository uses is deliberate and is what this gate checks: the module
# PATHS stay upstream (`github.com/sagernet/cronet-go/...`) so imports need no rewriting, and every
# one of them carries its own `replace` to the fork. A module path alone therefore proves nothing -
# the resolved replacement is the fact.
#
# # What it checks
#
#   1. every cronet-go module in the resolved graph has a replace, and the replace is the fork;
#   2. the native archive each replaced module provides, by path, size and SHA256;
#   3. against `release/cronet-provenance.txt` (recorded, checked into the repository), so an
#      archive that changed under a fixed version cannot pass unnoticed.
#
# Usage:
#   scripts/ci/verify-cronet-provenance.sh apple|android|linux|windows [arch]
#   scripts/ci/verify-cronet-provenance.sh --record apple|android|linux|windows [arch]
#   scripts/ci/verify-cronet-provenance.sh --require-archives apple
#
# Two levels, because they can be checked in different places:
#
#   pins    every cronet module in the resolved graph must replace to the fork. This needs only the
#           module graph, so it runs anywhere including a CI runner that has never built Apple.
#   bytes   the archive each replaced module provides must match release/cronet-provenance.txt.
#           This needs the modules present locally, which is true on a machine that has built the
#           platform - so a release passes --require-archives and a runner without them reports
#           that it could not check, rather than failing for not having them or passing silently.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."

fork="github.com/Piggy-Cat-bit-shadow/cronet-go"
tags="$(cat release/DEFAULT_BUILD_TAGS_OTHERS)"

record=0
require_archives=0
while [ $# -gt 0 ]; do
    case "$1" in
        --record) record=1; shift ;;
        --require-archives) require_archives=1; shift ;;
        *) break ;;
    esac
done

platform="${1:-apple}"
arch="${2:-}"

# The slices each platform's build profile consumes, and therefore the archives its manifest must
# bind. A manifest is a BYTE record, not a claim that every line is shipped:
#
#   apple    five Apple-family modules; the two shipped products (iOS arm64 IPA, macOS arm64 DMG)
#            link ios_arm64 and darwin_arm64, the other three are dependency inventory.
#   windows  both Windows modules; only windows_amd64 is a shipped product (sing-box.exe).
#   android  android_arm64 + android_amd64: the 2026-12-18 formal consumer matrix includes both
#            Android ABI families (main AAR, SFA, Satelite); both rebuilt targets are verified
#            against their real bytes. The other Android ABIs are inventory only. The legacy AAR
#            carries no with_naive_outbound.
#   linux    linux_amd64 only: there is no Linux cronet product; the one build profile that links
#            the archive is verify.yml's artifact probe on ubuntu-latest.
#
# Scoping the two new manifests to the real consumer is deliberate. `--record linux` with the old
# `lib/linux_*` glob would have recorded all sixteen Linux modules as "a release build links them",
# which is false: no Linux product links cronet.
#
# # Why each platform has its own manifest
#
# The manifest records "the bytes THIS product links", and different products link different
# archives: Apple's run has no windows slice, the desktop run has no darwin slice. Keeping one file
# for all of them made the check pass only while exactly one platform's modules were present,
# because the comparison below treats a recorded archive that is not in this platform's set as a
# FAIL. The Apple file keeps its historical name so the existing release gate and its evidence stay
# valid; the others are named after their platform.
case "$platform" in
    apple)   globs=('lib/darwin_*' 'lib/ios_*'); goos="darwin";  manifest="release/cronet-provenance.txt" ;;
    android) globs=('lib/android_arm64' 'lib/android_amd64'); goos="android"; manifest="release/cronet-provenance-android.txt" ;;
    linux)   globs=('lib/linux_amd64');          goos="linux";   manifest="release/cronet-provenance-linux.txt" ;;
    windows) globs=('lib/windows_*');            goos="windows"; manifest="release/cronet-provenance-windows.txt" ;;
    *) echo "unknown platform '$platform' (apple|android|linux|windows)" >&2; exit 2 ;;
esac

# sha256_of prints the SHA-256 of one file using whatever tool this host has.
#
# The release gate runs on the machines that PRODUCE the slices, and the Windows build host ships a
# Git Bash without coreutils: `shasum` does not exist there, so the previous single implementation
# made the gate fail with "command not found" on the one host that can check the Windows bytes.
# The recorded fact is the hex digest, so any of these tools produces the same manifest line.
#
# # Why the file is fed on stdin, not passed as an argument
#
# `go list -m -f {{.Dir}}` prints a WINDOWS path on Windows, and backslashes in a filename make GNU
# coreutils escape the whole output line: it prefixes the DIGEST with a backslash and escapes the
# name. The first field then reads "\8e5d33..." and every archive looks changed. Reading the file
# from stdin removes the filename from the output, so the digest is the whole line on every host and
# in every tool. Measured on this repository's Windows host: sha256sum on the argument produced
# "\8e5d330e..."; on stdin it produced "8e5d330e...", matching openssl and certutil.
sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum < "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 < "$1" | awk '{print $1}'
    elif command -v openssl >/dev/null 2>&1; then
        openssl dgst -sha256 "$1" | awk '{print $NF}'
    elif command -v certutil >/dev/null 2>&1; then
        # Windows: certutil wraps the digest over several lines and prints it upper-case.
        certutil -hashfile "$1" SHA256 | grep -E '^[0-9A-Fa-f]{16,}$' | tr -d ' \r' | tr 'A-F' 'a-f'
    else
        echo "no SHA-256 tool available (sha256sum, shasum, openssl, certutil)" >&2
        return 1
    fi
}

echo "cronet provenance: platform=${platform} arch=${arch:-all} goos=${goos}"
echo "  profile tags: ${tags}"

# 1. The resolved graph, as the module system sees it, with each replacement.
unreplaced=0
not_fork=0
module_lines=()
archive_lines=()
cgo_link_hits=()
while IFS= read -r path; do
    [ -n "$path" ] || continue
    resolved="$(GOOS="$goos" go list -tags "$tags" -m -f '{{.Path}}{{if .Replace}} => {{.Replace.Path}}@{{.Replace.Version}}{{else}} => NONE{{end}}' "$path" 2>/dev/null || true)"
    [ -n "$resolved" ] || continue
    module_lines+=("$resolved")
    case "$resolved" in
        *"=> NONE"*) unreplaced=$((unreplaced + 1)); continue ;;
    esac
    case "$resolved" in
        *"=> ${fork}"*) ;;
        *) not_fork=$((not_fork + 1)) ;;
    esac

    # 2. Only the slices this platform links, and only through the replaced module directory.
    for glob in "${globs[@]}"; do
        case "$path" in
            */$glob) ;;
            *) continue ;;
        esac
        dir="$(GOOS="$goos" go list -tags "$tags" -m -f '{{.Dir}}' "$path" 2>/dev/null || true)"
        [ -n "$dir" ] && [ -d "$dir" ] || continue
        while IFS= read -r archive; do
            [ -n "$archive" ] || continue
            size="$(wc -c < "$archive" | tr -d ' ')"
            hash="$(sha256_of "$archive")"
            relative="$(basename "$archive")"
            archive_lines+=("$path $relative $size $hash")
        done < <(find "$dir" -maxdepth 1 \( -name 'libcronet.a' -o -name 'libcronet.dll' \) 2>/dev/null | sort)
        # 3. The cgo link directive must name the archive by PATH, not with `-l:<name>`.
        #
        # Go 1.27.4 rejects `-l:<filename>` outright, and go.mod pins `toolchain go1.27.4` (the
        # "toolchain directive is the toolchain that runs" step asserts the running one). The pin
        # fixed this on 2026-11-16; a rollback to a revision from before that date would make every
        # Darwin/Android build fail at link time, and NO push gate compiles that cgo path today:
        # Linux strips with_naive_outbound, Windows builds with_purego, and Darwin/Android link only
        # in the release builds. Checking the directive here catches the rollback at the pin change
        # itself, on every platform's provenance run.
        while IFS= read -r directive_file; do
            [ -n "$directive_file" ] && cgo_link_hits+=("$directive_file")
        done < <(grep -rlE '^(// )?#cgo.*-l:' "$dir" --include='*.go' 2>/dev/null | sort | head -5)
    done
done < <(GOOS="$goos" go list -tags "$tags" -m -f '{{.Path}}' all 2>/dev/null | grep 'cronet-go' || true)

if [ "${#module_lines[@]}" -eq 0 ]; then
    echo "FAIL: no cronet-go module resolved for this profile, so nothing can be proven." >&2
    exit 1
fi

printf '  modules (%d):\n' "${#module_lines[@]}"
printf '    %s\n' "${module_lines[@]}"

if [ "$unreplaced" -ne 0 ]; then
    echo "FAIL: $unreplaced cronet-go module(s) have no replace directive." >&2
    echo "      A nested module does not inherit the root module's replace, so this links upstream" >&2
    echo "      while the source says fork." >&2
    exit 1
fi
if [ "$not_fork" -ne 0 ]; then
    echo "FAIL: $not_fork cronet-go module(s) replace to something other than the fork." >&2
    exit 1
fi
echo "  every resolved cronet module replaces to the fork"

if [ "${#cgo_link_hits[@]}" -ne 0 ]; then
    echo "FAIL: a resolved cronet module still links its archive with the '-l:<name>' cgo form." >&2
    echo "      Go 1.27.4 (the toolchain go.mod pins) rejects it, so every cgo build of this" >&2
    echo "      platform would fail at link time - and no push gate compiles that path." >&2
    printf '      %s\n' "${cgo_link_hits[@]}" >&2
    exit 1
fi
echo "  every resolved cronet module links its archive by path (no '-l:' cgo form)"

if [ "${#archive_lines[@]}" -eq 0 ]; then
    if [ "$require_archives" -eq 1 ]; then
        echo "FAIL: no native cronet archive found for the slices this platform links." >&2
        echo "      The pins are correct, but nothing could be compared against them, and a" >&2
        echo "      release must prove the bytes it links." >&2
        exit 1
    fi
    echo "SKIP: the modules for this platform are not in the local cache, so only the pins were" 
    echo "      checked. A machine that has built this platform checks the archive bytes."
    exit 0
fi
printf '  native archives linked by this platform (%d):\n' "${#archive_lines[@]}"
printf '    %s\n' "${archive_lines[@]}"

# 3. Record, or compare.
if [ "$record" -eq 1 ]; then
    {
        echo "# Native cronet archives a release build links, by module path and content."
        echo "#"
        echo "# The module paths are upstream by design; every one of them is replaced with the fork"
        echo "# in go.mod, and this file records WHICH BYTES that resolved to. Regenerate only when"
        echo "# the cronet pin changes:"
        echo "#"
        echo "#   scripts/ci/verify-cronet-provenance.sh --record ${platform}${arch:+ $arch}"
        echo "#"
        echo "# Platform: ${platform} (one manifest per product; see the script's case statement)."
        echo "#"
        echo "# Format: <module-path> <archive> <size-bytes> <sha256>"
        printf '%s\n' "${archive_lines[@]}"
    } > "$manifest"
    echo "  recorded ${#archive_lines[@]} archive(s) in $manifest"
    exit 0
fi

if [ ! -f "$manifest" ]; then
    echo "FAIL: $manifest is missing; record it with --record" >&2
    exit 1
fi

status=0
checked=0
while IFS= read -r expected; do
    case "$expected" in ''|'#'*) continue ;; esac
    checked=$((checked + 1))
    matched=0
    for actual in "${archive_lines[@]}"; do
        if [ "$actual" = "$expected" ]; then
            matched=1
            break
        fi
    done
    if [ "$matched" -eq 1 ]; then
        echo "  ok   $expected"
    else
        echo "  FAIL expected: $expected" >&2
        status=1
    fi
done < "$manifest"

if [ "$checked" -eq 0 ]; then
    echo "FAIL: $manifest records nothing" >&2
    status=1
fi

if [ "$status" -eq 0 ]; then
    echo "cronet provenance: PASS - the linked archives are the ones the release recorded"
else
    echo "cronet provenance: FAIL - resolved instead:" >&2
    printf '  %s\n' "${archive_lines[@]}" >&2
fi
exit "$status"
