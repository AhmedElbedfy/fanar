package https

import "golang.org/x/sys/windows"

// fullName is the computer's full DNS name, like srv01.corp.example, as
// Windows knows it from the domain it joined, or "" when it has none.
func fullName() string {
	n := uint32(256)
	buf := make([]uint16, n)
	if err := windows.GetComputerNameEx(windows.ComputerNameDnsFullyQualified, &buf[0], &n); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
