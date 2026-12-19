// Package incident keeps notes on outages: what happened, what was done,
// and a cause, written by the people who dealt with it. An outage is known
// by its device and the second it went down, which is the time of its "dev"
// event to down in the log.
package incident
