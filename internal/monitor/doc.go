// Package monitor is the engine: it schedules checks, decides each device's
// state (up, warning, down, unreachable, paused), spots flapping, honours
// maintenance, keeps history and raises alerts. See NOTES.md.
package monitor
