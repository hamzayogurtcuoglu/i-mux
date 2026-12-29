package desktop

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// helperCS is the C# that does the desktop on Windows: compiled once per
// request by the PowerShell process (C# 5: Windows PowerShell 5.1's).
// The process is DPI aware, so windows, pictures and the mouse share
// physical pixels.
const helperCS = `
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Drawing.Imaging;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;

public static class ImuxDesk {
	[StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left, Top, Right, Bottom; }
	[StructLayout(LayoutKind.Sequential)] struct MOUSEINPUT { public int dx; public int dy; public uint mouseData; public uint dwFlags; public uint time; public IntPtr dwExtraInfo; }
	[StructLayout(LayoutKind.Sequential)] struct KEYBDINPUT { public ushort wVk; public ushort wScan; public uint dwFlags; public uint time; public IntPtr dwExtraInfo; }
	[StructLayout(LayoutKind.Explicit)] struct INPUTUNION { [FieldOffset(0)] public MOUSEINPUT mi; [FieldOffset(0)] public KEYBDINPUT ki; }
	[StructLayout(LayoutKind.Sequential)] struct INPUT { public uint type; public INPUTUNION u; }
	delegate bool EnumProc(IntPtr h, IntPtr l);
	[DllImport("user32.dll")] static extern bool SetProcessDPIAware();
	[DllImport("user32.dll")] static extern IntPtr SetThreadDpiAwarenessContext(IntPtr c);
	[DllImport("user32.dll")] static extern int GetSystemMetrics(int i);
	[DllImport("user32.dll")] static extern uint GetDpiForWindow(IntPtr h);
	[DllImport("shcore.dll")] static extern int GetDpiForMonitor(IntPtr m, int type, out uint x, out uint y);
	[DllImport("user32.dll")] static extern bool EnumWindows(EnumProc f, IntPtr l);
	[DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);
	[DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
	[DllImport("user32.dll")] static extern int GetWindowTextLength(IntPtr h);
	[DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr h, out RECT r);
	[DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
	[DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();
	[DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr h);
	[DllImport("user32.dll")] static extern bool BringWindowToTop(IntPtr h);
	[DllImport("user32.dll")] static extern bool ShowWindow(IntPtr h, int c);
	[DllImport("user32.dll")] static extern bool IsIconic(IntPtr h);
	[DllImport("user32.dll")] static extern bool PrintWindow(IntPtr h, IntPtr dc, uint f);
	[DllImport("user32.dll")] static extern IntPtr GetAncestor(IntPtr h, uint f);
	[DllImport("user32.dll")] static extern bool SetCursorPos(int x, int y);
	[DllImport("user32.dll")] static extern uint SendInput(uint n, INPUT[] i, int size);
	[DllImport("dwmapi.dll")] static extern int DwmGetWindowAttribute(IntPtr h, int a, out int v, int s);
	[StructLayout(LayoutKind.Sequential)] struct WINDOWPLACEMENT { public int length, flags, showCmd, minX, minY, maxX, maxY; public RECT normal; }
	[StructLayout(LayoutKind.Sequential)] struct MONITORINFO { public int size; public RECT all, work; public uint flags; }
	[DllImport("user32.dll")] static extern IntPtr MonitorFromWindow(IntPtr h, uint f);
	[DllImport("user32.dll")] static extern bool GetMonitorInfo(IntPtr m, ref MONITORINFO i);
	[DllImport("user32.dll")] static extern int GetWindowLong(IntPtr h, int n);
	[DllImport("user32.dll")] static extern bool GetWindowPlacement(IntPtr h, ref WINDOWPLACEMENT p);
	[ComImport, Guid("a5cd92ff-29be-454c-8d04-d82879fb3f1b"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
	public interface IVirtualDesktopManager {
		[PreserveSig] int IsWindowOnCurrentVirtualDesktop(IntPtr h, out int on);
	}
	static IVirtualDesktopManager desktops;

	// Per monitor: aware of the system's scale only, a window on a monitor with
	// another one is told in coordinates its picture and the mouse do not have.
	static ImuxDesk() {
		SetProcessDPIAware();
		try { SetThreadDpiAwarenessContext(new IntPtr(-4)); } catch (EntryPointNotFoundException) {} // before Windows 10 1607
	}

	static IntPtr H(string id) { return new IntPtr(long.Parse(id)); }
	static bool Cloaked(IntPtr h) {
		int c = 0;
		DwmGetWindowAttribute(h, 14, out c, 4);
		return c != 0;
	}
	// Elsewhere: a cloaked window is on another virtual desktop, not a
	// suspended app's (which Windows says is on this one).
	static bool Elsewhere(IntPtr h) {
		try {
			if (desktops == null) desktops = (IVirtualDesktopManager)Activator.CreateInstance(System.Type.GetTypeFromCLSID(new Guid("aa509086-5ca9-4c25-8f95-589d3c07b48a")));
			int on = 1;
			return desktops.IsWindowOnCurrentVirtualDesktop(h, out on) == 0 && on == 0;
		} catch (Exception) { return false; }
	}
	static string Flat(string s) { return s.Replace("\t", " ").Replace("\r", " ").Replace("\n", " "); }

	[DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
	[StructLayout(LayoutKind.Sequential, Pack = 4)] struct PROPERTYKEY { public Guid fmt; public uint pid; }
	[StructLayout(LayoutKind.Sequential)] struct PROPVARIANT { public ushort vt, r1, r2, r3; public IntPtr p, q; }
	[ComImport, Guid("886d8eeb-8cf2-4446-8d02-cdba1dbdcf99"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
	interface IPropertyStore {
		[PreserveSig] int GetCount(out uint n);
		[PreserveSig] int GetAt(uint i, out PROPERTYKEY k);
		[PreserveSig] int GetValue(ref PROPERTYKEY k, out PROPVARIANT v);
	}
	[DllImport("shell32.dll")] static extern int SHGetPropertyStoreForWindow(IntPtr h, ref Guid iid, out IPropertyStore s);
	[DllImport("ole32.dll")] static extern int PropVariantClear(ref PROPVARIANT v);
	// AppID is the id of a window's app, "" when it says none: the same in
	// every language, minimized too.
	static string AppID(IntPtr h) {
		var iid = typeof(IPropertyStore).GUID;
		IPropertyStore s;
		if (SHGetPropertyStoreForWindow(h, ref iid, out s) != 0 || s == null) return "";
		try {
			var k = new PROPERTYKEY { fmt = new Guid("9f4c2855-9f79-4b39-a8d0-e1d42de1d5f3"), pid = 5 };
			PROPVARIANT v;
			if (s.GetValue(ref k, out v) != 0) return "";
			string id = v.vt == 31 ? Marshal.PtrToStringUni(v.p) : "";
			PropVariantClear(ref v);
			return id ?? "";
		} finally { Marshal.ReleaseComObject(s); }
	}
	// App is the program of a window. A console's window goes by whatever runs
	// in it (python, wsl), which would hide that it is a terminal; Windows' own
	// Settings by the host of the store's apps, with a title in the user's language.
	static string App(IntPtr h) {
		uint pid;
		GetWindowThreadProcessId(h, out pid);
		string app = "";
		try { using (var p = Process.GetProcessById((int)pid)) app = p.ProcessName; } catch (Exception) {}
		var c = new StringBuilder(64);
		GetClassName(h, c, 64);
		string a = app.ToLowerInvariant();
		if (c.ToString() == "ConsoleWindowClass" && a != "cmd" && a != "powershell" && a != "pwsh" && a != "conhost") app += " (conhost)";
		if (a == "applicationframehost" && AppID(h).StartsWith("windows.immersivecontrolpanel", StringComparison.OrdinalIgnoreCase)) app += " (SystemSettings)";
		return app;
	}

	public static string Windows() {
		var sb = new StringBuilder();
		EnumWindows(delegate(IntPtr h, IntPtr l) {
			if (!IsWindowVisible(h) || GetAncestor(h, 2) != h) return true;
			bool away = Cloaked(h);
			if (away && !Elsewhere(h)) return true;
			int n = GetWindowTextLength(h);
			if (n == 0) return true;
			var t = new StringBuilder(n + 1);
			GetWindowText(h, t, n + 1);
			RECT r;
			GetWindowRect(h, out r);
			if (IsIconic(h)) {
				away = true;
				var p = new WINDOWPLACEMENT();
				p.length = Marshal.SizeOf(typeof(WINDOWPLACEMENT));
				if (GetWindowPlacement(h, ref p)) r = p.normal; // the size it is restored to
			}
			sb.Append(h.ToInt64()).Append('\t').Append(Flat(App(h))).Append('\t').Append(r.Left).Append('\t').Append(r.Top).Append('\t')
				.Append(r.Right - r.Left).Append('\t').Append(r.Bottom - r.Top).Append('\t').Append(away ? 1 : 0).Append('\t').Append(Flat(t.ToString())).Append('\n');
			return true;
		}, IntPtr.Zero);
		return sb.ToString();
	}

	public static string Shot(string id, int maxW) {
		IntPtr h = H(id);
		if (Cloaked(h)) throw new Exception("the window is on another desktop");
		if (IsIconic(h)) ShowWindow(h, 4);
		RECT r;
		if (!GetWindowRect(h, out r)) throw new Exception("the window is not there any more");
		int w = r.Right - r.Left, ht = r.Bottom - r.Top;
		if (w <= 0 || ht <= 0) throw new Exception("the window has no size");
		double drawn = Drawn(h);
		using (var bmp = new Bitmap(Math.Max(1, (int)(w * drawn)), Math.Max(1, (int)(ht * drawn)), PixelFormat.Format32bppArgb)) {
			using (var g = Graphics.FromImage(bmp)) {
				IntPtr dc = g.GetHdc();
				try { PrintWindow(h, dc, 2); } finally { g.ReleaseHdc(dc); }
			}
			return Told(bmp, r.Left, r.Top, w, ht, maxW);
		}
	}

	// Drawn is the size a window draws itself in, of the one it has on the
	// screen: Windows stretches one that does not know its monitor's scale.
	static double Drawn(IntPtr h) {
		try {
			uint own = GetDpiForWindow(h), x, y;
			if (own == 0 || GetDpiForMonitor(MonitorFromWindow(h, 2), 0, out x, out y) != 0 || x == 0) return 1;
			return (double)own / x;
		} catch (EntryPointNotFoundException) { return 1; } // before Windows 10 1607
	}

	// Told is a picture of what is w by ht at (left, top) on the screen, as
	// the Go side reads it, at most maxW wide.
	static string Told(Bitmap bmp, int left, int top, int w, int ht, int maxW) {
		Bitmap pic = bmp;
		if (bmp.Width > maxW) {
			int nh = Math.Max(1, bmp.Height * maxW / bmp.Width);
			pic = new Bitmap(maxW, nh);
			using (var g2 = Graphics.FromImage(pic)) {
				g2.InterpolationMode = InterpolationMode.HighQualityBicubic;
				g2.DrawImage(bmp, 0, 0, maxW, nh);
			}
		}
		using (var ms = new MemoryStream()) {
			pic.Save(ms, ImageFormat.Png);
			if (pic != bmp) pic.Dispose();
			return left + "\t" + top + "\t" + w + "\t" + ht + "\t" + Convert.ToBase64String(ms.ToArray());
		}
	}

	// Stack is what is drawn on the screen, front to back, as Windows writes
	// it (over in place of away), after a line for the screen. A window that
	// lets clicks through takes none.
	public static string Stack() {
		var mi = new MONITORINFO();
		mi.size = Marshal.SizeOf(typeof(MONITORINFO));
		if (!GetMonitorInfo(MonitorFromWindow(GetForegroundWindow(), 1), ref mi)) throw new Exception("Windows tells of no screen");
		var sb = new StringBuilder();
		sb.Append("0\tscreen\t").Append(mi.all.Left).Append('\t').Append(mi.all.Top).Append('\t').Append(mi.all.Right - mi.all.Left).Append('\t').Append(mi.all.Bottom - mi.all.Top).Append("\t0\t\n");
		EnumWindows(delegate(IntPtr h, IntPtr l) {
			if (!IsWindowVisible(h) || GetAncestor(h, 2) != h || IsIconic(h) || Cloaked(h)) return true;
			int ex = GetWindowLong(h, -20);
			RECT r;
			if ((ex & 0x20) != 0 || !GetWindowRect(h, out r) || r.Right <= r.Left || r.Bottom <= r.Top) return true;
			var t = new StringBuilder(512);
			GetWindowText(h, t, 512);
			sb.Append(h.ToInt64()).Append('\t').Append(Flat(App(h))).Append('\t').Append(r.Left).Append('\t').Append(r.Top).Append('\t')
				.Append(r.Right - r.Left).Append('\t').Append(r.Bottom - r.Top).Append('\t').Append((ex & 0x80008) != 0 ? 1 : 0).Append('\t').Append(Flat(t.ToString())).Append('\n');
			return true;
		}, IntPtr.Zero);
		return sb.ToString();
	}

	public static string ShotScreen(int x, int y, int w, int h, int maxW) {
		using (var bmp = new Bitmap(w, h, PixelFormat.Format32bppRgb)) {
			using (var g = Graphics.FromImage(bmp)) g.CopyFromScreen(x, y, 0, 0, new Size(w, h));
			return Told(bmp, x, y, w, h, maxW);
		}
	}

	static INPUT KeyIn(ushort vk, ushort scan, uint flags) { var i = new INPUT(); i.type = 1; i.u.ki.wVk = vk; i.u.ki.wScan = scan; i.u.ki.dwFlags = flags; return i; }
	static INPUT MouseIn(uint flags, uint data) { var i = new INPUT(); i.type = 0; i.u.mi.dwFlags = flags; i.u.mi.mouseData = data; return i; }
	static void Send(List<INPUT> l) {
		var a = l.ToArray();
		if (SendInput((uint)a.Length, a, Marshal.SizeOf(typeof(INPUT))) != a.Length)
			throw new Exception("Windows refused the input (a program run as administrator takes none from a normal one)");
	}

	public static void Focus(string id) {
		IntPtr h = H(id);
		if (IsIconic(h)) ShowWindow(h, 9);
		if (GetForegroundWindow() == h) return;
		// Only who gave the last input may set the foreground: a mouse that does
		// not move. An Alt press would open the menu of the window in front.
		var l = new List<INPUT>();
		l.Add(MouseIn(0, 0));
		Send(l);
		SetForegroundWindow(h);
		BringWindowToTop(h);
	}

	[StructLayout(LayoutKind.Sequential)] struct LASTINPUTINFO { public uint cbSize; public uint dwTime; }
	[DllImport("user32.dll")] static extern bool GetLastInputInfo(ref LASTINPUTINFO i);
	public static string Idle() {
		var i = new LASTINPUTINFO();
		i.cbSize = (uint)Marshal.SizeOf(typeof(LASTINPUTINFO));
		if (!GetLastInputInfo(ref i)) throw new Exception("Windows does not tell the last input");
		return unchecked((uint)Environment.TickCount - i.dwTime).ToString();
	}

	[DllImport("user32.dll", SetLastError = true)] static extern IntPtr OpenInputDesktop(uint flags, bool inherit, uint access);
	[DllImport("user32.dll")] static extern bool CloseDesktop(IntPtr d);
	// The lock screen and an administrator's question have a desktop of their
	// own, which no program of the user's may open.
	public static string Locked() {
		IntPtr d = OpenInputDesktop(0, false, 0x0001);
		if (d == IntPtr.Zero) return Marshal.GetLastWin32Error() == 5 ? "1" : "0";
		CloseDesktop(d);
		return "0";
	}

	public static string Front() { return GetForegroundWindow().ToInt64().ToString(); }

	public static void Click(int x, int y, bool right, bool dbl) {
		SetCursorPos(x, y);
		if (GetSystemMetrics(23) != 0) right = !right; // the buttons are swapped: what is sent is the mouse's own
		uint down = right ? 0x0008u : 0x0002u, up = right ? 0x0010u : 0x0004u;
		var l = new List<INPUT>();
		for (int k = 0; k < (dbl ? 2 : 1); k++) { l.Add(MouseIn(down, 0)); l.Add(MouseIn(up, 0)); }
		Send(l);
	}

	public static void Scroll(int x, int y, int n) {
		SetCursorPos(x, y);
		var l = new List<INPUT>();
		l.Add(MouseIn(0x0800, unchecked((uint)(-120 * n))));
		Send(l);
	}

	public static void Type(string text) {
		var l = new List<INPUT>();
		foreach (char c in text) {
			if (c == '\r') continue;
			if (c == '\n') { l.Add(KeyIn(0x0D, 0, 0)); l.Add(KeyIn(0x0D, 0, 2)); continue; }
			l.Add(KeyIn(0, c, 4)); l.Add(KeyIn(0, c, 6));
		}
		Send(l);
	}

	public static void Press(string mods, int vk, bool ext) {
		var l = new List<INPUT>();
		var ms = new List<ushort>();
		foreach (var m in mods.Split(new[] { ',' }, StringSplitOptions.RemoveEmptyEntries))
			ms.Add(m == "shift" ? (ushort)0x10 : m == "alt" ? (ushort)0x12 : (ushort)0x11);
		foreach (var v in ms) l.Add(KeyIn(v, 0, 0));
		uint f = ext ? 1u : 0u;
		l.Add(KeyIn((ushort)vk, 0, f)); l.Add(KeyIn((ushort)vk, 0, f | 2));
		for (int k = ms.Count - 1; k >= 0; k--) l.Add(KeyIn(ms[k], 0, 2));
		Send(l);
	}
}
`

