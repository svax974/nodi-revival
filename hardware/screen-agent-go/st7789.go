package main

import (
	"fmt"
	"image"
	"time"

	"periph.io/x/conn/v3/gpio"
	"periph.io/x/conn/v3/gpio/gpioreg"
	"periph.io/x/conn/v3/physic"
	"periph.io/x/conn/v3/spi"
	"periph.io/x/conn/v3/spi/spireg"
	"periph.io/x/host/v3"
)

// Display is a minimal ST7789 driver over SPI. The init sequence is the one
// validated by the Python agent on the NOD-I v1 reference box.
type Display struct {
	port     spi.PortCloser
	conn     spi.Conn
	dc       gpio.PinIO
	rst      gpio.PinIO
	bl       gpio.PinIO
	width    int
	height   int
	rotation int
	pixels   []byte
}

func OpenDisplay(config Config) (*Display, error) {
	if _, err := host.Init(); err != nil {
		return nil, fmt.Errorf("periph host init: %w", err)
	}

	name := fmt.Sprintf("SPI%d.%d", config.SPIPort, config.SPIChipSelect)
	port, err := spireg.Open(name)
	if err != nil {
		port, err = spireg.Open("")
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", name, err)
		}
	}
	connection, err := port.Connect(80*physic.MegaHertz, spi.Mode0, 8)
	if err != nil {
		return nil, fmt.Errorf("spi connect: %w", err)
	}

	display := &Display{
		port:     port,
		conn:     connection,
		width:    config.Width,
		height:   config.Height,
		rotation: config.Rotation,
	}
	display.dc = gpioreg.ByName(fmt.Sprintf("GPIO%d", config.DCPin))
	if display.dc == nil {
		return nil, fmt.Errorf("GPIO%d (dc) not found", config.DCPin)
	}
	if err := display.dc.Out(gpio.Low); err != nil {
		return nil, fmt.Errorf("dc output: %w", err)
	}
	if config.ResetPin >= 0 {
		display.rst = gpioreg.ByName(fmt.Sprintf("GPIO%d", config.ResetPin))
	}
	if config.BacklightPin >= 0 {
		display.bl = gpioreg.ByName(fmt.Sprintf("GPIO%d", config.BacklightPin))
	}
	if display.bl != nil {
		_ = display.bl.Out(gpio.Low)
		time.Sleep(100 * time.Millisecond)
		_ = display.bl.Out(gpio.High)
	}
	display.reset()
	if err := display.init(); err != nil {
		return nil, err
	}
	display.pixels = make([]byte, config.Width*config.Height*2)
	return display, nil
}

func (d *Display) reset() {
	if d.rst == nil {
		return
	}
	_ = d.rst.Out(gpio.High)
	time.Sleep(500 * time.Millisecond)
	_ = d.rst.Out(gpio.Low)
	time.Sleep(500 * time.Millisecond)
	_ = d.rst.Out(gpio.High)
	time.Sleep(500 * time.Millisecond)
}

func (d *Display) command(command byte, data ...byte) error {
	if err := d.dc.Out(gpio.Low); err != nil {
		return err
	}
	if err := d.conn.Tx([]byte{command}, nil); err != nil {
		return err
	}
	if len(data) > 0 {
		if err := d.dc.Out(gpio.High); err != nil {
			return err
		}
		if err := d.conn.Tx(data, nil); err != nil {
			return err
		}
	}
	return nil
}

