//go:build !windows

package paths

// Default follows the Linux layout: configuration in /etc/denali and data in /var/lib/denali.
func Default() Roots {
	return Roots{Config: "/etc/denali", Data: "/var/lib/denali"}
}
