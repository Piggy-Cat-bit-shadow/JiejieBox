#!/usr/bin/env bash
# Verifies a SIGNED Apple artifact against its provisioning profiles.
#
# Usage: verify-apple-signed-artifact.sh <ios-ipa|macos-dmg> <path>
#
# # What this checks, and why each check exists
#
# A signature that verifies is not evidence that the app can run. codesign will
# happily report "valid" for an app whose App Group differs from its extension's,
# or whose entitlements exceed what the profile authorises - and both of those fail
# only once the app is on a device:
#
#   - a mismatched App Group produces a container the extension cannot open, which
#     is the failure actually observed while debugging this client;
#   - an entitlement outside the profile is rejected at install time, or the
#     capability is silently unavailable at runtime.
#
# So this goes further than `codesign --verify`:
#
#   1. every nested code object is verified individually (not just --deep);
#   2. the SIGNED entitlements are read back from each binary, since that is what
#      iOS and macOS actually honour - not the .entitlements source file;
#   3. the embedded provisioning profile is parsed;
#   4. entitlements are compared against the profile, so nothing claims more than
#      the profile grants;
#   5. the App Group is compared across the host app and every extension, because
#      they must agree.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

artifact_kind="${1:?usage: verify-apple-signed-artifact.sh <ios-ipa|macos-dmg|ios-archive> <path>}"
artifact_path="${2:?usage: verify-apple-signed-artifact.sh <ios-ipa|macos-dmg|ios-archive> <path>}"

eval "$("$root/scripts/ci/apple-signing-config.sh")"

# The artifact must exist BEFORE the mode branch. The unsigned path used to print SKIP and exit 0
# first, so a missing file passed a step whose entire purpose is to look at it.
if [ ! -e "$artifact_path" ]; then
  echo "FAIL: $artifact_path does not exist" >&2
  exit 1
fi

work="$(mktemp -d)"
cleanup() {
  # Detach any mounted image before removing the scratch directory.
  if [ -n "${mounted_at:-}" ] && [ -d "$mounted_at" ]; then
    hdiutil detach "$mounted_at" >/dev/null 2>&1 || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT

fail=0
note() { echo "  $*"; }
problem() { echo "  FAIL: $*" >&2; fail=1; }

# ---------------------------------------------------------------------------
# UNSIGNED / AD-HOC MODE
# ---------------------------------------------------------------------------
#
# `APPLE_SIGNING_MODE=unsigned` means no Apple identity was used, so the checks further down -
# signed entitlements, provisioning profiles, App Group and team agreement - have nothing to compare
# against. That is NOT the same as having nothing to check, and this script used to treat it as
# such: it printed SKIP and exited 0 before it had looked at the file at all, so a missing,
# truncated or not-an-image DMG passed the one step whose job is to verify it.
#
# What is proved here instead:
#
#   * the artifact exists, is non-empty, and - for a DMG - is a real UDIF image (the 512-byte 'koly'
#     trailer at the end). These need no Apple tools and run on ANY host;
#   * on macOS, additionally: the image's own checksum (hdiutil verify), that it mounts, that it
#     holds exactly one application bundle at its root, that the bundle has the executable its
#     Info.plist names, that the executable is arm64, and what its code signature state is -
#     none (unsigned), ad-hoc, or a real Apple identity, which would contradict the declared mode;
#   * and what could NOT be checked is NAMED as not executed, never rounded up to PASS.
#
# The verdict below is deliberately not the word PASS. An unsigned artifact's result is "the
# structural checks passed and the signing checks do not apply"; calling that PASS is how the
# previous SKIP became a green step on a release page that claimed verification.

host_is_macos() { [ "$(uname -s 2>/dev/null || echo unknown)" = "Darwin" ]; }

# unsigned_structure <kind> <path> - the checks that need no Apple tooling.
unsigned_structure() {
  local kind="$1" path="$2" size magic
  if [ -d "$path" ]; then
    [ "$kind" = "ios-archive" ] || problem "$(basename "$path") is a directory, which is not a $kind artifact"
    return 0
  fi
  size="$(wc -c < "$path" | tr -d ' ')"
  if [ "$size" -le 0 ]; then
    problem "$(basename "$path") is empty (0 bytes)"
    return 0
  fi
  note "size: $size bytes"
  case "$kind" in
    macos-dmg)
      case "$path" in
        *.dmg) ;;
        *) problem "$(basename "$path") does not end in .dmg"; return 0 ;;
      esac
      if [ "$size" -le 512 ]; then
        problem "$(basename "$path") is too small to be a disk image"
        return 0
      fi
      # A DMG is a UDIF image: the last 512 bytes are the trailer and start with 'koly'.
      magic="$(od -An -tx1 -j $((size - 512)) -N 4 "$path" | tr -d ' \n')"
      if [ "$magic" = "6b6f6c79" ]; then
        note "UDIF disk image: koly trailer present"
      else
        problem "$(basename "$path") has no UDIF trailer (magic '$magic'), so it is not a disk image"
      fi
      ;;
    ios-ipa)
      case "$path" in
        *.ipa) ;;
        *) problem "$(basename "$path") does not end in .ipa" ;;
      esac
      # An IPA is a ZIP with the app under Payload/. The central directory is read rather than the
      # payload, so a truncated archive is refused without unpacking anything.
      #
      # `unzip` is not guaranteed: the macOS runner image this pipeline uses has been measured
      # without it (run 47531355308, apple/libbox: the accept case failed while the missing-artifact
      # and no-Payload cases passed, which is what a missing LISTER looks like). python3 is present
      # wherever this pipeline runs and reads the same central directory, so the check asks either
      # one and fails only when neither can answer.
      ipa_names=""
      if command -v unzip >/dev/null 2>&1; then
        ipa_names="$(unzip -l "$path" 2>/dev/null || true)"
      fi
      if [ -z "$ipa_names" ] && command -v python3 >/dev/null 2>&1; then
        ipa_names="$(python3 - "$path" <<'PY' 2>/dev/null || true
