// Package sqlparts holds SQL conditions used by more than one feature.
package sqlparts

// AvailableKey is the only definition of a key that can be bought now. It needs digital_keys as k.
const AvailableKey = `(k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now()))`
