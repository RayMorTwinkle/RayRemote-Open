using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Imaging;
using System.Globalization;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;

internal sealed record BoundWindow(nint Handle, int Pid, string Identity, string Label)
{
    private const uint Root = 2;
    private const uint ClientOnly = 1;
    private delegate bool WindowCallback(nint hwnd, nint state);

    [StructLayout(LayoutKind.Sequential)]
    private struct Rect { public int Left, Top, Right, Bottom; }
    [StructLayout(LayoutKind.Sequential)]
    private struct Point { public int X, Y; }

    [DllImport("user32")] private static extern bool EnumWindows(WindowCallback cb, nint state);
    [DllImport("user32")] private static extern bool IsWindowVisible(nint h);
    [DllImport("user32")] internal static extern bool IsIconic(nint h);
    [DllImport("user32")] private static extern nint GetShellWindow();
    [DllImport("user32")] private static extern nint GetDesktopWindow();
    [DllImport("user32")] internal static extern nint GetAncestor(nint h, uint flags);
    [DllImport("user32")] private static extern uint GetWindowThreadProcessId(nint h, out int pid);
    [DllImport("user32", CharSet = CharSet.Unicode)] private static extern int GetWindowText(nint h, StringBuilder title, int count);
    [DllImport("user32", CharSet = CharSet.Unicode)] private static extern int GetClassName(nint h, StringBuilder name, int count);
    [DllImport("user32")] private static extern bool GetClientRect(nint h, out Rect rect);
    [DllImport("user32")] private static extern bool ClientToScreen(nint h, ref Point origin);
    [DllImport("user32")] private static extern bool PrintWindow(nint h, nint target, uint flags);
    [DllImport("user32")] private static extern bool SetProcessDpiAwarenessContext(nint context);
    [DllImport("user32")] private static extern nint GetThreadDpiAwarenessContext();
    [DllImport("user32")] private static extern bool AreDpiAwarenessContextsEqual(nint first, nint second);

    public static bool UsePhysicalCoordinates() =>
        SetProcessDpiAwarenessContext(-4) || AreDpiAwarenessContextsEqual(GetThreadDpiAwarenessContext(), -4);
    [DllImport("dwmapi")] private static extern int DwmGetWindowAttribute(nint h, uint attr, out int value, int size);

    public string Id => Handle.ToInt64().ToString(CultureInfo.InvariantCulture);

    public static IEnumerable<BoundWindow> List()
    {
        var choices = new List<BoundWindow>();
        EnumWindows((h, _) => {
            var window = Describe(h);
            if (window != null) choices.Add(window);
            return true;
        }, 0);
        return choices;
    }

    public static BoundWindow? Describe(nint h)
    {
        if (h == 0 || GetAncestor(h, Root) != h || h == GetShellWindow() ||
            h == GetDesktopWindow() || !IsWindowVisible(h) || IsIconic(h))
            return null;
        // A cloaked window may belong to a different virtual desktop.
        if (DwmGetWindowAttribute(h, 14, out var cloaked, sizeof(int)) != 0 || cloaked != 0)
            return null;
        var title = new StringBuilder(1024);
        var cls = new StringBuilder(256);
        int titleLength = GetWindowText(h, title, title.Capacity);
        if (titleLength == 0 || titleLength == title.Capacity - 1 ||
            GetClassName(h, cls, cls.Capacity) == 0 || GetWindowThreadProcessId(h, out var pid) == 0)
            return null;
        try {
            using var process = Process.GetProcessById(pid);
            var birth = process.StartTime.ToUniversalTime().Ticks;
            string material = $"{h.ToInt64()}\n{pid}\n{birth}\n{cls}\n{title}";
            string identity = Convert.ToHexString(SHA256.HashData(Encoding.UTF8.GetBytes(material)));
            string label = $"{process.ProcessName} — {title}";
            foreach (var c in label)
                if (char.IsControl(c) || char.GetUnicodeCategory(c) == UnicodeCategory.Format) return null;
            return new BoundWindow(h, pid, identity, label);
        } catch (Exception ex) when (ex is ArgumentException or InvalidOperationException or System.ComponentModel.Win32Exception) {
            // A window can exit between enumeration and reading its process.
            return null;
        }
    }

    public void Check()
    {
        if (Describe(Handle)?.Identity != Identity)
            throw new InvalidOperationException("Selected window closed, changed title, or stopped being visible. Select it again locally.");
    }

    public Rectangle Bounds()
    {
        var origin = new Point();
        if (!GetClientRect(Handle, out var rect) || !ClientToScreen(Handle, ref origin))
            throw new InvalidOperationException("Cannot locate the selected client area.");
        int w = rect.Right - rect.Left, h = rect.Bottom - rect.Top;
        if (w <= 0 || h <= 0 || w > 8192 || h > 8192 || (long)w * h > 16_777_216)
            throw new InvalidOperationException("Client dimensions are outside the supported range.");
        return new Rectangle(origin.X, origin.Y, w, h);
    }

    public (byte[] Jpeg, Size Size, string Stamp) Capture()
    {
        Check();
        var rect = Bounds();
        using var bmp = new Bitmap(rect.Width, rect.Height, PixelFormat.Format24bppRgb);
        using (var graphics = Graphics.FromImage(bmp)) {
            var dc = graphics.GetHdc();
            try {
                if (!PrintWindow(Handle, dc, ClientOnly))
                    throw new InvalidOperationException("This application did not paint its client area.");
            } finally { graphics.ReleaseHdc(dc); }
        }
        Check();
        if (Bounds().Size != rect.Size)
            throw new InvalidOperationException("Window resized during capture. Select it again locally.");
        double scale = Math.Min(1, Math.Min(960d / rect.Width, 540d / rect.Height));
        var smallSize = new Size(Math.Max(1, (int)(rect.Width * scale)), Math.Max(1, (int)(rect.Height * scale)));
        using var small = new Bitmap(bmp, smallSize);
        using var jpeg = new MemoryStream();
        small.Save(jpeg, ImageFormat.Jpeg);
        byte[] bytes = jpeg.ToArray();
        return (bytes, rect.Size, Convert.ToHexStringLower(SHA256.HashData(bytes)));
    }
}
