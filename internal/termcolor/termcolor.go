// Package termcolor wraps a terminal byte stream to color typed commands and
// command output with distinct foreground colors, while leaving explicit ANSI
// colors and full-screen (alternate-screen) applications untouched.
//
// When the remote shell emits OSC 133 semantic prompt markers (133;A/B/C/D),
// transitions follow those markers exactly. Otherwise, a lightweight heuristic
// detects shell prompts at the end of a read chunk and switches to output
// coloring when a newline ends the command line.
package termcolor

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// Config controls command and output foreground coloring.
type Config struct {
	Enabled bool
	Command string // #rrggbb hex color for typed commands; "" keeps theme foreground
	Output  string // #rrggbb hex color for command output; "" keeps theme foreground
}

// RGB is a 24-bit color parsed from a hex string.
type RGB struct {
	R, G, B uint8
}

// ParseHex parses a 6-digit RGB hex color, with or without a leading '#'.
func ParseHex(s string) (RGB, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return RGB{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return RGB{}, false
	}
	return RGB{
		R: uint8(v >> 16),
		G: uint8(v >> 8),
		B: uint8(v),
	}, true
}

// NormalizeHex returns s as a lowercase "#rrggbb" string, or "" if invalid.
func NormalizeHex(s string) string {
	c, ok := ParseHex(s)
	if !ok {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func sgrForeground(hex string) string {
	c, ok := ParseHex(hex)
	if !ok {
		return ""
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B)
}

const sgrResetFg = "\x1b[39m"

type mode uint8

const (
	modeNeutral mode = iota
	modePrompt
	modeCommand
	modeOutput
)

type escState uint8

const (
	escNormal escState = iota
	escGotESC
	escCSI
	escOSC
	escOSCEsc
)

type resizer interface{ Resize(int, int) error }

// Conn wraps an io.ReadWriteCloser, injecting ANSI foreground SGR sequences
// into the Read stream to distinguish typed commands from command output.
type Conn struct {
	rw io.ReadWriteCloser

	mu        sync.Mutex
	cfg       Config
	cmdSGR    string
	outSGR    string
	needReset bool // emit sgrResetFg on next Read after disabling

	// Read-goroutine-only state.
	readBuf   []byte
	outBuf    []byte
	mode      mode
	altScreen bool
	hasOSC133 bool
	esc       escState
	escBuf    []byte
	lineBuf   []byte
}

// Wrap wraps rw with a Conn using cfg.
func Wrap(rw io.ReadWriteCloser, cfg Config) *Conn {
	c := &Conn{
		rw:      rw,
		readBuf: make([]byte, 4096),
	}
	c.SetConfig(cfg)
	return c
}

// SetConfig updates the active coloring configuration. It is safe to call
// concurrently with Read and Write.
func (c *Conn) SetConfig(cfg Config) {
	c.mu.Lock()
	wasEnabled := c.cfg.Enabled
	c.cfg = cfg
	c.cmdSGR = sgrForeground(cfg.Command)
	c.outSGR = sgrForeground(cfg.Output)
	if wasEnabled && !cfg.Enabled {
		c.needReset = true
	}
	c.mu.Unlock()
}

func (c *Conn) snapshot() (enabled bool, cmdSGR, outSGR string, needReset bool) {
	c.mu.Lock()
	enabled = c.cfg.Enabled
	cmdSGR = c.cmdSGR
	outSGR = c.outSGR
	needReset = c.needReset
	c.needReset = false
	c.mu.Unlock()
	return
}

func (c *Conn) Write(p []byte) (int, error) { return c.rw.Write(p) }
func (c *Conn) Close() error                { return c.rw.Close() }

// Resize forwards terminal size changes when the underlying connection supports them.
func (c *Conn) Resize(cols, rows int) error {
	if r, ok := c.rw.(resizer); ok {
		return r.Resize(cols, rows)
	}
	return nil
}

func (c *Conn) Read(p []byte) (int, error) {
	if len(c.outBuf) > 0 {
		n := copy(p, c.outBuf)
		c.outBuf = c.outBuf[n:]
		return n, nil
	}
	n, err := c.rw.Read(c.readBuf)
	if n > 0 {
		c.process(c.readBuf[:n])
		copied := copy(p, c.outBuf)
		c.outBuf = c.outBuf[copied:]
		return copied, err
	}
	return 0, err
}

func (c *Conn) process(chunk []byte) {
	enabled, cmdSGR, outSGR, needReset := c.snapshot()
	if needReset && !c.altScreen {
		c.outBuf = append(c.outBuf, sgrResetFg...)
	}

	activeSGR := func() string {
		if !enabled || c.altScreen {
			return ""
		}
		switch c.mode {
		case modeCommand:
			return cmdSGR
		case modeOutput:
			return outSGR
		default:
			return ""
		}
	}

	for _, b := range chunk {
		switch c.esc {
		case escNormal:
			if b == 0x1b {
				c.outBuf = append(c.outBuf, b)
				c.esc = escGotESC
				continue
			}
			c.outBuf = append(c.outBuf, b)
			if c.altScreen || c.hasOSC133 {
				continue
			}
			switch b {
			case '\n':
				c.lineBuf = c.lineBuf[:0]
				if c.mode == modeCommand {
					c.mode = modeOutput
					if enabled && outSGR != "" {
						c.outBuf = append(c.outBuf, outSGR...)
					}
				}
			case '\r':
				c.lineBuf = c.lineBuf[:0]
			case '\b', 0x7f:
				if len(c.lineBuf) > 0 {
					_, size := utf8.DecodeLastRune(c.lineBuf)
					c.lineBuf = c.lineBuf[:len(c.lineBuf)-size]
				}
			default:
				if b >= 0x20 && len(c.lineBuf) < 200 {
					c.lineBuf = append(c.lineBuf, b)
				}
			}

		case escGotESC:
			c.outBuf = append(c.outBuf, b)
			switch b {
			case '[':
				c.esc = escCSI
				c.escBuf = c.escBuf[:0]
			case ']':
				c.esc = escOSC
				c.escBuf = c.escBuf[:0]
			default:
				c.esc = escNormal
			}

		case escCSI:
			c.outBuf = append(c.outBuf, b)
			if len(c.escBuf) < 256 {
				c.escBuf = append(c.escBuf, b)
			}
			if b >= 0x40 && b <= 0x7e {
				c.esc = escNormal
				c.handleCSI(c.escBuf, enabled, activeSGR)
			}

		case escOSC:
			c.outBuf = append(c.outBuf, b)
			if b == 0x07 { // BEL terminates OSC
				c.esc = escNormal
				c.handleOSC(c.escBuf, enabled, cmdSGR, outSGR)
			} else if b == 0x1b {
				c.esc = escOSCEsc
			} else if len(c.escBuf) < 256 {
				c.escBuf = append(c.escBuf, b)
			}

		case escOSCEsc:
			c.outBuf = append(c.outBuf, b)
			if b == '\\' { // ST (ESC \) terminates OSC
				c.esc = escNormal
				c.handleOSC(c.escBuf, enabled, cmdSGR, outSGR)
			} else {
				c.esc = escNormal
			}
		}
	}

	// End of read chunk: in heuristic mode, check whether the trailing
	// incomplete line looks like a shell prompt waiting for input.
	if !c.altScreen && !c.hasOSC133 && c.esc == escNormal && c.mode != modeCommand {
		if looksLikePrompt(c.lineBuf) {
			c.mode = modeCommand
			if enabled && cmdSGR != "" {
				c.outBuf = append(c.outBuf, cmdSGR...)
			}
		}
	}
}

func (c *Conn) handleCSI(seq []byte, enabled bool, activeSGR func() string) {
	if len(seq) == 0 {
		return
	}
	final := seq[len(seq)-1]
	params := string(seq[:len(seq)-1])

	switch final {
	case 'h':
		if isAltScreenParam(params) {
			c.altScreen = true
			c.lineBuf = c.lineBuf[:0]
			if enabled {
				c.outBuf = append(c.outBuf, sgrResetFg...)
			}
		}
	case 'l':
		if isAltScreenParam(params) {
			c.altScreen = false
			c.mode = modeNeutral
			c.lineBuf = c.lineBuf[:0]
		}
	case 'm':
		if !c.altScreen && enabled && sgrResetsForeground(params) {
			if sgr := activeSGR(); sgr != "" {
				c.outBuf = append(c.outBuf, sgr...)
			}
		}
	}
}

func (c *Conn) handleOSC(osc []byte, enabled bool, cmdSGR, outSGR string) {
	if !bytes.HasPrefix(osc, []byte("133;")) {
		return
	}
	c.hasOSC133 = true
	rest := osc[4:]
	if len(rest) == 0 {
		return
	}
	switch rest[0] {
	case 'A': // prompt start
		c.mode = modePrompt
		c.lineBuf = c.lineBuf[:0]
		if !c.altScreen && enabled {
			c.outBuf = append(c.outBuf, sgrResetFg...)
		}
	case 'B': // command input start
		c.mode = modeCommand
		c.lineBuf = c.lineBuf[:0]
		if !c.altScreen && enabled && cmdSGR != "" {
			c.outBuf = append(c.outBuf, cmdSGR...)
		}
	case 'C': // command output start
		c.mode = modeOutput
		c.lineBuf = c.lineBuf[:0]
		if !c.altScreen && enabled && outSGR != "" {
			c.outBuf = append(c.outBuf, outSGR...)
		}
	case 'D': // command finished
		c.mode = modeNeutral
		c.lineBuf = c.lineBuf[:0]
		if !c.altScreen && enabled {
			c.outBuf = append(c.outBuf, sgrResetFg...)
		}
	}
}

func isAltScreenParam(params string) bool {
	if !strings.HasPrefix(params, "?") {
		return false
	}
	for _, part := range strings.Split(params[1:], ";") {
		if part == "1049" || part == "1047" || part == "47" {
			return true
		}
	}
	return false
}

// sgrResetsForeground reports whether an SGR parameter list leaves the
// foreground at the terminal default (e.g. "0", "", "39", "1;0") rather than
// setting an explicit foreground color afterward.
func sgrResetsForeground(params string) bool {
	if params == "" {
		return true
	}
	parts := strings.Split(params, ";")
	reset := false
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p == "" {
			reset = true
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			continue
		}
		switch {
		case n == 0 || n == 39:
			reset = true
		case (n >= 30 && n <= 37) || (n >= 90 && n <= 97):
			reset = false
		case n == 38:
			reset = false
			if i+1 < len(parts) {
				switch parts[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				}
			}
		case n == 48:
			if i+1 < len(parts) {
				switch parts[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				}
			}
		}
	}
	return reset
}

// looksLikePrompt reports whether line looks like a shell prompt waiting at the
// end of a read chunk for user command input.
func looksLikePrompt(line []byte) bool {
	if len(line) < 2 || len(line) > 160 {
		return false
	}
	s := string(line)
	for _, suffix := range []string{"$ ", "# ", "% ", "❯ ", "➜ ", "λ "} {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}
	// PowerShell / Windows cmd prompts such as "PS C:\Users\me> " or "C:\> ".
	if strings.HasSuffix(s, "> ") && (strings.HasPrefix(s, "PS ") || strings.Contains(s, ":\\")) {
		return true
	}
	return false
}
