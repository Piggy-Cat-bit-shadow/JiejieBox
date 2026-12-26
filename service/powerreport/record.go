package powerreport

type Direction uint8

const (
	DirectionOutbound Direction = iota
	DirectionInbound
)

func (d Direction) String() string {
	if d == DirectionInbound {
		return "in"
	}
	return "out"
}

type Attribution struct {
	Inbound      string              `json:"inbound,omitempty"`
	InboundType  string              `json:"inboundType,omitempty"`
	Network      string              `json:"network,omitempty"`
	Source       string              `json:"source,omitempty"`
	Destination  string              `json:"destination,omitempty"`
	Domain       string              `json:"domain,omitempty"`
	Protocol     string              `json:"protocol,omitempty"`
	User         string              `json:"user,omitempty"`
	Process      *ProcessAttribution `json:"process,omitempty"`
	Rule         string              `json:"rule,omitempty"`
	Chain        []string            `json:"chain,omitempty"`
	Outbound     string              `json:"outbound,omitempty"`
	OutboundType string              `json:"outboundType,omitempty"`
	Server       string              `json:"server,omitempty"`
	DNS          string              `json:"dns,omitempty"`
	DNSType      string              `json:"dnsType,omitempty"`
	Endpoint     string              `json:"endpoint,omitempty"`
}

type ProcessAttribution struct {
	ProcessID    uint32   `json:"processId,omitempty"`
	UserID       int32    `json:"userId,omitempty"`
	UserName     string   `json:"userName,omitempty"`
	ProcessPaths []string `json:"processPaths,omitempty"`
	PackageNames []string `json:"packageNames,omitempty"`
}

type timelineRow struct {
	From                        string        `json:"from"`
	To                          string        `json:"to"`
	MonoMS                      int64         `json:"monoMS"`
	AwakeMS                     int64         `json:"awakeMS,omitempty"`
	CPUUserMS                   int64         `json:"cpuUserMS,omitempty"`
	CPUSystemMS                 int64         `json:"cpuSystemMS,omitempty"`
	CPUPerformanceMS            int64         `json:"cpuPerformanceMS,omitempty"`
	CPUGCMS                     int64         `json:"cpuGCMS,omitempty"`
	QoSMS                       *qosBreakdown `json:"qosMS,omitempty"`
	PackageIdleWakeups          uint64        `json:"packageIdleWakeups,omitempty"`
	InterruptWakeups            uint64        `json:"interruptWakeups,omitempty"`
	EnergyNanojoules            uint64        `json:"energyNJ,omitempty"`
	PerformanceEnergyNanojoules uint64        `json:"performanceEnergyNJ,omitempty"`
	DiskBytesWritten            uint64        `json:"diskWriteBytes,omitempty"`
	SleptMS                     int64         `json:"sleptMS,omitempty"`
	Goroutines                  uint64        `json:"goroutines,omitempty"`
	GCCycles                    uint64        `json:"gcCycles,omitempty"`
	GoMemoryBytes               uint64        `json:"goMemoryBytes,omitempty"`
	GoHeapLiveBytes             uint64        `json:"goHeapLiveBytes,omitempty"`
	MemoryBytes                 uint64        `json:"memoryBytes,omitempty"`
	// MemoryV2 is the v2 account. The three fields above stay for continuity: they are
	// populated from this same snapshot, so a reader of either shape sees one instant.
	MemoryV2 *memorySnapshotV2 `json:"memoryV2,omitempty"`
	// MemoryDiagnostics carries the additive v1 sampling envelope: report/process identity,
	// unique sample sequence, mode and planned-vs-actual window. Absence in an old report means
	// unknown, not zero gap and not a startup checkpoint.
	MemoryDiagnostics *sampleDiagnosticRecord `json:"memoryDiagnostics,omitempty"`
	// ResourceSnapshot is the optional bounded owner/platform account captured by the worker
	// immediately before this sample. Old reports and runs without a provider omit it.
	ResourceSnapshot  *resourceSnapshotRecord `json:"resourceSnapshot,omitempty"`
	DNSQueries        uint64                  `json:"dnsQueries,omitempty"`
	ConnectionsOpened uint64                  `json:"connectionsOpened,omitempty"`
	// TrackedActiveConnections and TrackedConnectionsClosed describe the traffic-control tracker,
	// not every socket in the process: a DNS dial, a QUIC physical connection or a native engine
	// connection is not counted here. The pointers keep "not available" distinct from zero
	// connections, which is a normal state.
	TrackedActiveConnections *int    `json:"trackedActiveConnections,omitempty"`
	TrackedConnectionsClosed *uint64 `json:"trackedConnectionsClosed,omitempty"`
	// ConnectionGeneration names the instance the two counts belong to. A reload replaces it, and
	// the recorder never subtracts across generations.
	ConnectionGeneration string            `json:"connectionGeneration,omitempty"`
	InterfacePackets     map[string]uint64 `json:"interfacePackets,omitempty"`
	InterfaceBytes       map[string]uint64 `json:"interfaceBytes,omitempty"`
	Traffic              trafficBreakdown  `json:"traffic,omitempty"`
	DNSDomains           map[string]uint64 `json:"dnsDomains,omitempty"`
	NetworkType          string            `json:"network,omitempty"`
	NetworkPathUpdates   uint64            `json:"pathUpdates,omitempty"`
}

