package ports

// AcceptancePublisher exposes only the provider facts and single-write transport
// used by the kernel's candidate acceptance journal.
type AcceptancePublisher interface {
	PRReader
	RemoteCheckPublisher
	RemoteCheckReader
	RemoteCheckFinder
}
