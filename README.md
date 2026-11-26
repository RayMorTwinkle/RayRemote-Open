# RayRemote Open

Share one window with a browser guest. The host chooses the window and approves each session. Guests can place pins and notes on a shared whiteboard, operate supported controls in an explicitly bound native window, or use a separately approved terminal. A small Go process supplies local authentication and signaling.

[Product tour and interactive diagrams](docs/index.html) · [Narrated MP4](docs/media/promo.mp4) · [Evaluation and scope](docs/evals/results.md) · [Wire protocol](docs/protocol.md)

## Three-minute local session

Install Go 1.23 or later and use two current desktop browsers or tabs with WebRTC and canvas capture support. The first build downloads pinned Go modules.

```sh
go run .
```

1. Open the printed **Host** link on the computer sharing the window. Open the **Viewer** link in another tab.
2. On the viewer, choose **Request a session**. On the host, leave **Interactive whiteboard** selected and choose **Approve viewer**.
3. Click the shared picture and send a note. The host canvas updates. **End session** closes the peer connection. A new visitor needs approval again.

The invitations appear only in the launch terminal. Each has a different randomly generated key. Keep the host link on the host. After a reload, reopen the printed invitation. Restarting the service rotates both keys. No account, installer, public signaling service or front-end build is required.

## Choose a surface

| Surface | Host approval and result |
|---|---|
| Interactive whiteboard | Both parties see the same board. Viewer clicks add pins and text becomes a note. Input stays in the host-owned canvas. |
| App window | Choose **Choose an app window** and use the browser’s sharing picker. The viewer receives video. A tab or full-display selection is rejected. |
| Native controls, optional | The host binds a specific window at launch, then selects the named window in the approval menu. The viewer chooses **Inspect native controls**, then clicks a supported control in the frozen image. The helper rejects a changed snapshot. |
| Terminal, optional | Launch with `go run . -terminal`, then explicitly grant the shell in that session’s host approval form. The guest operates a real local PTY on Linux/macOS or ConPTY on Windows. The shell runs with the launching user’s permissions. |
| Another computer | Bind a concrete reachable IP or hostname using `-listen` and supply a matching trusted TLS certificate and key with `-cert` and `-key`. Share the viewer link generated for that origin. Peers need a direct ICE route. |

### Native controls on macOS

macOS 14 or later, Apple command-line developer tools, Screen Recording permission and Accessibility permission are required. Build the helper at a stable path and select one window from its local list.

```sh
mkdir -p bin
swiftc -O native/macos/main.swift -o bin/ray-window
./bin/ray-window list
# Substitute a window ID from the list.
go run . -window-helper ./bin/ray-window -window-id WINDOW_ID
```

Capture uses ScreenCaptureKit’s window-specific filter. The helper matches the Accessibility window by process, title and geometry. AXPress applies to an unambiguous, enabled button, checkbox or radio button inside that window. A changed title, replaced process, ambiguous match or missing permission can reject the action. The helper never requests global focus. The application handling a button can bring up another window.

### Native controls on Windows

The .NET desktop helper binds one visible, titled window, captures its client area with PrintWindow, and calls UI Automation patterns on supported descendants. GPU-composited apps can return an empty capture. The adapter requires an interactive desktop and the documented .NET runtime. Build instructions and the on-device acceptance procedure are in the [Windows adapter guide](native/windows/README.md).

## Architecture

```mermaid
flowchart LR
    H[Host browser] <-->|Authenticated WebSocket| S[Local Go service]
    V[Viewer browser] <-->|Invitation and session approval| S
    H -->|WebRTC video| V
    V <-->|WebRTC controls and terminal bytes| H
    S <-->|Optional PTY or ConPTY| T[Host shell]
    S <-->|Explicit native window binding| W[OS window helper]
```

Hosts and viewers authenticate separately. The room accepts one of each. The server checks the session ID on control messages, and the browser ignores callbacks from replaced peer sessions. Static assets, including the terminal emulator, load from the local service. Native frames travel from the helper to the host browser. Each requested frozen native image also passes through the local service. The browser encodes the continuous video stream and prefers H.264 where supported. The viewer shows its negotiated codec and decoded-frame count.

## Evidence

The paired benchmark below measures the production viewer’s window-picker implementation. The open whiteboard uses a different rendering path.

| Operation on the same 512-window synthetic fixture | Before | After |
|---|---:|---:|
| Window metadata ID reads during preview delivery | 131,328 | 512 |

The public Go tests exercise role isolation, approval, signaling, generation changes, disconnect and a real Unix PTY. Public-edition acceptance and native permission limits are documented in the [verification notes](docs/verification.md). Workload, inputs and scope for the comparative result are detailed in the [evaluation](docs/evals/results.md).

## Development and roadmap

```sh
go test -race ./...
go vet ./...
go build -o bin/rayremote-open .
```

Current priorities are a real Windows desktop acceptance run, a permission-granted macOS native run and testing across distinct LAN peers. The native adapter deliberately covers accessible semantic controls. Games, arbitrary native keystrokes, global pointer control and auto-start agents are outside this edition’s current surface.

## License

The new Open implementation is available under the [MIT License](LICENSE). The vendored browser terminal comes from the published `@xterm/xterm@5.5.0` package and includes its [upstream license](web/vendor/LICENSE-xterm.txt). Go module versions and checksums are pinned in `go.mod` and `go.sum`.
