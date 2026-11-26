using System;
using System.Drawing;
using System.Globalization;
using System.Text;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;

internal static class Program
{
    private static readonly object frameLock = new();
    private static (byte[] Jpeg, Size Size, string Stamp) Snapshot(BoundWindow window)
    {
        // PrintWindow asks the target process to paint; only request one
        // paint at a time, including the recheck made for a pending click.
        lock (frameLock) return window.Capture();
    }

    private static void Emit(object value) => Console.WriteLine(JsonSerializer.Serialize(value));

    private static async Task CaptureLoop(BoundWindow window, CancellationToken cancel)
    {
        while (!cancel.IsCancellationRequested) {
            var frame = Snapshot(window);
            Emit(new { type = "frame", stamp = frame.Stamp, data = Convert.ToBase64String(frame.Jpeg) });
            await Task.Delay(250, cancel);
        }
    }

    private static void ReadActions(BoundWindow window)
    {
        string? line;
        while ((line = Console.ReadLine()) != null) {
            window.Check();
            try {
                using var doc = JsonDocument.Parse(line);
                var msg = doc.RootElement;
                string? stamp = msg.GetProperty("stamp").GetString();
                if (stamp == null || stamp.Length != 64) {
                    Emit(new { type = "feedback", data = "Inspect a frame before activating a control." });
                    continue;
                }
                var current = Snapshot(window);
                if (!string.Equals(stamp, current.Stamp, StringComparison.Ordinal)) {
                    Emit(new { type = "feedback", data = "The window changed. Inspect a fresh frame and try again." });
                    continue;
                }
                Actions.Activate(window, current.Size, msg.GetProperty("x").GetDouble(), msg.GetProperty("y").GetDouble());
            } catch (Exception ex) {
                // Provider exceptions may contain app text; expose a small fixed diagnostic.
                if (ex is InvalidOperationException && ex.GetType() == typeof(InvalidOperationException))
                    Emit(new { type = "feedback", data = "No available, unambiguous button or check box at this point." });
                else
                    Emit(new { type = "feedback", data = "The selected window could not perform this action." });
            }
        }
    }

    private static async Task Share(BoundWindow window)
    {
        string? consent = Console.ReadLine();
        if (consent == null) throw new InvalidOperationException("Missing host approval.");
        using var doc = JsonDocument.Parse(consent);
        if (doc.RootElement.GetProperty("identity").GetString() != window.Identity)
            throw new InvalidOperationException("Window identity no longer matches the host approval.");
        window.Check();
        using var cancel = new CancellationTokenSource();
        var capture = Task.Run(() => CaptureLoop(window, cancel.Token));
        var actions = Task.Run(() => ReadActions(window));
        var first = await Task.WhenAny(capture, actions);
        cancel.Cancel();
        await first;
    }

    public static async Task<int> Main(string[] args)
    {
        try {
            Console.OutputEncoding = new UTF8Encoding(false);
            Console.InputEncoding = new UTF8Encoding(false);
            // UI Automation gives physical screen coordinates.
            if (!BoundWindow.UsePhysicalCoordinates())
                throw new InvalidOperationException("Cannot establish per-monitor DPI awareness.");
            if (args.Length == 1 && args[0] == "list") {
                foreach (var w in BoundWindow.List()) Console.WriteLine($"{w.Id}\t{w.Label}");
                return 0;
            }
            if (args.Length != 2 || (args[0] != "describe" && args[0] != "share") ||
                !long.TryParse(args[1], NumberStyles.None, CultureInfo.InvariantCulture, out var id))
                throw new ArgumentException("Use list, describe ID, or share ID.");
            var window = BoundWindow.Describe((nint)id) ?? throw new InvalidOperationException("Selected window is unavailable.");
            if (args[0] == "describe") Emit(new { label = window.Label, identity = window.Identity });
            else await Share(window);
            return 0;
        } catch (Exception ex) {
            Console.Error.WriteLine(ex.Message);
            return 1;
        }
    }
}
