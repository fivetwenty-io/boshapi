package boshapi

// Info represents the BOSH Director /info response.
type Info struct {
	Name               string             `json:"name"`
	UUID               string             `json:"uuid"`
	Version            string             `json:"version"`
	User               string             `json:"user"`
	CPI                string             `json:"cpi"`
	StemcellOS         string             `json:"stemcell_os"`
	StemcellVersion    string             `json:"stemcell_version"`
	UserAuthentication UserAuthentication `json:"user_authentication"`
	Features           Features           `json:"features"`
}

// UserAuthentication represents auth configuration from /info.
type UserAuthentication struct {
	Type    string     `json:"type"`
	Options AuthOption `json:"options"`
}

// AuthOption represents authentication options (UAA URL, etc.).
type AuthOption struct {
	URL string `json:"url"`
}

// Features represents enabled Director features.
type Features struct {
	DNSEnabled             bool               `json:"dns_enabled"`
	ConfigServer           ConfigServerStatus `json:"config_server"`
	LocalDNS               LocalDNSStatus     `json:"local_dns"`
	SNATEnabled            bool               `json:"snapshots_enabled"`
	CompiledPackageCache   CPCStatus          `json:"compiled_package_cache"`
}

// ConfigServerStatus represents config server feature status.
type ConfigServerStatus struct {
	Enabled bool `json:"enabled"`
}

// LocalDNSStatus represents local DNS feature status.
type LocalDNSStatus struct {
	Enabled  bool `json:"enabled"`
	Includes bool `json:"includes"`
}

// CPCStatus represents compiled package cache status.
type CPCStatus struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"`
}

// CertificateExpiry represents a certificate expiry entry from the Director.
type CertificateExpiry struct {
	Path     string `json:"path"`
	Expiry   string `json:"expiry"`
	DaysLeft int    `json:"days_left"`
}
