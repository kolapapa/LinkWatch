package main

import "time"

// Readiness describes the latest full check. A takeover still needs a new probe.
func (s snapshot) readiness() (status, reason string, expires int64) {
	n := s.Net
	switch {
	case n.USB.Device != "" && n.Default == n.USB.Device:
		return "正在使用", "系统默认出口为备用线路", 0
	case n.USB.IP == "" || n.USB.Gateway == "":
		return "不可用", "等待备用线路获得 IPv4 地址和网关", 0
	case s.Owned:
		return "受保护", "仍有待恢复的网络顺序", 0
	case n.Guard != "":
		return "受保护", n.Guard, 0
	case s.CooldownUntil > time.Now().Unix():
		return "受保护", "频繁切换保护中", s.CooldownUntil
	}
	order, err := promotion(n)
	if err != nil {
		return "受保护", err.Error(), 0
	}
	if !(lease{n.Order, order}).valid() {
		return "受保护", "设备识别有歧义", 0
	}
	c := s.USB
	expires = c.At + 900
	if c.At == 0 || expires <= time.Now().Unix() || len(primaryResults(c.Results)) != s.Config.voters() {
		return "待验证", "需要近期完整检测", 0
	}
	if !s.Config.passes(c, s.Config.BackupVotes) {
		return "不可用", "上次全测未达到备用门槛", expires
	}
	return "已就绪", "上次全测达标，接管前会重新验证", expires
}