import sys, zipfile
try:
    with zipfile.ZipFile(sys.argv[1]) as archive:
        print("\n".join(archive.namelist()))
except Exception:
    pass
PY
)"
      fi
      if [ -z "$ipa_names" ]; then
        problem "$(basename "$path") could not be listed (neither unzip nor python3 is available)"
      # `unzip -l` pads the name column with spaces, the python fallback prints one bare name per
      # line, so the entry must be matchable after whitespace, after a slash, or at line start.
      # A here-string is deliberate: with a real IPA the listing is larger than a pipe buffer,
      # grep -q exits on the first match, and the producer's SIGPIPE turned this match into a
      # false "no Payload/*.app entry" failure under `set -o pipefail`.
      elif grep -Eq '(^|[[:space:]/])Payload/[^/]+\.app/' <<< "$ipa_names"; then
        note "ZIP structure: Payload/*.app present"
      else
        problem "$(basename "$path") holds no Payload/*.app entry"
      fi
      ;;
    ios-archive)
      if [ -d "$path/Products/Applications" ]; then
        note "archive: Products/Applications present"
      else
        problem "$(basename "$path") holds no Products/Applications directory"
      fi
      ;;
  esac
}

# unsigned_macos_app <mount point> - the bundle checks that need macOS.
unsigned_macos_app() {
  local mount="$1" apps count app exe binary archs
  apps="$(find "$mount" -maxdepth 1 -name '*.app' -type d | sort)"
  count="$(printf '%s\n' "$apps" | grep -c . || true)"
  if [ "$count" -ne 1 ]; then
    problem "the image holds $count application bundle(s) at its root, expected exactly 1"
    return 0
  fi
  app="$apps"
  note "app bundle: $(basename "$app")"
  if [ ! -f "$app/Contents/Info.plist" ]; then
    problem "$(basename "$app") has no Contents/Info.plist"
    return 0
  fi
  exe="$(plutil -extract CFBundleExecutable raw -o - "$app/Contents/Info.plist" 2>/dev/null || true)"
  if [ -z "$exe" ]; then
    problem "$(basename "$app") declares no CFBundleExecutable"
    return 0
  fi
  binary="$app/Contents/MacOS/$exe"
  if [ ! -f "$binary" ]; then
    problem "$(basename "$app") has no executable at Contents/MacOS/$exe"
    return 0
  fi
  note "executable: $exe"
  archs="$(lipo -archs "$binary" 2>/dev/null || true)"
  case " $archs " in
    *" arm64 "*) note "architecture: $archs" ;;
    *) problem "Contents/MacOS/$exe is not arm64 (lipo reports '$archs')" ;;
  esac
  if [ -L "$mount/Applications" ]; then
    note "installer layout: /Applications symlink present"
  else
    note "installer layout: no /Applications symlink (the drag-to-install hint is absent)"
  fi
  # The signature state is this mode's own subject, so it is READ rather than assumed.
  if codesign --verify --strict "$app" >/dev/null 2>&1; then
    local detail team
    detail="$(codesign -dv --verbose=2 "$app" 2>&1 || true)"
    if grep -q 'Signature=adhoc' <<< "$detail"; then
      note "code signature: AD-HOC only - no Apple identity or notarization, so a copy carrying the"
      note "  quarantine attribute is refused by Gatekeeper until the user overrides it. That is a"
      note "  documented limitation of the unsigned flow, not a defect of this image."
    else
      team="$(printf '%s' "$detail" | sed -n 's/^TeamIdentifier=//p' | head -1)"
      problem "the bundle carries a real code signature (team '${team:-<none>}') while APPLE_SIGNING_MODE=unsigned. The artifact does not match its declared mode."
    fi
  else
    note "code signature: none (unsigned, as declared)"
  fi
}

