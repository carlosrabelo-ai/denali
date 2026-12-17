// Package identity detects the signed-in workstation user and Active Directory domain membership.
package identity

// Current returns the currently signed-in operating system user name.
func Current() (string, error) {
	return current()
}

// Joined reports whether this workstation is joined to an Active Directory domain.
func Joined() bool {
	return joined()
}
