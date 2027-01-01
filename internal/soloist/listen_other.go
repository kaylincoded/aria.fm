//go:build !linux

package soloist

// Port is not looked for where no firewall is known (internal/firewall).
func (p *Player) Port() int { return 0 }