// ConnectionStats is the traffic-control tracker's view at one instant.
//
// Available separates "the tracker is not registered yet" from "zero connections", and
// Generation separates instances: the closed total is cumulative for one instance, so a
// difference is only meaningful within one generation.
type ConnectionStats struct {
	Generation string
	Active     int
	Closed     uint64
	Available  bool
}

type trafficBreakdown map[TrafficKind]map[string]*trafficDelta

type trafficDelta struct {
	In    uint64 `json:"in,omitempty"`
	Out   uint64 `json:"out,omitempty"`
	Dials uint64 `json:"dials,omitempty"`
}

type trafficKey struct {
	kind TrafficKind
	tag  string
}

type trafficBytes struct {
	inBytes  uint64
	outBytes uint64
	dials    uint64
}

type qosBreakdown struct {
	DefaultMS         int64 `json:"default,omitempty"`
	MaintenanceMS     int64 `json:"maintenance,omitempty"`
	BackgroundMS      int64 `json:"background,omitempty"`
	UtilityMS         int64 `json:"utility,omitempty"`
	LegacyMS          int64 `json:"legacy,omitempty"`
	UserInitiatedMS   int64 `json:"userInitiated,omitempty"`
	UserInteractiveMS int64 `json:"userInteractive,omitempty"`
}

const (
	eventTypeBreak        = "break"
	eventTypeNetwork      = "network"
	eventTypePath         = "path"
	eventTypeDevice       = "device"
	eventTypeDevicePause  = "device-pause"
	eventTypeDeviceWake   = "device-wake"
	eventTypeNetworkPause = "network-pause"
	eventTypeNetworkWake  = "network-wake"
	eventTypeSleep        = "ne-sleep"
	eventTypeWake         = "ne-wake"
	eventTypeScreenOn     = "screen-on"
	eventTypeScreenOff    = "screen-off"
	eventTypeDeviceLock   = "device-lock"
	eventTypeDeviceUnlock = "device-unlock"
	eventTypeService      = "service"
	// eventTypeCloseAllRequested and eventTypeCloseAllTraversal are the two synchronous halves of
	// the explicit close-all action; the asynchronous reclaim it requests is a "reclaim" event.
	eventTypeCloseAllRequested = "close-all-requested"
	eventTypeCloseAllTraversal = "close-all-traversal"
	// eventTypeReclaim is one completed action of the memory reclaim executor, forwarded from the
	// executor's own observer. It is not a second measurement: the bytes are the executor's.
	eventTypeReclaim = "reclaim"
	// eventTypeBurstStart and eventTypeBurstEnd delimit the high-rate windows, so the curve can be
	// read together with the sampling plan that produced it.
	eventTypeBurstStart = "burst-start"
	eventTypeBurstEnd   = "burst-end"
)

