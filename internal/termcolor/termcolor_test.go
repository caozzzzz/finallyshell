package termcolor

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

type stubRW struct {
	chunks [][]byte
	idx    int
	wrote  bytes.Buffer
	cols   int
	rows   int
}

func (s *stubRW) Read(p []byte) (int, error) {
	if s.idx >= len(s.chunks) {
		return 0, io.EOF
	}
	n := copy(p, s.chunks[s.idx])
	s.idx++
	return n, nil
}

func (s *stubRW) Write(p []byte) (int, error) { return s.wrote.Write(p) }
func (s *stubRW) Close() error                { return nil }
func (s *stubRW) Resize(cols, rows int) error { s.cols, s.rows = cols, rows; return nil }

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	var buf bytes.Buffer
	tmp := make([]byte, 128)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
		}
		if err == io.EOF {
			return buf.String()
		}
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
	}
}

func TestParseAndNormalizeHex(t *testing.T) {
	if got := NormalizeHex("#FFD166"); got != "#ffd166" {
		t.Fatalf("NormalizeHex(#FFD166) = %q", got)
	}
	if got := NormalizeHex(" 94a3b8 "); got != "#94a3b8" {
		t.Fatalf("NormalizeHex(94a3b8) = %q", got)
	}
	for _, bad := range []string{"", "#fff", "#gggggg", "12345"} {
		if got := NormalizeHex(bad); got != "" {
			t.Errorf("NormalizeHex(%q) = %q, want empty", bad, got)
		}
	}
}

func TestOSC133CommandAndOutputColors(t *testing.T) {
	rw := &stubRW{
		chunks: [][]byte{
			[]byte("\x1b]133;A\x07user@host:~$ \x1b]133;B\x07ls -la\r\n\x1b]133;C\x07\x1b[34mdir\x1b[0m plain\r\n\x1b]133;D;0\x07"),
		},
	}
	c := Wrap(rw, Config{Enabled: true, Command: "#ffd166", Output: "#94a3b8"})
	got := readAll(t, c)

	cmdSGR := "\x1b[38;2;255;209;102m"
	outSGR := "\x1b[38;2;148;163;184m"

	if !strings.Contains(got, "\x1b]133;B\x07"+cmdSGR+"ls -la") {
		t.Errorf("command not colored: %q", got)
	}
	if !strings.Contains(got, "\x1b]133;C\x07"+outSGR+"\x1b[34mdir\x1b[0m"+outSGR+" plain") {
		t.Errorf("output not colored or ANSI reset not re-applied: %q", got)
	}
	if !strings.HasSuffix(got, "\x1b]133;D;0\x07"+sgrResetFg) {
		t.Errorf("expected fg reset after 133;D: %q", got)
	}
}

func TestHeuristicPromptAndOutput(t *testing.T) {
	rw := &stubRW{
		chunks: [][]byte{
			[]byte("\x1b[32muser@host\x1b[0m:~$ "),
			[]byte("echo hi"),
			[]byte("\r\nhi\r\n"),
			[]byte("\x1b[32muser@host\x1b[0m:~$ "),
		},
	}
	c := Wrap(rw, Config{Enabled: true, Command: "#ffd166", Output: "#94a3b8"})
	got := readAll(t, c)

	cmdSGR := "\x1b[38;2;255;209;102m"
	outSGR := "\x1b[38;2;148;163;184m"

	if !strings.Contains(got, "$ "+cmdSGR+"echo hi\r\n"+outSGR+"hi\r\n") {
		t.Errorf("unexpected heuristic output: %q", got)
	}
	if !strings.HasSuffix(got, "$ "+cmdSGR) {
		t.Errorf("expected second prompt to re-enter command color: %q", got)
	}
}

func TestAltScreenBypassesColoring(t *testing.T) {
	rw := &stubRW{
		chunks: [][]byte{
			[]byte("user@host:~$ "),
			[]byte("vim\r\n\x1b[?1049h\x1b[0minside vim\r\nuser@host:~$ \x1b[?1049l"),
		},
	}
	c := Wrap(rw, Config{Enabled: true, Command: "#ffd166", Output: "#94a3b8"})
	got := readAll(t, c)

	if strings.Contains(got, "inside vim\r\nuser@host:~$ \x1b[38;2;") {
		t.Errorf("alt screen should not inject colors: %q", got)
	}
	if !strings.Contains(got, "\x1b[?1049h"+sgrResetFg+"\x1b[0minside vim") {
		t.Errorf("expected fg reset when entering alt screen: %q", got)
	}
}

func TestDisabledPassesThroughAndResetsOnToggleOff(t *testing.T) {
	rw := &stubRW{
		chunks: [][]byte{
			[]byte("user@host:~$ "),
			[]byte("ls\r\n"),
		},
	}
	c := Wrap(rw, Config{Enabled: true, Command: "#ffd166", Output: "#94a3b8"})
	buf := make([]byte, 128)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(buf[:n]), "\x1b[38;2;255;209;102m") {
		t.Fatalf("expected command color on first read: %q", string(buf[:n]))
	}
	c.SetConfig(Config{Enabled: false, Command: "#ffd166", Output: "#94a3b8"})
	n, err = c.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if string(buf[:n]) != sgrResetFg+"ls\r\n" {
		t.Fatalf("expected fg reset and plain text after disabling, got %q", string(buf[:n]))
	}
}

func TestSGRResetsForeground(t *testing.T) {
	cases := []struct {
		params string
		want   bool
	}{
		{"", true},
		{"0", true},
		{"00", true},
		{"39", true},
		{"1;0", true},
		{"0;32", false},
		{"38;2;0;0;0", false},
		{"48;2;0;0;0", false},
		{"0;48;2;0;0;0", true},
		{"0;38;5;196", false},
	}
	for _, tc := range cases {
		if got := sgrResetsForeground(tc.params); got != tc.want {
			t.Errorf("sgrResetsForeground(%q) = %v, want %v", tc.params, got, tc.want)
		}
	}
}

func TestResizeForwarded(t *testing.T) {
	rw := &stubRW{}
	c := Wrap(rw, Config{})
	if err := c.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	if rw.cols != 120 || rw.rows != 40 {
		t.Fatalf("Resize got %dx%d, want 120x40", rw.cols, rw.rows)
	}
}