// psLoop is the PowerShell process's script: it compiles the helper, says
// READY, then runs each line it reads (a base64 statement) and answers
// OK <base64> or ERR <base64>: nothing typed by a model is ever parsed
// as PowerShell, only the base64 of it.
const psLoop = `$ErrorActionPreference = 'Stop'
Add-Type -ReferencedAssemblies System.Drawing -TypeDefinition @'
` + helperCS + `
'@
[Console]::Out.WriteLine('READY')
while ($true) {
	$l = [Console]::In.ReadLine()
	if ($l -eq $null) { break }
	try {
		$c = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($l))
		$r = '' + (Invoke-Expression $c) # a command that says nothing gives no string
		[Console]::Out.WriteLine('OK ' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($r)))
	} catch {
		$e = $_.Exception
		if ($e.InnerException) { $e = $e.InnerException }
		[Console]::Out.WriteLine('ERR ' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($e.Message)))
	}
}
`

// encodedCommand is a script as -EncodedCommand takes it: UTF-16LE, base64.
func encodedCommand(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// psBoot reads psLoop from its first line and runs it: a command line holds
// 32,767 characters, and the script is nearly that long encoded.
const psBoot = `Invoke-Expression ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadLine())))`

// psWait is how long the helper has to answer.
var psWait = 30 * time.Second

// ps is Windows' desktop: a PowerShell process with the helper. One that
// ended, or did not answer, is replaced at the next call.
type ps struct {
	bin    string
	mu     sync.Mutex // held during a call
	h      *psHelper  // nil: none runs
	closed bool
}

// psHelper is one PowerShell process.
type psHelper struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	cancel context.CancelFunc
	busy   chan psAnswer // the answer to come of a call nobody waits for any more
}

