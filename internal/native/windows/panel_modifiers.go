//go:build windows

package windows

func asyncModifierBits() uint32 {
	var bits uint32
	check := func(vk uintptr, bit uint32) {
		state, _, _ := getAsyncKeyStatePanel.Call(vk)
		if state&0x8000 != 0 {
			bits |= bit
		}
	}
	check(0xA0, panelSideShiftL)
	check(0xA1, panelSideShiftR)
	check(0xA2, panelSideCtrlL)
	check(0xA3, panelSideCtrlR)
	check(0xA4, panelSideAltL)
	check(0xA5, panelSideAltR)
	check(0x5B, panelSideWinL)
	check(0x5C, panelSideWinR)
	return bits
}

func modifierMask(bits uint32) uint32 {
	var mask uint32
	if bits&(panelSideShiftL|panelSideShiftR) != 0 {
		mask |= panelModShift
	}
	if bits&(panelSideCtrlL|panelSideCtrlR) != 0 {
		mask |= panelModCtrl
	}
	if bits&(panelSideAltL|panelSideAltR) != 0 {
		mask |= panelModAlt
	}
	if bits&(panelSideWinL|panelSideWinR) != 0 {
		mask |= panelModWin
	}
	return mask
}

func (p *PanelFocus) updateModifiers(vk uint32, down bool) bool {
	var bit uint32
	switch vk {
	case 0x10: // VK_SHIFT
		if down {
			p.modBits |= panelSideShiftL | panelSideShiftR
		} else {
			p.modBits &^= panelSideShiftL | panelSideShiftR
		}
	case 0xA0:
		bit = panelSideShiftL
	case 0xA1:
		bit = panelSideShiftR
	case 0x11: // VK_CONTROL
		if down {
			p.modBits |= panelSideCtrlL | panelSideCtrlR
		} else {
			p.modBits &^= panelSideCtrlL | panelSideCtrlR
		}
	case 0xA2:
		bit = panelSideCtrlL
	case 0xA3:
		bit = panelSideCtrlR
	case 0x12: // VK_MENU
		if down {
			p.modBits |= panelSideAltL | panelSideAltR
		} else {
			p.modBits &^= panelSideAltL | panelSideAltR
		}
	case 0xA4:
		bit = panelSideAltL
	case 0xA5:
		bit = panelSideAltR
	case 0x5B:
		bit = panelSideWinL
	case 0x5C:
		bit = panelSideWinR
	default:
		return false
	}
	if bit != 0 {
		if down {
			p.modBits |= bit
		} else {
			p.modBits &^= bit
		}
	}
	p.mods = modifierMask(p.modBits)
	return true
}

// Releases can precede hook installation or go to another desktop while
// pinned. On a non-modifier press, the async state reflects all preceding
// modifier transitions, including those the hook missed.
func (p *PanelFocus) reconcileModifiers(held uint32) bool {
	before := p.mods
	p.modBits = held
	p.mods = modifierMask(held)
	return p.mods != before
}
