//go:build linux || android

package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"syscall"
	"unsafe"

	"tailscale.com/net/netmon"
)

// ifReq matches Linux struct ifreq on 32/64-bit targets (40 bytes).
type ifReq [40]byte

// androidSafeInterfaces enumerates network interfaces without calling bind() on
// NETLINK_ROUTE or issuing RTM_GETLINK, which SELinux blocks on Android 11+ (API 30+).
// Falls back to net.Interfaces() only if the RTM_GETADDR+ioctl path errors (e.g.
// older kernels or restricted environments).
func androidSafeInterfaces() ([]netmon.Interface, error) {
	ifaces, err := androidNetlinkInterfaces()
	if err == nil {
		return ifaces, nil
	}
	stdIfaces, stdErr := net.Interfaces()
	if stdErr != nil {
		return nil, err
	}
	ret := make([]netmon.Interface, len(stdIfaces))
	for i := range stdIfaces {
		ifi := stdIfaces[i]
		addrs, _ := ifi.Addrs()
		if addrs == nil {
			addrs = []net.Addr{}
		}
		ret[i] = netmon.Interface{
			Interface: &ifi,
			AltAddrs:  addrs,
		}
	}
	return ret, nil
}

// androidNetlinkInterfaces queries addresses with an unbound NETLINK_ROUTE
// RTM_GETADDR dump and resolves interface metadata (name, MTU, flags) via
// AF_INET datagram ioctl calls. Every returned netmon.Interface has a non-nil
// AltAddrs slice so netmon never falls back to net.Interface.Addrs().
func androidNetlinkInterfaces() ([]netmon.Interface, error) {
	tab, err := netlinkDumpGetAddr()
	if err != nil {
		return nil, &net.OpError{Op: "route", Net: "ip+net", Err: err}
	}

	msgs, err := syscall.ParseNetlinkMessage(tab)
	if err != nil {
		return nil, &net.OpError{Op: "route", Net: "ip+net", Err: os.NewSyscallError("parsenetlinkmessage", err)}
	}

	addrsByIdx := make(map[uint32][]net.Addr)
	var order []uint32
	seen := make(map[uint32]bool)

	for _, m := range msgs {
		if m.Header.Type == syscall.NLMSG_DONE {
			break
		}
		if m.Header.Type != syscall.RTM_NEWADDR {
			continue
		}
		if len(m.Data) < syscall.SizeofIfAddrmsg {
			continue
		}
		family := m.Data[0]
		prefixLen := int(m.Data[1])
		// struct ifaddrmsg: family(1) + prefixlen(1) + flags(1) + scope(1) + index(4)
		index := binary.NativeEndian.Uint32(m.Data[4:8])
		if index == 0 {
			continue
		}
		if !seen[index] {
			seen[index] = true
			order = append(order, index)
		}

		attrs, err := syscall.ParseNetlinkRouteAttr(&m)
		if err != nil {
			continue
		}
		if addr := parseIfAddrAttr(family, prefixLen, attrs); addr != nil {
			addrsByIdx[index] = append(addrsByIdx[index], addr)
		}
	}

	ioctlFD, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, &net.OpError{Op: "route", Net: "ip+net", Err: err}
	}
	defer syscall.Close(ioctlFD)

	ret := make([]netmon.Interface, 0, len(order))
	for _, idx := range order {
		name, err := ioctlIndexToName(ioctlFD, idx)
		if err != nil || name == "" {
			continue
		}
		mtu, err := ioctlNameToMTU(ioctlFD, name)
		if err != nil {
			continue
		}
		flags, err := ioctlNameToFlags(ioctlFD, name)
		if err != nil {
			continue
		}
		ifi := net.Interface{
			Index: int(idx),
			MTU:   mtu,
			Name:  name,
			Flags: flags,
		}
		addrs := addrsByIdx[idx]
		if addrs == nil {
			addrs = []net.Addr{}
		}
		ret = append(ret, netmon.Interface{
			Interface: &ifi,
			AltAddrs:  addrs,
		})
	}
	return ret, nil
}

func netlinkDumpGetAddr() ([]byte, error) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_ROUTE)
	if err != nil {
		return nil, os.NewSyscallError("netlinkrib", err)
	}
	defer syscall.Close(fd)

	// Do NOT call syscall.Bind: Android 11+ SELinux denies bind() on NETLINK_ROUTE for untrusted_app.
	reqLen := uint32(syscall.NLMSG_HDRLEN + syscall.SizeofRtGenmsg)
	req := make([]byte, reqLen)
	binary.NativeEndian.PutUint32(req[0:4], reqLen)
	binary.NativeEndian.PutUint16(req[4:6], uint16(syscall.RTM_GETADDR))
	binary.NativeEndian.PutUint16(req[6:8], uint16(syscall.NLM_F_DUMP|syscall.NLM_F_REQUEST))
	binary.NativeEndian.PutUint32(req[8:12], 1)
	binary.NativeEndian.PutUint32(req[12:16], 0)
	req[16] = byte(syscall.AF_UNSPEC)

	sa := &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}
	for {
		err = syscall.Sendto(fd, req, 0, sa)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		return nil, os.NewSyscallError("netlinkrib", err)
	}

	lsa, err := syscall.Getsockname(fd)
	if err != nil {
		return nil, os.NewSyscallError("netlinkrib", err)
	}
	lsanl, ok := lsa.(*syscall.SockaddrNetlink)
	if !ok {
		return nil, syscall.EINVAL
	}

	bufSize := os.Getpagesize()
	if bufSize < 8192 {
		bufSize = 8192
	}
	rbBuf := make([]byte, bufSize)
	var tab []byte