type psAnswer struct {
	s     string
	err   error
	ended bool // no answer: the process is gone or out of step
}

func startPS(ctx context.Context, bin string) (*ps, error) {
	h, err := startHelper(ctx, bin)
	if err != nil {
		return nil, err
	}
	return &ps{bin: bin, h: h}, nil
}

func startHelper(ctx context.Context, bin string) (*psHelper, error) {
	pctx, cancel := context.WithCancel(context.Background())
	c := exec.CommandContext(pctx, bin, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodedCommand(psBoot))
	in, err := c.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := c.Start(); err != nil {
		cancel()
		return nil, err
	}
	h := &psHelper{cmd: c, in: in, out: bufio.NewReaderSize(out, 1<<20), cancel: cancel}
	ready := make(chan error, 1)
	go func() {
		// A write that fails is told by the read: the process has ended.
		_, _ = io.WriteString(in, base64.StdEncoding.EncodeToString([]byte(psLoop))+"\n")
		for {
			l, err := h.out.ReadString('\n')
			if err != nil {
				ready <- errors.New("Windows PowerShell ended before it was ready")
				return
			}
			if strings.TrimSpace(l) == "READY" {
				ready <- nil
				return
			}
		}
	}()
	select {
	case err = <-ready:
	case <-time.After(60 * time.Second):
		err = errors.New("Windows PowerShell did not start in time")
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		h.end()
		return nil, err
	}
	return h, nil
}

