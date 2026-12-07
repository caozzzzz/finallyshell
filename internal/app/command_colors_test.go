package app

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"finallyshell/internal/config"
	"finallyshell/internal/termcolor"
	"finallyshell/locales"
)

type colorStubRW struct {
	chunks [][]byte
	idx    int
}

func (s *colorStubRW) Read(p []byte) (int, error) {
	if s.idx >= len(s.chunks) {
		return 0, io.EOF
	}
	n := copy(p, s.chunks[s.idx])
	s.idx++
	return n, nil
}
func (s *colorStubRW) Write(p []byte) (int, error) { return len(p), nil }
func (s *colorStubRW) Close() error                { return nil }

func TestCommandAndOutputColorsUIAndLiveUpdate(t *testing.T) {
	a, plat := testApp(t)

	// Attach an open SSH pane with a termcolor-wrapped paneConn.
	rw := &colorStubRW{
		chunks: [][]byte{
			[]byte("user@host:~$ "),
			[]byte("ls\r\nfile.txt\r\n"),
		},
	}
	p := newPane()
	p.conn = newPaneConn(termcolor.Wrap(rw, a.termColorConfig()))
	p.conn.start()
	s := &Session{ID: 1, Host: &config.Host{ID: "h1", Name: "srv", Addr: "127.0.0.1"}, status: statusConnected}
	s.panes.reset(p)
	a.sessions = []*Session{s}

	a.optionsNav.Page = pageColors
	a.openOptions()
	tt := plat.show(t, WindowOptions)
	tt.Frame()

	// Toggle on "Color commands and output separately".
	if err := tt.Click(locales.TermHighlightCommands()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.TermHighlightCommands {
		t.Fatal("expected TermHighlightCommands to be true after clicking checkbox")
	}

	// Pick preset swatches for command and output colors.
	if err := tt.Click("#7dd3fc"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.TermCommandColor != "#7dd3fc" {
		t.Fatalf("TermCommandColor = %q, want #7dd3fc", a.settings.TermCommandColor)
	}
	if err := tt.Click("#bbf7d0"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.TermOutputColor != "#bbf7d0" {
		t.Fatalf("TermOutputColor = %q, want #bbf7d0", a.settings.TermOutputColor)
	}

	// Verify settings persisted to disk.
	saved := config.LoadSettings()
	if !saved.TermHighlightCommands || saved.TermCommandColor != "#7dd3fc" || saved.TermOutputColor != "#bbf7d0" {
		t.Fatalf("saved settings mismatch: %+v", saved)
	}

	// The open paneConn should immediately use the updated colors on Read.
	var out bytes.Buffer
	buf := make([]byte, 256)
	for {
		n, err := p.conn.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	got := out.String()
	// #7dd3fc -> RGB(125, 211, 252), #bbf7d0 -> RGB(187, 247, 208)
	if !strings.Contains(got, "\x1b[38;2;125;211;252mls") {
		t.Errorf("command color not applied to live pane: %q", got)
	}
	if !strings.Contains(got, "\x1b[38;2;187;247;208mfile.txt") {
		t.Errorf("output color not applied to live pane: %q", got)
	}

	// Restore defaults clears both colors and turns highlighting back off.
	tt.Scroll(500, 400, 0, 300)
	if err := tt.Click(locales.LookRestoreDefaults()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.TermHighlightCommands || a.settings.TermCommandColor != "" || a.settings.TermOutputColor != "" {
		t.Fatalf("defaults not restored: %+v", a.settings)
	}
}
