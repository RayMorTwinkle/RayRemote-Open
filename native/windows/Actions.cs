using System;
using System.Collections.Generic;
using System.Drawing;
using System.Windows.Automation;

internal static class Actions
{
    // Only search below the locally chosen top-level window. Controls from
    // other processes, popups and overlapping actionable siblings fail closed.
    public static void Activate(BoundWindow window, Size shown, double x, double y)
    {
        if (!double.IsFinite(x) || !double.IsFinite(y) || x < 0 || x > 1 || y < 0 || y > 1)
            throw new ArgumentException("Coordinates must be within the displayed frame.");
        window.Check();
        var bounds = window.Bounds();
        if (shown != bounds.Size)
            throw new InvalidOperationException("Wait for a frame at the current window size.");
        var point = new System.Windows.Point(bounds.X + Math.Min(bounds.Width - 1, (int)(x * bounds.Width)),
                                            bounds.Y + Math.Min(bounds.Height - 1, (int)(y * bounds.Height)));
        var tree = TreeWalker.ControlViewWalker;
        var root = AutomationElement.FromHandle(window.Handle);
        var stack = new Stack<AutomationElement>();
        stack.Push(root);
        AutomationElement? match = null;
        object? action = null;
        int visited = 0;
        while (stack.Count > 0) {
            var node = stack.Pop();
            for (var child = tree.GetFirstChild(node); child != null; child = tree.GetNextSibling(child)) {
                if (++visited > 1024) throw new InvalidOperationException("The selected accessibility tree is too complex.");
                var props = child.Current;
                if (props.ProcessId != window.Pid || props.IsOffscreen || props.ControlType == ControlType.Window ||
                    (props.NativeWindowHandle != 0 && BoundWindow.GetAncestor(props.NativeWindowHandle, 2) != window.Handle))
                    continue;
                var box = props.BoundingRectangle;
                if (!box.IsEmpty && !box.Contains(point)) continue;
                if (!box.IsEmpty && props.IsEnabled) {
                    AutomationPattern? pattern = props.ControlType == ControlType.Button ? InvokePattern.Pattern
                        : props.ControlType == ControlType.CheckBox ? TogglePattern.Pattern : null;
                    if (pattern != null && child.TryGetCurrentPattern(pattern, out var candidate)) {
                        if (match != null) throw new InvalidOperationException("Overlapping controls; action declined.");
                        match = child;
                        action = candidate;
                    }
                }
                stack.Push(child);
            }
        }
        if (match == null) throw new InvalidOperationException("No supported button or check box at this point.");
        // Providers can change their trees between the search and the call.
        window.Check();
        var current = match.Current;
        if (window.Bounds() != bounds || current.ProcessId != window.Pid || !current.IsEnabled ||
            current.IsOffscreen || !current.BoundingRectangle.Contains(point))
            throw new InvalidOperationException("The control moved or became unavailable.");
        var parent = tree.GetParent(match);
        for (int depth = 0; depth < 64 && parent != null; depth++, parent = tree.GetParent(parent)) {
            if (Automation.Compare(parent, root)) {
                if (action is InvokePattern invoke) invoke.Invoke();
                else if (action is TogglePattern toggle) toggle.Toggle();
                return;
            }
            if (parent.Current.ProcessId != window.Pid || parent.Current.ControlType == ControlType.Window) break;
        }
        throw new InvalidOperationException("The control left the selected window.");
    }
}
