//go:build android

package core

import "tailscale.com/net/netmon"

func init() {
	netmon.RegisterInterfaceGetter(androidSafeInterfaces)
}
