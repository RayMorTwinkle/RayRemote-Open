# Standalone edition verification

The November 2026 acceptance run used a fresh standalone repository on macOS/arm64. The comparative benchmark on the project tour belongs to the private native implementation. These public checks test functionality.

| Boundary | Evidence |
|---|---|
| First launch and browser session | Two independent ego-browser pages opened the invitations printed by the Go binary. A viewer requested access, the host approved and the viewer rendered H.264. A viewer click placed a pin and a submitted note appeared in the host’s whiteboard model. |
| Reapproval | Ending the first session closed the viewer surface. Requesting again produced the waiting-for-approval state. The terminal stayed hidden pending fresh consent. |
| Pseudoterminal | After host approval, the viewer received the generated marker `rr-ui-731` in xterm over WebRTC. The marker was absent from the literal printf command. A separate local WebSocket integration test also verified the approved POSIX PTY. |
| Liveness | A WebSocket fixture deliberately withheld pong while a viewer sent a request. The pending handshake still reached the host. An outstanding ping runs independently of signaling writes. |
| Bound native transport | A fixture helper sent a frame and stamp through the regular native adapter. An obsolete stamp was rejected. A matching stamp reached the helper, and ending the session reaped it. |
| macOS native adapter | Apple Swift 6.1.2 compiled the optional helper. Attempting to enumerate a dedicated test window returned ScreenCaptureKit error -3801. The test runner lacked Screen Recording permission. No native snapshot, AXPress or focus change was observed. |
| Windows native adapter | Microsoft .NET SDK 10.0.404 cross-published the Release win-x64 helper. The Go program also cross-compiled with ConPTY. A Windows desktop was unavailable for a native runtime test. |
| Browser capture and network | Browser-picker capture requires a host gesture and local screen permission. The unattended acceptance run used the first-party canvas. Inter-device LAN, NAT, browser-chosen windows, and other browser engines were outside this run. |

[Credential-free browser observations](qa/browser.json) · [Public Go test output](qa/go-test.log) · [Public protocol](protocol.md)

## Repeat the core checks

```sh
go test -race -v ./...
go vet ./...
GOOS=windows GOARCH=amd64 go build -o /tmp/rayremote-open.exe .
```

For the two-browser check, launch `go run . -terminal`. Use the invitations on the host computer, follow the README quickstart, then end and request another session. Grant the shell explicitly in the second session. Open the terminal and print a marker. To test native control, bind a disposable window displaying one ordinary button, inspect a frozen image, press its button and observe its state on the host. Change that window while the image is frozen and confirm that the click is rejected. On Windows, use an app known to paint its client area for PrintWindow.
