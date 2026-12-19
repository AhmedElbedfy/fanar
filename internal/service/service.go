package service

// Name is the Windows service name, also used for the firewall rule.
const Name = "Fanar"

// Options for Install.
type Options struct {
	Exe  string // the fanar.exe to install; it is copied to Program Files
	Data string // the data folder; empty for %ProgramData%\Fanar
	Port int    // the HTTPS port, for the firewall rule
}

// Installed is what Install did, for the person running it.
type Installed struct {
	Exe  string
	Data string
}