unsigned_verify() {
  echo "verify-apple-signed-artifact: $artifact_kind - UNSIGNED MODE ($APPLE_SIGNING_MODE)"
  echo "  no Apple identity is configured: there is no signature, entitlement or profile to check"

  unsigned_structure "$artifact_kind" "$artifact_path"

  case "$artifact_kind" in
    macos-dmg)
      if host_is_macos && command -v hdiutil >/dev/null 2>&1; then
        if hdiutil verify "$artifact_path" >/dev/null 2>&1; then
          note "hdiutil verify: image checksum ok"
        else
          problem "hdiutil verify failed: the image is corrupt"
        fi
        mount_point="$work/mnt"
        mkdir -p "$mount_point"
        if hdiutil attach "$artifact_path" -mountpoint "$mount_point" -nobrowse -readonly >/dev/null 2>&1; then
          mounted_at="$mount_point"
          unsigned_macos_app "$mount_point"
        else
          problem "hdiutil attach failed: the image cannot be mounted"
        fi
      else
        note "NOT EXECUTED on this host: image checksum, mount, contents, architecture, signature"
        note "  (they need macOS: hdiutil, lipo, codesign). This is NOT a PASS for those checks."
      fi
      ;;
    ios-ipa)
      note "NOT EXECUTED for an unsigned IPA: the payload is not inspected for identity or entitlements"
      note "  (an unsigned IPA has none to inspect; re-sign it and verify the signed result)"
      ;;
  esac

  if [ "$fail" -ne 0 ]; then
    echo "verify-apple-signed-artifact: FAIL (unsigned mode: a structural check above failed)" >&2
    return 1
  fi
  echo "verify-apple-signed-artifact: UNSIGNED MODE - every executable check passed"
  echo "  NOT EXECUTED (this mode): signed entitlements, provisioning profiles, App Group, team identity."
  echo "  Nothing here proves a signature, an entitlement or an installable device build."
  return 0
}

if [ "$APPLE_SIGNING_MODE" = "unsigned" ]; then
  unsigned_rc=0
  unsigned_verify || unsigned_rc=$?
  exit "$unsigned_rc"
fi

# entitlements_of prints the SIGNED entitlements of a code object as a plist.
entitlements_of() {
  codesign -d --entitlements :- "$1" 2>/dev/null || true
}

# plist_value reads a top-level key from a plist on stdin.
plist_value() {
  python3 -c '
import plistlib, sys
key = sys.argv[1]
data = sys.stdin.buffer.read()
if not data.strip():
    print(""); raise SystemExit
try:
    plist = plistlib.loads(data)
except Exception:
    print(""); raise SystemExit
value = plist.get(key)
if isinstance(value, list):
    print("\n".join(str(v) for v in value))
elif value is None:
    print("")
else:
    print(value)
' "$1"
}

# profile_entitlements prints the Entitlements dict of an embedded profile.
profile_entitlements() {
  security cms -D -i "$1" 2>/dev/null | plutil -convert xml1 -o - - 2>/dev/null || true
}

echo "verify-apple-signed-artifact: $artifact_kind"

# ---------------------------------------------------------------------------
# Extract, and collect the code objects that must each be checked.
# ---------------------------------------------------------------------------
declare -a objects=()

if [ "$artifact_kind" = "ios-archive" ]; then
  # A TestFlight archive is already an expanded directory.
  app="$(find "$artifact_path/Products/Applications" -maxdepth 1 -name '*.app' -type d 2>/dev/null | head -1)"
  [ -n "$app" ] || { echo "FAIL: the archive contains no application bundle" >&2; exit 1; }
  note "archive: $(basename "$artifact_path")"
  note "app: $(basename "$app")"

  objects+=("$app")
  while IFS= read -r nested; do
    objects+=("$nested")
  done < <(find "$app/PlugIns" -maxdepth 1 -name '*.appex' -type d 2>/dev/null | sort)
  while IFS= read -r fw; do
    objects+=("$fw")
  done < <(find "$app/Frameworks" -maxdepth 1 -name '*.framework' -type d 2>/dev/null | sort)
