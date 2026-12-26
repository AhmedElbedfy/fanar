package app

// closeDataFolder: on Windows the data folder's ACL is set by the installer
// or "fanar service install", not by mode bits.
func closeDataFolder(string) string { return "" }