func (h *psHelper) end() {
	_ = h.in.Close()
	h.cancel()
	_ = h.cmd.Wait()
}

// answer reads the answer to one statement.
func (h *psHelper) answer() psAnswer {
	for {
		l, err := h.out.ReadString('\n')
		if err != nil {
			return psAnswer{err: errors.New("Windows PowerShell ended"), ended: true}
		}
		kind, data, _ := strings.Cut(strings.TrimSpace(l), " ")
		if kind != "OK" && kind != "ERR" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(data)
		switch {
		case err != nil:
			return psAnswer{err: err, ended: true}
		case kind == "ERR":
			return psAnswer{err: errors.New(string(b))}
		}
		return psAnswer{s: string(b)}
	}
}

// stop ends the helper; the next call starts another.
func (p *ps) stop() {
	if p.h != nil {
		p.h.end()
		p.h = nil
	}
}

// ready has a helper with nothing left to answer.
func (p *ps) ready(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.closed {
		return errors.New("the desktop was closed")
	}
	if p.h != nil && p.h.busy != nil {
		select {
		case a := <-p.h.busy:
			p.h.busy = nil
			if a.ended {
				p.stop()
			}
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(psWait):
			p.stop()
		}
	}
	if p.h == nil {
		h, err := startHelper(ctx, p.bin)
		if err != nil {
			return err
		}
		p.h = h
	}
	return nil
}