elif [ "$artifact_kind" = "ios-ipa" ]; then
  unzip -q "$artifact_path" -d "$work/ipa"
  app="$(find "$work/ipa/Payload" -maxdepth 1 -name '*.app' -type d | head -1)"
  [ -n "$app" ] || { echo "FAIL: the IPA contains no Payload/*.app" >&2; exit 1; }
  note "app: $(basename "$app")"

  objects+=("$app")
  while IFS= read -r nested; do
    objects+=("$nested")
  done < <(find "$app/PlugIns" -maxdepth 1 -name '*.appex' -type d 2>/dev/null | sort)
  while IFS= read -r fw; do
    objects+=("$fw")
  done < <(find "$app/Frameworks" -maxdepth 1 -name '*.framework' -type d 2>/dev/null | sort)
else
  mount_point="$work/mnt"
  mkdir -p "$mount_point"
  hdiutil attach "$artifact_path" -mountpoint "$mount_point" -nobrowse -readonly >/dev/null
  mounted_at="$mount_point"
  app="$(find "$mount_point" -maxdepth 1 -name '*.app' -type d | head -1)"
  [ -n "$app" ] || { echo "FAIL: the DMG contains no .app" >&2; exit 1; }
  note "app: $(basename "$app")"

  objects+=("$app")
  while IFS= read -r nested; do
    objects+=("$nested")
  done < <(find "$app/Contents/PlugIns" "$app/Contents/Library/SystemExtensions" \
             -maxdepth 1 \( -name '*.appex' -o -name '*.systemextension' \) -type d 2>/dev/null | sort)
  while IFS= read -r helper; do
    objects+=("$helper")
  done < <(find "$app/Contents/Helpers" -maxdepth 1 -type f -perm +111 2>/dev/null | sort)
  while IFS= read -r fw; do
    objects+=("$fw")
  done < <(find "$app/Contents/Frameworks" -maxdepth 1 -name '*.framework' -type d 2>/dev/null | sort)
fi

# ---------------------------------------------------------------------------
# 1. Each code object must have a valid signature.
# ---------------------------------------------------------------------------
echo "  signature verification (per object, not --deep):"
for obj in "${objects[@]}"; do
  rel="${obj#$app/}"
  [ "$rel" = "$obj" ] && rel="(app)"
  if codesign --verify --strict "$obj" >/dev/null 2>&1; then
    note "ok: $rel"
  else
    problem "$rel has an invalid signature"
  fi
done

# The whole bundle must verify too, for the seal over its contents.
if ! codesign --verify --deep --strict "$app" >/dev/null 2>&1; then
  problem "the bundle seal does not verify (--deep)"
fi

# ---------------------------------------------------------------------------
# 2. Read back the SIGNED entitlements and compare App Groups.
# ---------------------------------------------------------------------------
echo "  signed entitlements:"
declare -a group_values=()
declare -a app_id_values=()
declare -a team_values=()

for obj in "${objects[@]}"; do
  rel="${obj#$app/}"
  [ "$rel" = "$obj" ] && rel="(app)"
  ent="$(entitlements_of "$obj")"

  if [ -z "$ent" ]; then
    # Frameworks and helpers legitimately may carry no entitlements.
    note "$rel: (no entitlements)"
    continue
  fi

  grp="$(printf '%s' "$ent" | plist_value com.apple.security.application-groups | head -1)"
  appid="$(printf '%s' "$ent" | plist_value application-identifier | head -1)"
  team="$(printf '%s' "$ent" | plist_value com.apple.developer.team-identifier | head -1)"
  ne="$(printf '%s' "$ent" | plist_value com.apple.developer.networking.networkextension | tr '\n' ',' | sed 's/,$//')"

  note "$rel:"
  [ -n "$grp" ] && { note "    app group: $grp"; group_values+=("$grp"); }
  [ -n "$appid" ] && { note "    app id:    $appid"; app_id_values+=("$appid"); }
  [ -n "$team" ] && { note "    team:      $team"; team_values+=("$team"); }
  [ -n "$ne" ] && note "    network extension: $ne"

  # Multicast must not appear when the switch is off.
  if [ "$APPLE_ENABLE_MULTICAST" = "false" ]; then
    if grep -q "com.apple.developer.networking.multicast" <<< "$ent"; then
      problem "$rel carries the multicast entitlement while APPLE_ENABLE_MULTICAST=false"
    fi
  fi

  # The tunnel capability must survive.
  case "$obj" in
    *.appex)
      if [ "$artifact_kind" = "ios-ipa" ]; then
        if ! grep -q "packet-tunnel-provider" <<< "$ent"; then
          # Only the packet tunnel extension needs it; UI extensions do not.
          if grep -q "networkextension" <<< "$ne"; then
            problem "$rel has a network extension entitlement without packet-tunnel-provider"
          fi
        fi
      fi
      ;;
  esac
