package boshapi

// PackageMatch represents a matching package fingerprint.
//
// Deprecated: no client method returns it. PackagesClient answers with the
// fingerprints as strings.
type PackageMatch struct {
	Fingerprint string `json:"fingerprint"`
}
