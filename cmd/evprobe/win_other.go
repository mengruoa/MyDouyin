//go:build !windows || !(amd64 || arm64)

package main

// installInput records no window messages where the probe's Windows side is
// not built: the app's events are all it has.
func (p *probe) installInput() {
	p.note("WIN 这里没有窗口消息的记录，只有 MyGo 的事件")
}
