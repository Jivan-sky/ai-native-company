//go:build windows

package main

import "net"

// raiseBacklog 在 Windows 上是空操作：监听队列由系统管理，
// 没有可移植的"调大 backlog"入口。压测口径按平台分别记。
func raiseBacklog(net.Listener, int) {}
