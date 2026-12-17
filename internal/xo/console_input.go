package xo

import "encoding/binary"

// PointerButtons is the RFB pointer button mask.
type PointerButtons uint8

// RFB pointer button bits. Wheel buttons are transient: press and release
// follow each other for a single scroll notch.
const (
	PointerButtonLeft PointerButtons = 1 << iota
	PointerButtonMiddle
	PointerButtonRight
	PointerWheelUp
	PointerWheelDown
	PointerWheelLeft
	PointerWheelRight
)

// Key sends an RFB key event for an X11 keysym. The down flag is true for a
// key press and false for a release.
func (c *Console) Key(keysym uint32, down bool) error {
	if keysym == 0 {
		return nil
	}
	var message [8]byte
	message[0] = 4 // KeyEvent
	if down {
		message[1] = 1
	}
	binary.BigEndian.PutUint32(message[4:], keysym)
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := c.transport.Write(message[:])
	return err
}

// Pointer sends an RFB pointer event with the pressed button mask at a
// framebuffer position. Coordinates are clamped to the framebuffer bounds.
func (c *Console) Pointer(buttons PointerButtons, x, y int) error {
	width, height := c.Size()
	if width <= 0 || height <= 0 {
		return nil
	}
	var message [6]byte
	message[0] = 5 // PointerEvent
	message[1] = byte(buttons)
	binary.BigEndian.PutUint16(message[2:], uint16(min(max(x, 0), width-1)))
	binary.BigEndian.PutUint16(message[4:], uint16(min(max(y, 0), height-1)))
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := c.transport.Write(message[:])
	return err
}