// call runs a PowerShell statement in the helper's process. A call that is
// cancelled (the user's Esc) leaves its answer for the next one to skip.
func (p *ps) call(ctx context.Context, stmt string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	line := base64.StdEncoding.EncodeToString([]byte(stmt)) + "\n"
	for again := true; ; again = false {
		if err := p.ready(ctx); err != nil {
			return "", err
		}
		_, err := io.WriteString(p.h.in, line)
		if err == nil {
			break
		}
		p.stop() // it had ended before it read the statement
		if !again {
			return "", err
		}
	}
	h, ch := p.h, make(chan psAnswer, 1)
	go func() { ch <- h.answer() }()
	select {
	case a := <-ch:
		if a.ended {
			p.stop()
		}
		return a.s, a.err
	case <-ctx.Done():
		h.busy = ch
		return "", ctx.Err()
	case <-time.After(psWait):
		p.stop()
		return "", errors.New("Windows PowerShell did not answer")
	}
}

var idRe = regexp.MustCompile(`^[0-9]{1,20}$`)

func checkID(id string) error {
	if !idRe.MatchString(id) {
		return fmt.Errorf("bad window id %q", id)
	}
	return nil
}

// psString is a PowerShell expression of s that cannot be anything else:
// its UTF-8 in base64.
func psString(s string) string {
	return "[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + base64.StdEncoding.EncodeToString([]byte(s)) + "'))"
}