done:
	for {
		var nr int
		for {
			nr, _, err = syscall.Recvfrom(fd, rbBuf, 0)
			if !errors.Is(err, syscall.EINTR) {
				break
			}
		}
		if err != nil {
			return nil, os.NewSyscallError("netlinkrib", err)
		}
		if nr < syscall.NLMSG_HDRLEN {
			return nil, syscall.EINVAL
		}
		chunk := rbBuf[:nr]
		tab = append(tab, chunk...)

		msgs, err := syscall.ParseNetlinkMessage(chunk)
		if err != nil {
			return nil, os.NewSyscallError("parsenetlinkmessage", err)
		}
		for _, m := range msgs {
			if m.Header.Seq != 1 || m.Header.Pid != lsanl.Pid {
				return nil, syscall.EINVAL
			}
			switch m.Header.Type {
			case syscall.NLMSG_DONE:
				break done
			case syscall.NLMSG_ERROR:
				if len(m.Data) < 4 {
					return nil, syscall.EINVAL
				}
				code := int32(binary.NativeEndian.Uint32(m.Data[0:4]))
				if code != 0 {
					return nil, os.NewSyscallError("netlinkrib", syscall.Errno(-code))
				}
			}
		}
	}

	return tab, nil
}

func parseIfAddrAttr(family uint8, prefixLen int, attrs []syscall.NetlinkRouteAttr) net.Addr {
	hasLocal := false
	for _, a := range attrs {
		if a.Attr.Type == syscall.IFA_LOCAL {
			hasLocal = true
			break
		}
	}
	for _, a := range attrs {
		if hasLocal {
			if a.Attr.Type != syscall.IFA_LOCAL {
				continue
			}
		} else if a.Attr.Type != syscall.IFA_ADDRESS {
			continue
		}
		switch family {
		case syscall.AF_INET:
			if len(a.Value) < net.IPv4len {
				return nil
			}
			return &net.IPNet{
				IP:   net.IPv4(a.Value[0], a.Value[1], a.Value[2], a.Value[3]),
				Mask: net.CIDRMask(prefixLen, 8*net.IPv4len),
			}
		case syscall.AF_INET6:
			if len(a.Value) < net.IPv6len {
				return nil
			}
			ip := make(net.IP, net.IPv6len)
			copy(ip, a.Value[:net.IPv6len])
			return &net.IPNet{
				IP:   ip,
				Mask: net.CIDRMask(prefixLen, 8*net.IPv6len),
			}
		}
	}
	return nil
}

func ioctlCall(fd int, req uint, arg unsafe.Pointer) error {
	for {
		_, _, e1 := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(req), uintptr(arg))
		if e1 == 0 {
			return nil
		}
		if e1 != syscall.EINTR {
			return e1
		}
	}
}

func ioctlIndexToName(fd int, index uint32) (string, error) {
	var ifr ifReq
	binary.NativeEndian.PutUint32(ifr[syscall.IFNAMSIZ:syscall.IFNAMSIZ+4], index)
	if err := ioctlCall(fd, syscall.SIOCGIFNAME, unsafe.Pointer(&ifr[0])); err != nil {
		return "", err
	}
	nameBytes := ifr[:syscall.IFNAMSIZ]
	if i := bytes.IndexByte(nameBytes, 0); i >= 0 {
		nameBytes = nameBytes[:i]
	}
	return string(nameBytes), nil
}

func ioctlNameToMTU(fd int, name string) (int, error) {
	if len(name) >= syscall.IFNAMSIZ {
		return -1, syscall.EINVAL
	}
	var ifr ifReq
	copy(ifr[:], name)
	if err := ioctlCall(fd, syscall.SIOCGIFMTU, unsafe.Pointer(&ifr[0])); err != nil {
		return -1, err
	}
	return int(int32(binary.NativeEndian.Uint32(ifr[syscall.IFNAMSIZ : syscall.IFNAMSIZ+4]))), nil
}

func ioctlNameToFlags(fd int, name string) (net.Flags, error) {
	if len(name) >= syscall.IFNAMSIZ {
		return 0, syscall.EINVAL
	}
	var ifr ifReq
	copy(ifr[:], name)
	if err := ioctlCall(fd, syscall.SIOCGIFFLAGS, unsafe.Pointer(&ifr[0])); err != nil {
		return 0, err
	}
	raw := uint32(binary.NativeEndian.Uint16(ifr[syscall.IFNAMSIZ : syscall.IFNAMSIZ+2]))
	var f net.Flags
	if raw&syscall.IFF_UP != 0 {
		f |= net.FlagUp
	}
	if raw&syscall.IFF_RUNNING != 0 {
		f |= net.FlagRunning
	}
	if raw&syscall.IFF_BROADCAST != 0 {
		f |= net.FlagBroadcast
	}
	if raw&syscall.IFF_LOOPBACK != 0 {
		f |= net.FlagLoopback
	}
	if raw&syscall.IFF_POINTOPOINT != 0 {
		f |= net.FlagPointToPoint
	}
	if raw&syscall.IFF_MULTICAST != 0 {
		f |= net.FlagMulticast
	}
	return f, nil
}
