package boshapi

// ProvideDynamicDiskRequest represents a request to provide a dynamic disk
// to an instance. Supported by BOSH Director v283.0.0 and later.
type ProvideDynamicDiskRequest struct {
	// InstanceID is the ID of the instance the disk is provided to.
	InstanceID string `json:"instance_id"`
	// DiskName is the unique name for the dynamic disk.
	DiskName string `json:"disk_name"`
	// DiskPoolName is the name of the disk pool to allocate from.
	DiskPoolName string `json:"disk_pool_name"`
	// DiskSize is the disk size in megabytes; must be at least 1.
	DiskSize int `json:"disk_size"`
	// Metadata is optional metadata attached to the disk.
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}
