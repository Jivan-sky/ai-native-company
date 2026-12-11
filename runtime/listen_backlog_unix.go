//go:build !windows

package main

import (
	"net"
	"syscall"
)

// raiseBacklog 把监听 socket 的 accept 队列放大。
//
// 为什么要它：Go 的 net.Listen 走系统默认 backlog（macOS 常是 128 量级），
// 3000 并发同时连进来时 accept 队列溢出，内核直接回 RST —— 客户端看到的是
// "connection refused"，而服务端进程一点错都不报（压测里 3000 并发正是这样丢的）。
//
// listen() 对已监听的 socket 再调一次是允许的，作用是**更新 backlog**。
// 失败不致命：退回原值，只是并发上限低一些。
func raiseBacklog(ln net.Listener, n int) {
	tcp, ok := ln.(*net.TCPListener)
	if !ok {
		return
	}
	if rc, err := tcp.SyscallConn(); err == nil {
		_ = rc.Control(func(fd uintptr) {
			_ = syscall.Listen(int(fd), n)
		})
	}
}
