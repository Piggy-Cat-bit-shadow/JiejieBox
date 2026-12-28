package libbox

import (
	"math"
	"time"

	"github.com/sagernet/sing-box/common/leakcheck"
)

func TriggerGoPanic() {
	time.AfterFunc(200*time.Millisecond, func() {
		// Deliberately fault at address zero: the crash trigger stays a hard fault, and a nil
		// pointer store needs no unsafe.
		var crash *int
		*crash = 0
	})
}

func TriggerGoHang(seconds int32) {
	time.Sleep(time.Duration(seconds) * time.Second)
}

func GoroutineDump() string {
	return string(leakcheck.Dump(math.MaxInt))
}