done

# --- App Group must be identical across the app and its extensions -----------
if [ "${#group_values[@]}" -gt 0 ]; then
  unique_groups="$(printf '%s\n' "${group_values[@]}" | sort -u)"
  count="$(printf '%s\n' "$unique_groups" | wc -l | tr -d ' ')"
  if [ "$count" != "1" ]; then
    problem "the signed objects disagree on the App Group:"
    printf '%s\n' "$unique_groups" | sed 's/^/        /' >&2
    echo "        The host app and its extensions must share exactly one group," >&2
    echo "        or the extension cannot open the app's container at runtime." >&2
  else
    note "App Group consistent across all signed objects: $unique_groups"
    if [ -n "${APPLE_APP_GROUP_ID:-}" ] && [ "$unique_groups" != "$APPLE_APP_GROUP_ID" ]; then
      problem "the signed App Group ($unique_groups) is not the configured one ($APPLE_APP_GROUP_ID)"
    fi
  fi
else
  problem "no signed object carries an App Group"
fi

# --- every object must belong to the configured team -------------------------
if [ "${#team_values[@]}" -gt 0 ]; then
  unique_teams="$(printf '%s\n' "${team_values[@]}" | sort -u)"
  if [ "$(printf '%s\n' "$unique_teams" | wc -l | tr -d ' ')" != "1" ]; then
    problem "the signed objects belong to more than one team:"
    printf '%s\n' "$unique_teams" | sed 's/^/        /' >&2
  elif [ "$unique_teams" != "$APPLE_TEAM_ID" ]; then
    problem "the signed team ($unique_teams) is not the configured team ($APPLE_TEAM_ID)"
  else
    note "team consistent: $unique_teams"
  fi
fi

# ---------------------------------------------------------------------------
# 3. Entitlements must not exceed what the provisioning profile authorises.
# ---------------------------------------------------------------------------
echo "  provisioning profile consistency:"
profiles_found=0
for obj in "${objects[@]}"; do
  profile="$obj/embedded.mobileprovision"
  if [ "$artifact_kind" = "macos-dmg" ] && [ ! -f "$profile" ]; then
    profile="$obj/Contents/embedded.provisionprofile"
  fi
  [ -f "$profile" ] || continue
  profiles_found=$((profiles_found + 1))

  rel="${obj#$app/}"
  [ "$rel" = "$obj" ] && rel="(app)"
  pents="$(profile_entitlements "$profile")"
  if [ -z "$pents" ]; then
    problem "could not parse the embedded profile of $rel"
    continue
  fi

  ent="$(entitlements_of "$obj")"
  p_appid="$(printf '%s' "$pents" | plist_value application-identifier | head -1)"
  s_appid="$(printf '%s' "$ent" | plist_value application-identifier | head -1)"
  p_group="$(printf '%s' "$pents" | plist_value com.apple.security.application-groups | head -1)"
  s_group="$(printf '%s' "$ent" | plist_value com.apple.security.application-groups | head -1)"

  note "$rel:"
  note "    profile app id: $p_appid"
  note "    signed app id:  $s_appid"
  if [ -n "$p_appid" ] && [ "$p_appid" != "$s_appid" ]; then
    problem "$rel signs as '$s_appid' but its profile authorises '$p_appid'"
  fi
  if [ -n "$p_group" ] && [ -n "$s_group" ] && [ "$p_group" != "$s_group" ]; then
    problem "$rel signs App Group '$s_group' but its profile authorises '$p_group'"
  fi

  # The profile must list the network extension capability the binary claims.
  if grep -q "com.apple.developer.networking.networkextension" <<< "$ent"; then
    if ! grep -q "com.apple.developer.networking.networkextension" <<< "$pents"; then
      problem "$rel claims a network extension entitlement its profile does not authorise"
    fi
  fi
done

if [ "$profiles_found" -eq 0 ]; then
  problem "no embedded provisioning profile was found in any signed object"
else
  note "profiles checked: $profiles_found"
fi

[ "$fail" -eq 0 ] || { echo "verify-apple-signed-artifact: FAIL" >&2; exit 1; }
echo "verify-apple-signed-artifact: PASS"