func psBool(b bool) string {
	if b {
		return "$true"
	}
	return "$false"
}

// parseWindows reads the helper's window list.
func parseWindows(s string) []Window {
	var out []Window
	for _, l := range strings.Split(s, "\n") {
		f := strings.SplitN(strings.TrimRight(l, "\r"), "\t", 8)
		if len(f) < 8 {
			continue
		}
		n := make([]int, 4)
		ok := true
		for i := range n {
			v, err := strconv.Atoi(f[2+i])
			n[i], ok = v, ok && err == nil
		}
		if !ok {
			continue
		}
		out = append(out, Window{ID: f[0], App: clean(f[1]), X: n[0], Y: n[1], W: n[2], H: n[3], Away: f[6] == "1", Title: clean(f[7])})
	}
	return out
}

func (p *ps) Windows(ctx context.Context) ([]Window, error) {
	s, err := p.call(ctx, "[ImuxDesk]::Windows()")
	if err != nil {
		return nil, err
	}
	return parseWindows(s), nil
}

func (p *ps) Shot(ctx context.Context, id string) (Shot, error) {
	if err := checkID(id); err != nil {
		return Shot{}, err
	}
	s, err := p.call(ctx, fmt.Sprintf("[ImuxDesk]::Shot('%s', %d)", id, MaxWidth))
	if err != nil {
		return Shot{}, err
	}
	return parseShot(s, id)
}

