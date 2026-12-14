package securefs

// Observation is a point-in-time no-follow reading, not durable ownership or
// provenance. Device/inode values alone are insufficient to adopt an object.
type Observation struct {
	Kind                           string
	Device                         uint64
	Inode                          uint64
	HardLinkCount                  uint64
	Identity                       string
	ContentSHA256                  string
	LinkTarget                     string
	DirectoryEmpty                 *bool
	DirectoryOwnedContentsVerified bool
	DirectoryManifestSHA256        string
	DirectoryPlanID                string
}
