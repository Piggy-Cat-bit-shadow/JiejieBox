//go:build !badlinkname

package oomkiller

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBadCleanupStubReportsNoActualJSONCleanup(t *testing.T) {
	require.False(t, badCleanup(), "non-badlinkname stub must report no actual JSON cleanup")
}
