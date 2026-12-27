//go:build with_tailscale

package tailscale

// Saved-state recovery for the tsnet backend.
//
// tsnet reads Dir/tailscaled.state in Server.Start, through ipn/store.New.
// The pinned store rejects a file that does not decode (corrupt JSON, empty
// file, a TPM-sealed file on a build without the TPM feature) and accepts a
// JSON null into a nil map, on which the first WriteState panics. Either way
// one damaged Tailscale state takes the whole box down instead of just this
// endpoint.
//
// Check the state at the Initialize stage, before tsnet can be started (the
// tailscale certificate provider starts it from the Start stage). A file the
// store cannot use is renamed to tailscaled.state.corrupt-<unix>, so tsnet
// starts unregistered and the original bytes stay on disk for analysis.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/tailscale/ipn"
)

const tailscaleStateFileName = "tailscaled.state"

// setAsideCorruptTailscaleState renames dir/tailscaled.state when the pinned
// store would fail on it (or later panic on it). A missing file and a file
// that cannot be read are left alone: the first lets tsnet start clean, the
// second keeps its error and the original file. An empty file is set aside
// because the pinned store rejects it before NewFileStore can treat it as
// missing.
func setAsideCorruptTailscaleState(dir string, now time.Time, warn func(args ...any)) error {
	statePath := filepath.Join(dir, tailscaleStateFileName)
	content, err := os.ReadFile(statePath)
	if err != nil {
		return nil
	}
	parseErr := tailscaleStateParseError(content)
	if parseErr == nil {
		return nil
	}
	target, err := corruptTailscaleStatePath(statePath, now)
	if err != nil {
		return err
	}
	err = os.Rename(statePath, target)
	if err != nil {
		return E.Cause(err, "set aside the unusable ", statePath)
	}
	warn("the state in ", statePath, " is unusable (", parseErr, "): moved to ", filepath.Base(target),
		"; the node starts unregistered and needs a new login")
	removeOlderCorruptTailscaleStates(statePath, target, warn)
	return nil
}

// removeOlderCorruptTailscaleStates keeps only the copy just set aside: the
// earlier copies hold keys of a registration that is gone. A copy that cannot
// be removed is reported and left; it does not fail the start.
func removeOlderCorruptTailscaleStates(statePath string, keep string, warn func(args ...any)) {
	directory := filepath.Dir(statePath)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	prefix := filepath.Base(statePath) + ".corrupt-"
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || name == filepath.Base(keep) || !entry.Type().IsRegular() {
			continue
		}
		err = os.Remove(filepath.Join(directory, name))
		if err != nil {
			warn("remove the earlier corrupt state ", name, ": ", err)
		}
	}
}

// tailscaleStateParseError mirrors what the pinned ipn/store accepts: the
// JSON must be an object whose values decode as []byte (base64 strings), it
// must not be null (the store returns no error but panics on the first write),
// and a TPM-sealed shape is not usable by this build. The sealed check matches
// store.maybeMigrateLocalStateFile exactly: the keys key, nonce and data.
func tailscaleStateParseError(content []byte) error {
	var cache map[ipn.StateKey][]byte
	err := json.Unmarshal(content, &cache)
	if err != nil {
		return err
	}
	if cache == nil {
		return E.New("the state is null")
	}
	if tailscaleStateSealed(content) {
		return E.New("it is sealed with a TPM by the official client, which this build does not read")
	}
	return nil
}

func tailscaleStateSealed(content []byte) bool {
	var keys map[string]json.RawMessage
	if json.Unmarshal(content, &keys) != nil || len(keys) != 3 {
		return false
	}
	for _, key := range []string{"key", "nonce", "data"} {
		if _, found := keys[key]; !found {
			return false
		}
	}
	return true
}

func corruptTailscaleStatePath(statePath string, now time.Time) (string, error) {
	base := statePath + ".corrupt-" + strconv.FormatInt(now.Unix(), 10)
	target := base
	for index := 2; index < 100; index++ {
		_, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) {
			return target, nil
		}
		if err != nil {
			return "", E.Cause(err, "check ", target)
		}
		target = base + "-" + strconv.Itoa(index)
	}
	return "", E.New("no free name for the corrupt ", statePath)
}
