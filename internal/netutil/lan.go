package netutil

import (
	"fmt"
	"net"
	"strings"
)

// LANAddress 返回本机第一个可用的局域网 IPv4 地址，
// 用于提示手机端要连接的地址。找不到时返回空字符串。
func LANAddress() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() {
			continue
		}
		ip4 := ipNet.IP.To4()
		if ip4 == nil || ip4.IsLinkLocalUnicast() {
			continue
		}
		return ip4.String()
	}
	return ""
}

// ListenPort 从监听地址中取出端口，例如 "0.0.0.0:17890" -> "17890"。
func ListenPort(addr string) string {
	if addr == "" {
		return "17890"
	}
	if _, port, err := net.SplitHostPort(addr); err == nil && port != "" {
		return port
	}
	if strings.Contains(addr, ":") && !strings.Contains(addr, ".") {
		return strings.TrimPrefix(addr, ":")
	}
	return "17890"
}

// PhoneAddress 组合出手机端要填的地址，例如 "192.168.1.8:17890"。
func PhoneAddress(listenAddr string) string {
	ip := LANAddress()
	port := ListenPort(listenAddr)
	if ip == "" {
		return fmt.Sprintf("<本机IP>:%s", port)
	}
	return fmt.Sprintf("%s:%s", ip, port)
}
