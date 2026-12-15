//go:build !darwin

package daemon

import "net"

func verifyPeerUID(net.Conn) error { return nil }
