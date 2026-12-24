package common

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ryoku-dev/ryoport/internal/i18n"
)

// Word draws a word the program also compares by, such as a tab's name or a
// state a server reports: capitalised and translated. Any other value is only
// capitalised.
func Word(value string) string {
	switch strings.ToLower(value) {
	case "access":
		return i18n.T("Access")
	case "active":
		return i18n.T("Active")
	case "activating":
		return i18n.T("Activating")
	case "apps":
		return i18n.T("Apps")
	case "containers":
		return i18n.T("Containers")
	case "cores":
		return i18n.T("Cores")
	case "disk":
		return i18n.T("Disk")
	case "down":
		return i18n.T("Down")
	case "dynamic":
		return i18n.T("Dynamic")
	case "environment":
		return i18n.T("Environment")
	case "failed":
		return i18n.T("Failed")
	case "hardware":
		return i18n.T("Hardware")
	case "healthy":
		return i18n.T("Healthy")
	case "images":
		return i18n.T("Images")
	case "inactive":
		return i18n.T("Inactive")
	case "local":
		return i18n.T("Local")
	case "logs":
		return i18n.T("Logs")
	case "machines":
		return i18n.T("Machines")
	case "memory":
		return i18n.T("Memory")
	case "network":
		return i18n.T("Network")
	case "networks":
		return i18n.T("Networks")
	case "off":
		return i18n.T("Off")
	case "overview":
		return i18n.T("Overview")
	case "paused":
		return i18n.T("Paused")
	case "remote":
		return i18n.T("Remote")
	case "running":
		return i18n.T("Running")
	case "services":
		return i18n.T("Services")
	case "sharing":
		return i18n.T("Sharing")
	case "slow":
		return i18n.T("Slow")
	case "snapshots":
		return i18n.T("Snapshots")
	case "stopped":
		return i18n.T("Stopped")
	case "storage":
		return i18n.T("Storage")
	case "tunnels":
		return i18n.T("Tunnels")
	case "unhealthy":
		return i18n.T("Unhealthy")
	case "up":
		return i18n.T("Up")
	case "volumes":
		return i18n.T("Volumes")
	case "warn":
		return i18n.T("Warn")
	case "unknown":
		return i18n.T("Unknown")
	}
	first, size := utf8.DecodeRuneInString(value)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + value[size:]
}

// Words is Word for each of a row of tabs.
func Words(values []string) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = Word(value)
	}
	return out
}
