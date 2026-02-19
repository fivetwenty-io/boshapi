package boshapi

// Errand represents a BOSH errand.
type Errand struct {
	Name string `json:"name"`
}

// RunErrandOptions represents options for running an errand.
type RunErrandOptions struct {
	KeepAlive     bool              `json:"keep_alive,omitempty"`
	WhenChanged   bool              `json:"when_changed,omitempty"`
	Instances     []ErrandInstance  `json:"instances,omitempty"`
}

// ErrandInstance represents a specific instance for an errand.
type ErrandInstance struct {
	Group string `json:"group,omitempty"`
	ID    string `json:"id,omitempty"`
}
