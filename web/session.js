"use strict";
(() => {
    const $ = id => document.getElementById(id);
    const invite = new URLSearchParams(location.hash.slice(1));
    const role = invite.has("host") ? "host" : "viewer";
    const key = invite.get(role);
    if (!key) return;
    const host = role === "host";
    const board = whiteboard($("board"), $("boardSummary"));
    history.replaceState(null, "", location.pathname);
    $(role).hidden = false;
    $("role").textContent = host ? "Host" : "Viewer";
    $("title").textContent = host ? "Share a window" : "Connect to a host";
    const status = text => { $("status").textContent = text; };
    const error = text => { $("error").textContent = text; };
    let socket, session, retry, closed = false;
    let occupiedRetries = 0;
    function signal(m) {
        if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify(m));
    }
    function channel(s, m) {
        if (session === s && s.dc?.readyState === "open" && s.dc.bufferedAmount < 512 * 1024) {
            s.dc.send(JSON.stringify(m));
            return true;
        }
        return false;
    }
    function clear() {
        const s = session;
        session = null;
        if (s) {
            clearInterval(s.stats);
            clearInterval(s.refresh);
            s.pc?.close();
            s.stream?.getTracks().forEach(t => t.stop());
            s.terminal?.dispose();
        }
        $("video").srcObject = null;
        $("board").width=960; $("board").height=540; board.reset();
        $("actionStatus").textContent="";
        $("snapshot").removeAttribute("src");
        $("snapshot").hidden=true;
        $("inspect").hidden=true;
        $("mediaStatus").textContent = "";
        $("terminal").replaceChildren();
        for (const id of ["boardPanel","screen","noteForm","terminalPanel","end"]) $(id).hidden = true;
        $("allowTerm").checked = false;
        $("consent").disabled = false;
        $("approve").disabled = true;
        $("request").disabled = socket?.readyState !== WebSocket.OPEN;
    }
    function end(s, reason) {
        if (!s || session !== s) return;
        signal({type:"end",id:s.id});
        clear();
        status(reason || "Session ended.");
    }

    function connect() {
        if (closed) return;
        const ws = new WebSocket((location.protocol === "https:" ? "wss://" : "ws://") + location.host + "/signal");
        socket = ws;
        status("Connecting to local signaling…");
        ws.onopen = () => ws.send(JSON.stringify({role,key}));
        ws.onmessage = event => {
            if (socket !== ws) return;
            const m = JSON.parse(event.data);
            receive(m).catch(e => {
                if (m.id && session?.id !== m.id) return;
                error(e.message);
                end(session, "Session stopped.");
            });
        };
        ws.onclose = e => {
            if (socket !== ws) return;
            clear();
            $("request").disabled = true;
            if (e.code === 1008 || closed) {
                status("Connection closed. " + e.reason);
            } else if (e.code === 1013) {
                if (occupiedRetries >= 8) {
                    status("This role is still in use. Close the other tab, then reopen the original invitation link.");
                    return;
                }
                occupiedRetries++;
                status("The previous connection still holds this role. Retrying…");
                retry = setTimeout(connect, 4000);
            } else {
                status("Signaling disconnected. Reconnecting…");
                retry = setTimeout(connect, 1500);
            }
        };
    }
    function openChannel(s, dc) {
        if (dc.label !== "control" || s.dc) { dc.close(); return; }
        s.dc = dc;
        dc.onopen = () => {
            if (session !== s) return;
            status("Connected · " + (s.mode === "workspace" ? "interactive whiteboard" : s.mode === "native" ? "native controls" : "view-only window"));
            if (host) {
                for (const m of s.output) channel(s, m);
                s.output = [];
                if (s.mode==="workspace") board.draw();
            } else if (s.hasTerminal) {
                $("terminalPanel").hidden = false;
                const term = new Terminal({cols:80,rows:24,screenReaderMode:true,convertEol:false,theme:{background:"#111c19"}});
                term.open($("terminal"));
                s.terminal = term;
                term.onData(data => {
                    for (let i=0; i<data.length; i+=4096) {
                        const bytes = new TextEncoder().encode(data.slice(i,i+4096));
                        if (!channel(s, {type:"terminal-input",data:btoa(String.fromCharCode(...bytes))})) {
                            end(s,"Session ended because terminal input backed up.");
                            return;
                        }
                    }
                });
            }
        };
        dc.onclose = () => end(s, "Peer disconnected.");
        dc.onmessage = ({data}) => {
            if (session !== s || typeof data !== "string" || data.length > 24576) return;
            let m;
            try { m = JSON.parse(data); } catch { return; }
            if (!m || typeof m !== "object") return;
            if (host && m.type === "terminal-input" && s.hasTerminal && typeof m.data === "string") {
                signal({type:m.type,id:s.id,data:m.data});
            } else if (host && s.mode==="native" && m.type==="pin" && [m.x,m.y].every(v=>Number.isFinite(v) && v>=0 && v<=1)) {
                signal({type:"native-press",id:s.id,point:{x:m.x,y:m.y,stamp:m.stamp}});
            } else if (!host && m.type==="native-feedback" && typeof m.data==="string") {
                $("actionStatus").textContent=m.data;
            } else if (host && s.mode === "workspace") {
                board.apply(m);
            } else if (!host && s.terminal) {
                if (m.type === "terminal-output" && typeof m.data === "string") {
                    try { s.terminal.write(Uint8Array.from(atob(m.data), c => c.charCodeAt(0))); }
                    catch { end(s, "Invalid terminal data."); }
                }
                if (m.type === "terminal-closed") s.terminal.writeln("\r\n[Shell exited]");
            }
        };
    }

    function preferH264(transceiver) {
        const codecs = RTCRtpSender.getCapabilities?.("video")?.codecs;
        if (codecs && transceiver.setCodecPreferences) {
            const h264 = codecs.filter(c => c.mimeType.toLowerCase() === "video/h264");
            if (h264.length) transceiver.setCodecPreferences([...h264,...codecs.filter(c => !h264.includes(c))]);
        }
    }
    function makePeer(s) {
        const pc = new RTCPeerConnection({iceServers:[]});
        s.pc = pc;
        pc.onconnectionstatechange = () => {
            if (pc.connectionState === "failed") end(s,"Peer connection failed. Request a new session.");
        };
        pc.ondatachannel = e => openChannel(s, e.channel);
        pc.ontrack = e => {
            if (session !== s) return;
            $("screen").hidden = false;
            $("video").srcObject = new MediaStream([e.track]);
            $("video").play().catch(() => {});
            $("noteForm").hidden = s.mode !== "workspace";
            $("inspect").hidden = s.mode !== "native";
            clearInterval(s.stats);
            s.stats = setInterval(async () => {
                const stats = await pc.getStats().catch(() => null);
                if (!stats || session !== s) return;
                for (const v of stats.values()) {
                    if (v.type !== "inbound-rtp" || v.kind !== "video") continue;
                    const codec = stats.get(v.codecId)?.mimeType || "video";
                    $("mediaStatus").textContent = codec + " · " + (v.framesDecoded || 0) + " decoded frames";
                }
            }, 1000);
        };
        return pc;
    }

    // Each signaling envelope contains a complete SDP. Gathering candidates
    // first also avoids an ICE-before-remote-description race.
    async function describe(s, kind) {
        const pc = s.pc;
        const desc = kind === "offer" ? await pc.createOffer() : await pc.createAnswer();
        if (session !== s) return;
        await pc.setLocalDescription(desc);
        await new Promise((resolve, reject) => {
            const finish = () => {
                clearTimeout(timer);
                pc.removeEventListener("icegatheringstatechange", check);
            };
            const check = () => {
                if (pc.iceGatheringState === "complete") {finish();resolve();}
            };
            const timer = setTimeout(() => {finish();reject(new Error("Local ICE gathering timed out."));}, 8000);
            pc.addEventListener("icegatheringstatechange", check);
            check();
        });
        if (session === s) signal({type:kind,id:s.id,sdp:pc.localDescription});
    }
    async function remote(s, desc) {
        if (!s.localRoutes?.length) return s.pc.setRemoteDescription(desc);
        // On one machine a browser can advertise an mDNS name that its own
        // resolver cannot resolve. Check addresses supplied by our local host
        // for exactly these existing candidate ports. Inter-host SDP is intact.
        const lines = desc.sdp.split(/\r?\n/).flatMap(line => {
            const parts = line.split(" ");
            if (!line.startsWith("a=candidate:") || parts[7] !== "host" || !parts[4]?.endsWith(".local")) return [line];
            return s.localRoutes.map((address,index) => {
                const fields = [...parts];
                fields[0] += "r" + index;
                fields[4] = address;
                return fields.join(" ");
            });
        });
        await s.pc.setRemoteDescription({type:desc.type,sdp:lines.join("\r\n")});
    }
    async function receive(m) {
        if (m.type === "ready") {
            occupiedRetries = 0;
            $("termOption").hidden = !m.terminal;
            $("mode").querySelector('[value="native"]')?.remove();
            if (m.label) $("mode").add(new Option("Native controls · "+m.label,"native"));
            $("request").disabled = false;
            status(host ? "Waiting for a viewer to request a session." : "Ready to request host approval.");
            return;
        }
        if (m.type === "pending") {
            clear();
            error("");
            session = {id:m.id,output:[]};
            $("end").hidden = false;
            $("approve").disabled = false;
            $("request").disabled = true;
            status(host ? "A viewer is requesting access." : "Waiting for host approval.");
            return;
        }
        const s = session;
        if (!s || m.id !== s.id) return;
        if (m.type === "ended") { clear(); status("Session ended. A new request needs host approval."); return; }
        if (m.type === "error" || m.type === "terminal-error") { error(m.data); return; }
        if (m.type === "approved") {
            s.mode=m.mode;
            s.localRoutes=m.localRoutes;
            s.hasTerminal=!!m.terminal;
            const pc=makePeer(s);
            status("Negotiating a direct connection…");
            if (host) {
                const track = s.stream.getVideoTracks()[0];
                const tx = pc.addTransceiver(track, {direction:"sendonly",streams:[s.stream]});
                preferH264(tx);
                openChannel(s,pc.createDataChannel("control"));
                await describe(s,"offer");
            }
        } else if (m.type === "offer" && !host && s.pc) {
            await remote(s,m.sdp);
            if (session === s) await describe(s,"answer");
        } else if (m.type === "answer" && host && s.pc) {
            await remote(s,m.sdp);
        } else if (!host && s.mode==="native" && m.type==="snapshot") {
            s.stamp=null;
            const img=$("snapshot");
            img.onload=()=>{if(session===s){s.stamp=m.stamp;img.hidden=false;}};
            img.src="data:image/jpeg;base64,"+m.data;
            $("actionStatus").textContent="Select a button, checkbox or radio button in the frozen image.";
        } else if (host && s.mode==="native" && m.type==="native-frame" && !s.painting) {
            s.painting=true;
            const image = new Image();
            image.onload=()=>{
                s.painting=false;
                if (session!==s) return;
                const canvas=$("board");
                if (canvas.width!==image.width || canvas.height!==image.height) {canvas.width=image.width; canvas.height=image.height;}
                canvas.getContext("2d").drawImage(image,0,0);
            };
            image.onerror=()=>{s.painting=false;end(s,"Native frame decoding failed.");};
            image.src="data:image/jpeg;base64,"+m.data;
        } else if (host && s.mode==="native" && m.type==="native-feedback") {
            $("boardSummary").textContent=m.data;
            channel(s,m);
        } else if (host && (m.type === "terminal-output" || m.type === "terminal-closed")) {
            if (!channel(s,m)) {
                if (s.dc?.readyState === "open" || s.output.length >= 64) end(s,"Terminal output exceeded the session buffer.");
                else s.output.push(m);
            }
        }
    }
    $("approve").onclick = async () => {
        const s = session;
        if (!s) return;
        const mode = $("mode").value;
        const terminal = $("allowTerm").checked;
        $("consent").disabled = true;
        try {
            let stream;
            if (mode === "workspace" || mode==="native") {
                $("surfaceTitle").textContent=mode==="native"?"Approved native window":"Host whiteboard";
                if (mode==="workspace") board.reset();
                else {
                    $("board").getContext("2d").clearRect(0,0,$("board").width,$("board").height);
                    $("boardSummary").textContent="Press a visible supported control in the shared window.";
                }
                $("boardPanel").hidden=false;
                stream=$("board").captureStream(15);
                if (mode==="workspace") s.refresh=setInterval(board.draw,1000);
            } else {
                stream=await navigator.mediaDevices.getDisplayMedia({video:{displaySurface:"window"},audio:false});
                if (stream.getVideoTracks()[0].getSettings().displaySurface!=="window") {
                    stream.getTracks().forEach(t=>t.stop());
                    throw new Error("Choose a single app window in the browser picker.");
                }
            }
            if (s!==session) {stream.getTracks().forEach(t=>t.stop());return;}
            s.stream=stream;
            stream.getVideoTracks()[0].onended=()=>end(s,"Capture stopped on the host.");
            signal({type:"approve",id:s.id,mode,terminal});
        } catch (e) {
            if (s!==session) return;
            $("consent").disabled = false;
            error(e.message);
        }
    };
    $("request").onclick = () => {
        signal({type:"request"});
        $("request").disabled = true;
        status("Waiting for the host to join and approve.");
    };
    $("end").onclick = () => end(session,"Session ended.");
    $("noteForm").onsubmit = e => {
        e.preventDefault();
        if (session?.mode==="workspace" && channel(session,{type:"note",text:$("note").value})) $("note").value="";
    };
    function place(event, element, send){
        const rect=element.getBoundingClientRect();
        const aspect=(element.videoWidth || element.naturalWidth || 960)/(element.videoHeight || element.naturalHeight || 540);
        const width=Math.min(rect.width,rect.height*aspect),height=width/aspect;
        const x=(event.clientX-rect.left-(rect.width-width)/2)/width;
        const y=(event.clientY-rect.top-(rect.height-height)/2)/height;
        if (x>=0 && y>=0 && x<=1 && y<=1) send({type:"pin",x,y});
    }
    $("board").onclick=e=>{if(session?.mode==="workspace") place(e,$("board"),board.apply);};
    $("video").onclick=e=>{
        if (session?.mode==="workspace") place(e,$("video"),m=>channel(session,m));
    };
    $("inspect").onclick=()=>{if(session?.mode==="native") signal({type:"snapshot",id:session.id});};
    $("snapshot").onclick=e=>{
        const s=session;
        if (!s?.stamp || s.mode!=="native") return;
        place(e,$("snapshot"),m=>channel(s,{...m,stamp:s.stamp}));
        s.stamp=null;
        $("snapshot").hidden=true;
    };
    window.addEventListener("pagehide",()=>{
        closed=true;clearTimeout(retry);end(session);socket?.close();
    });
    connect();
})();