// parseShot reads the helper's picture.
func parseShot(s, id string) (Shot, error) {
	f := strings.SplitN(strings.TrimSpace(s), "\t", 5)
	if len(f) != 5 {
		return Shot{}, errors.New("no picture of the window")
	}
	var n [4]int
	var err error
	for i := range n {
		if n[i], err = strconv.Atoi(f[i]); err != nil {
			return Shot{}, err
		}
	}
	b, err := base64.StdEncoding.DecodeString(f[4])
	if err != nil {
		return Shot{}, err
	}
	return shotOf(b, Window{ID: id, X: n[0], Y: n[1], W: n[2], H: n[3]})
}

func (p *ps) Stack(ctx context.Context) ([]Window, Window, error) {
	s, err := p.call(ctx, "[ImuxDesk]::Stack()")
	if err != nil {
		return nil, Window{}, err
	}
	return parseStack(s)
}

// parseStack reads the helper's stack: the screen's line, then the windows.
func parseStack(s string) ([]Window, Window, error) {
	ws := parseWindows(s)
	if len(ws) == 0 || ws[0].App != "screen" || ws[0].ID != "0" {
		return nil, Window{}, errors.New("Windows tells of no screen")
	}
	scr := Window{ID: "screen", X: ws[0].X, Y: ws[0].Y, W: ws[0].W, H: ws[0].H}
	ws = ws[1:]
	for i := range ws {
		ws[i].Over, ws[i].Away = ws[i].Away, false
	}
	return ws, scr, nil
}

func (p *ps) ShotScreen(ctx context.Context, w Window) (Shot, error) {
	s, err := p.call(ctx, fmt.Sprintf("[ImuxDesk]::ShotScreen(%d, %d, %d, %d, %d)", w.X, w.Y, w.W, w.H, MaxScreen))
	if err != nil {
		return Shot{}, err
	}
	return parseShot(s, w.ID)
}

