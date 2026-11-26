# Windows window helper

This optional adapter targets an interactive Windows desktop. Build from the repository root with a .NET 10 SDK and run it with the matching Windows Desktop Runtime.

```powershell
dotnet publish native/windows/RayRemoteWindow.csproj -c Release -r win-x64 --self-contained false
$helper = Resolve-Path native/windows/bin/Release/net10.0-windows/win-x64/publish/RayRemoteWindow.exe
& $helper list
& $helper describe YOUR_NUMERIC_WINDOW_ID
```

Pass the path to this executable to the host's native-window option. Keep the published DLLs and runtime configuration beside the executable. The host selects a visible window and verifies its description before approving a session. A changed title, minimized window, process exit, or loss of the approved identity ends sharing.

## Capture and actions

PrintWindow asks the selected window to paint its client area. The helper converts that bitmap to JPEG for the local host process. The process that owns the window determines what it can paint. GPU surfaces may appear blank even when Windows reports success. Protected surfaces, certain games, and windows exposed only through another process are poor candidates. This adapter never falls back to the desktop framebuffer. [PrintWindow API](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-printwindow)

Each frame carries a lowercase SHA-256 `stamp` over its exact JPEG bytes. The viewer inspects a frozen frame and supplies that stamp with normalized `x` and `y` coordinates. Before an action the helper takes another capture of the approved window. A different stamp declines the action and asks for a fresh inspection. Animation can cause this rejection even when the button still looks stationary.

A matching frame maps the client dimensions to physical screen coordinates and the helper searches the approved window’s UI Automation tree. An enabled button exposing Invoke or a check box exposing Toggle can act. Ambiguous, disabled, offscreen and cross-process controls decline the action. The provider itself controls what happens when a button is activated, including opening dialogs or moving focus. Keyboard injection, dragging and text editing are outside this adapter’s scope. [UI Automation element scope](https://learn.microsoft.com/en-us/dotnet/framework/ui-automation/obtaining-ui-automation-elements)

## Native acceptance check

On a Windows machine, use a disposable non-elevated app with a standard button. Share its window from the local host screen, confirm a frame, inspect a frame, and activate the button from the viewer while another app is in front. Check the button action and foreground independently. Change the visible content after inspecting a frame and confirm a stale click is declined. Try an empty point, minimize or close the approved window, and disconnect the viewer. Confirm that the helper ends and subsequent actions are ignored. Windows desktop execution is required to establish runtime compatibility with a particular app.
