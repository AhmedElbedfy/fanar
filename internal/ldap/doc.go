// Package ldap signs people in with Active Directory or another LDAP
// directory, for server mode. It speaks only LDAPS or StartTLS, checks the
// server's certificate, and does three things: a read-only bind with a
// service account, a search for one person, and a bind as that person to
// check the password. It never writes to the directory.
//
// It is a small LDAP v3 client written on the standard library (BER in
// ber.go), so Fanar needs no extra module for it.
package ldap
