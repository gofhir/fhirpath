package eval

import "time"

// SetNowSource replaces the source evaluations read the current time from,
// for the tests, and returns what restores it.
func SetNowSource(source func() time.Time) (restore func()) {
	previous := nowSource
	nowSource = source
	return func() { nowSource = previous }
}

// SetScanHook hace que cada escaneo de nodos llame a hook, y devuelve lo que
// lo quita.
func SetScanHook(hook func()) (restore func()) {
	onScan = hook
	return func() { onScan = nil }
}