func (d *Display) init() error {
	if err := d.command(0x01); err != nil { // SWRESET
		return err
	}
	time.Sleep(150 * time.Millisecond)
	if err := d.command(0x36, 0x70); err != nil { // MADCTL
		return err
	}
	if err := d.command(0xB2, 0x0C, 0x0C, 0x00, 0x33, 0x33); err != nil { // FRMCTR2
		return err
	}
	if err := d.command(0x3A, 0x05); err != nil { // COLMOD: 16-bit RGB565
		return err
	}
	if err := d.command(0xB7, 0x14); err != nil { // GCTRL
		return err
	}
	if err := d.command(0xBB, 0x37); err != nil { // VCOMS
		return err
	}
	if err := d.command(0xC0, 0x2C); err != nil { // LCMCTRL
		return err
	}
	if err := d.command(0xC2, 0x01); err != nil { // VDVVRHEN
		return err
	}
	if err := d.command(0xC3, 0x12); err != nil { // VRHS
		return err
	}
	if err := d.command(0xC4, 0x20); err != nil { // VDVS
		return err
	}
	if err := d.command(0xD0, 0xA4, 0xA1); err != nil { // PWCTRL1
		return err
	}
	if err := d.command(0xC6, 0x0F); err != nil { // FRCTRL2
		return err
	}
	if err := d.command(0xE0, // GMCTRP1
		0xD0, 0x04, 0x0D, 0x11, 0x13, 0x2B, 0x3F,
		0x54, 0x4C, 0x18, 0x0D, 0x0B, 0x1F, 0x23); err != nil {
		return err
	}
	if err := d.command(0xE1, // GMCTRN1
		0xD0, 0x04, 0x0C, 0x11, 0x13, 0x2C, 0x3F,
		0x44, 0x51, 0x2F, 0x1F, 0x1F, 0x20, 0x23); err != nil {
		return err
	}
	if err := d.command(0x21); err != nil { // INVON
		return err
	}
	if err := d.command(0x11); err != nil { // SLPOUT
		return err
	}
	if err := d.command(0x29); err != nil { // DISPON
		return err
	}
	time.Sleep(100 * time.Millisecond)
	return nil
}

func (d *Display) setWindow() error {
	if err := d.command(0x2A, // CASET
		0x00, 0x00, byte((d.width-1)>>8), byte((d.width-1)&0xFF)); err != nil {
		return err
	}
	if err := d.command(0x2B, // RASET
		0x00, 0x00, byte((d.height-1)>>8), byte((d.height-1)&0xFF)); err != nil {
		return err
	}
	return d.command(0x2C) // RAMWR
}

func (d *Display) encode(img *image.RGBA) {
	width, height := d.width, d.height
	for y := 0; y < height; y++ {
		sourceY := y
		if d.rotation == 180 {
			sourceY = height - 1 - y
		}
		row := img.Pix[sourceY*img.Stride:]
		for x := 0; x < width; x++ {
			sourceX := x
			if d.rotation == 180 {
				sourceX = width - 1 - x
			}
			offset := sourceX * 4
			red, green, blue := row[offset], row[offset+1], row[offset+2]
			value := uint16(red&0xF8)<<8 | uint16(green&0xFC)<<3 | uint16(blue&0xF8)>>3
			target := (y*width + x) * 2
			d.pixels[target] = byte(value >> 8)
			d.pixels[target+1] = byte(value)
		}
	}
}

func (d *Display) Show(img *image.RGBA) error {
	if err := d.setWindow(); err != nil {
		return err
	}
	d.encode(img)
	if err := d.dc.Out(gpio.High); err != nil {
		return err
	}
	// 4 KB chunks match the validated Python driver and keep CS toggling safe.
	for start := 0; start < len(d.pixels); start += 4096 {
		end := min(start+4096, len(d.pixels))
		if err := d.conn.Tx(d.pixels[start:end], nil); err != nil {
			return err
		}
	}
	return nil
}

func (d *Display) Backlight(on bool) error {
	if d.bl == nil {
		return fmt.Errorf("backlight unavailable")
	}
	if on {
		return d.bl.Out(gpio.High)
	}
	return d.bl.Out(gpio.Low)
}

func (d *Display) Close() error {
	if d.bl != nil {
		_ = d.bl.Out(gpio.Low)
	}
	return d.port.Close()
}
