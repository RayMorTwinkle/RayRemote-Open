# Attended local room protocol

The Go service accepts one host and one viewer over same-origin WebSocket `/signal`. Each runtime capability is random, role-specific and process-lived. The invitation transports it in a URL fragment. The browser removes the fragment and sends the first text frame as `{"role":"host|viewer","key":"<capability>"}`. Invalid invitations close with 1008. An occupied role closes with 1013. The browser can briefly retry an occupied role. Subsequent messages are JSON objects with a type.

| Direction | Message | Effect |
|---|---|---|
| Service → peer | `ready` | Authenticated. Only the host receives terminal availability and the optional native label. |
| Viewer → service | `request` | Queue a request for the host. |
| Service → both | `pending {id,local?}` | Allocate a new generation. Local marks a pair of loopback signaling connections. |
| Host → service | `approve {id,mode,terminal?}` | Requires a pending generation. Mode is workspace, window or native. The host may grant the CLI-enabled PTY. |
| Service → both | `approved {id,mode,terminal?}` | Start negotiation. Terminal reflects the actual shell-start result. |
| Host / viewer | `offer / answer {id,sdp}` | Only the host sends an offer; only the viewer sends an answer. SDP includes gathered candidates. |
| Either peer | `end {id}` | Revoke access, close the native helper and the approved shell. |
| Service → both | `ended {id}` | Discard the generation, video, DataChannel, remote state and grants. |

Media and normal viewer actions use browser WebRTC. The host creates an ordered DataChannel named `control`. Whiteboard messages contain a normalized `pin {x,y}` or bounded `note {text}`. Terminal input and output use base64 byte chunks. The host forwards input to the local service on its authenticated socket, and forwards shell output to the viewer over the DataChannel. A full input queue ends the session. The service rejects viewer shell commands on its signaling socket.

For native mode, the host-selected executable supports `list`, `describe ID` and `share ID`. Describe returns a display label and an opaque binding. Share revalidates that binding from the initial stdin JSON line. Helper stdout emits newline-delimited JPEG frames with base64 data and a lower-case SHA-256 snapshot stamp. The host renders bounded previews on a canvas encoded by WebRTC. A viewer’s explicit `snapshot {id}` request returns a frozen image and its stamp on the authenticated socket. A click on that image carries normalized coordinates and the stamp to the host over the DataChannel. The service and helper both compare stamps before a semantic action. Unsupported elements and changed captures get a visible feedback message. A closed or changed target terminates native sharing. The helper receives no shell commands.

ICE uses direct candidates. When both authenticated peers connect to loopback and the browser supplies mDNS-only host candidates, the local service supplies loopback and active broadcast-interface IPv4 addresses for the peers to check on those same ports. This keeps the connection independent of local multicast name resolution. ICE still verifies credentials. Other pairs retain browser-provided candidates. There is no public relay, candidate directory, production account database or third-party signaling dependency.
