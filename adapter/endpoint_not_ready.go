package adapter

// EndpointNotReadyReporter is implemented by an endpoint that refuses a dial immediately
// because its tunnel is still coming up after a start, a network change or a wake. The
// state only classifies that refusal: an endpoint that makes the dial wait (on_demand or
// its own idle sleep), a terminal credential/configuration error, and a timeout all report
// false.
type EndpointNotReadyReporter interface {
	EndpointNotReady() bool
}