func (p *ps) Apps(ctx context.Context) ([]App, error) {
	s, err := p.call(ctx, "(Get-StartApps | ForEach-Object { $_.Name + [char]9 + $_.AppID }) -join [char]10")
	if err != nil {
		return nil, err
	}
	var out []App
	for _, l := range strings.Split(s, "\n") {
		if name, id, ok := strings.Cut(strings.TrimRight(l, "\r"), "\t"); ok && id != "" {
			out = append(out, App{ID: id, Name: clean(name)})
		}
	}
	return out, nil
}

func (p *ps) Launch(ctx context.Context, a App) error {
	if a.ID == "" || strings.Contains(a.ID, `"`) {
		return errors.New("not a program of the Start menu")
	}
	_, err := p.call(ctx, "Start-Process explorer.exe -ArgumentList ("+psString(`"shell:AppsFolder\`+a.ID+`"`)+")")
	return err
}

func (p *ps) Focus(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	_, err := p.call(ctx, "[ImuxDesk]::Focus('"+id+"')")
	return err
}

func (p *ps) Front(ctx context.Context) (string, error) {
	s, err := p.call(ctx, "[ImuxDesk]::Front()")
	return strings.TrimSpace(s), err
}

func (p *ps) Click(ctx context.Context, x, y int, right, double bool) error {
	_, err := p.call(ctx, fmt.Sprintf("[ImuxDesk]::Click(%d, %d, %s, %s)", x, y, psBool(right), psBool(double)))
	return err
}

func (p *ps) Type(ctx context.Context, text string) error {
	_, err := p.call(ctx, "[ImuxDesk]::Type("+psString(text)+")")
	return err
}

func (p *ps) Key(ctx context.Context, c Combo) error {
	if err := c.check(); err != nil {
		return err
	}
	vk, ext, err := virtualKey(c.Key)
	if err != nil {
		return err
	}
	_, err = p.call(ctx, fmt.Sprintf("[ImuxDesk]::Press('%s', %d, %s)", strings.Join(c.Mods, ","), vk, psBool(ext)))
	return err
}

func (p *ps) Scroll(ctx context.Context, x, y, n int) error {
	_, err := p.call(ctx, fmt.Sprintf("[ImuxDesk]::Scroll(%d, %d, %d)", x, y, n))
	return err
}

func (p *ps) Idle(ctx context.Context) (time.Duration, error) {
	s, err := p.call(ctx, "[ImuxDesk]::Idle()")
	if err != nil {
		return 0, err
	}
	return idleOf(s, time.Millisecond)
}

func (p *ps) Locked(ctx context.Context) (bool, error) {
	s, err := p.call(ctx, "[ImuxDesk]::Locked()")
	return strings.TrimSpace(s) == "1", err
}

func (p *ps) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	p.stop()
	return nil
}

// virtualKey is Windows' virtual-key code of a key, and whether it is an
// extended one.
func virtualKey(k string) (int, bool, error) {
	switch k {
	case "enter":
		return 0x0D, false, nil
	case "tab":
		return 0x09, false, nil
	case "escape":
		return 0x1B, false, nil
	case "backspace":
		return 0x08, false, nil
	case "space":
		return 0x20, false, nil
	case "delete":
		return 0x2E, true, nil
	case "pageup":
		return 0x21, true, nil
	case "pagedown":
		return 0x22, true, nil
	case "end":
		return 0x23, true, nil
	case "home":
		return 0x24, true, nil
	case "left":
		return 0x25, true, nil
	case "up":
		return 0x26, true, nil
	case "right":
		return 0x27, true, nil
	case "down":
		return 0x28, true, nil
	}
	if len(k) == 1 && k[0] >= 'a' && k[0] <= 'z' {
		return int(k[0]-'a') + 0x41, false, nil
	}
	if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
		return int(k[0]-'0') + 0x30, false, nil
	}
	if strings.HasPrefix(k, "f") {
		if n, err := strconv.Atoi(k[1:]); err == nil && n >= 1 && n <= 12 {
			return 0x6F + n, false, nil
		}
	}
	return 0, false, fmt.Errorf("no key %q", k)
}