type eventRecord struct {
	Type          string       `json:"t"`
	At            string       `json:"at"`
	MonoMS        int64        `json:"monoMS"`
	IdleMS        int64        `json:"idleMS,omitempty"`
	WallIdleMS    int64        `json:"wallIdleMS,omitempty"`
	AfterWake     bool         `json:"afterWake,omitempty"`
	SinceWakeMS   int64        `json:"sinceWakeMS,omitempty"`
	Direction     string       `json:"direction,omitempty"`
	Size          int          `json:"size,omitempty"`
	NetworkType   string       `json:"network,omitempty"`
	NetworkPath   string       `json:"path,omitempty"`
	By            *Attribution `json:"by,omitempty"`
	Device        *deviceState `json:"device,omitempty"`
	Window        *wakeWindow  `json:"window,omitempty"`
	LogBaseMonoMS int64        `json:"logBaseMonoMS,omitempty"`
	Reload        bool         `json:"reload,omitempty"`

	// EventID is assigned when the event is appended, so a consumer can order events that share
	// a millisecond. It is process-local and has no meaning across reports.
	EventID uint64 `json:"eventId,omitempty"`
	// OperationID ties the three close-all events (request, traversal end, reclaim) together.
	OperationID string `json:"operationId,omitempty"`
	// ActionID/Source are additive memory-director identity fields on a reclaim event. Ordinary
	// reclaim events leave them empty, preserving the old event shape.
	ActionID string `json:"actionId,omitempty"`
	Source   string `json:"source,omitempty"`
	// Kind and Stage are the reclaim executor's own vocabulary; see reclaimActionRecord.
	Kind  string `json:"kind,omitempty"`
	Stage string `json:"stage,omitempty"`
	// BeforeBytes/AfterBytes/GainBytes are the executor's footprint samples around the action. They
	// are credited measurements, not allocations proven freed.
	BeforeBytes uint64 `json:"beforeBytes,omitempty"`
	AfterBytes  uint64 `json:"afterBytes,omitempty"`
	GainBytes   uint64 `json:"gainBytes,omitempty"`
	LowYield    bool   `json:"lowYield,omitempty"`
	// CooldownUntil is set only when the action triggered the low-yield cooldown.
	CooldownUntil string `json:"cooldownUntil,omitempty"`
	// ConnectionsBefore/After are tracker snapshots at the two ends of the close-all traversal.
	// Pointers keep "no count available" distinct from zero.
	ConnectionsBefore *int `json:"connectionsBefore,omitempty"`
	ConnectionsAfter  *int `json:"connectionsAfter,omitempty"`
	// DurationMS is the synchronous traversal time of the close-all action.
	DurationMS int64 `json:"durationMS,omitempty"`
	// ReclaimAccepted reports whether the asynchronous post-close reclaim request was accepted by
	// the timer. It says nothing about whether the pass ran yet.
	ReclaimAccepted *bool `json:"reclaimAccepted,omitempty"`
	// Diagnostic is the versioned additive envelope on memory-diagnostic, memory-checkpoint
	// and memory-observation events. Old readers ignore this field.
	Diagnostic *memoryDiagnosticRecord `json:"memoryDiagnostics,omitempty"`
	// ResourceSnapshot is the optional bounded full-resource account attached to a key event or
	// to a standalone resource-snapshot result event. Reused results keep their original
	// capturedAt and growing freshness; old readers ignore the field.
	ResourceSnapshot *resourceSnapshotRecord `json:"resourceSnapshot,omitempty"`
}

type wakeWindow struct {
	AwakeMS            int64  `json:"awakeMS"`
	CPUUserMS          int64  `json:"cpuUserMS,omitempty"`
	CPUSystemMS        int64  `json:"cpuSystemMS,omitempty"`
	EnergyNanojoules   uint64 `json:"energyNJ,omitempty"`
	PackageIdleWakeups uint64 `json:"packageIdleWakeups,omitempty"`
	InterruptWakeups   uint64 `json:"interruptWakeups,omitempty"`
	DNSQueries         uint64 `json:"dnsQueries,omitempty"`
	ConnectionsOpened  uint64 `json:"connectionsOpened,omitempty"`
}

type deviceState struct {
	PowerSource  string `json:"powerSource,omitempty"`
	BatteryLevel int    `json:"batteryLevel,omitempty"`
	LowPowerMode bool   `json:"lowPowerMode,omitempty"`
	ThermalState string `json:"thermalState,omitempty"`
}

type systemUsage struct {
	valid                       bool
	userTime                    int64
	systemTime                  int64
	performanceUserTime         int64
	performanceSystemTime       int64
	qosDefaultTime              int64
	qosMaintenanceTime          int64
	qosBackgroundTime           int64
	qosUtilityTime              int64
	qosLegacyTime               int64
	qosUserInitiatedTime        int64
	qosUserInteractiveTime      int64
	packageIdleWakeups          uint64
	interruptWakeups            uint64
	diskBytesWritten            uint64
	energyNanojoules            uint64
	performanceEnergyNanojoules uint64
}

type interfaceCounters struct {
	inPackets  uint64
	outPackets uint64
	inBytes    uint64
	outBytes   uint64
}
