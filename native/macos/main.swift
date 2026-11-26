// Build with the macOS 14 SDK or newer. Only public frameworks are used.
import AppKit
import ApplicationServices
import CryptoKit
import Foundation
import ScreenCaptureKit

enum BridgeError: Error { case invalidTarget, invalidCommand, unavailable }

struct WindowBinding: Codable {
    let label: String
    let identity: String
}

func emit<T: Encodable>(_ value: T) throws {
    var bytes = try JSONEncoder().encode(value)
    bytes.append(10)
    try FileHandle.standardOutput.write(contentsOf: bytes)
}

func visibleWindows() async throws -> [SCWindow] {
    let content = try await SCShareableContent.excludingDesktopWindows(true, onScreenWindowsOnly: true)
    return content.windows.filter { win in
        win.windowLayer == 0 && win.owningApplication != nil && win.frame.width >= 32 && win.frame.height >= 32
    }
}

func binding(_ win: SCWindow) throws -> WindowBinding {
    guard let app = win.owningApplication, let title = win.title, !title.isEmpty,
          let launch = NSRunningApplication(processIdentifier: app.processID)?.launchDate else {
        throw BridgeError.invalidTarget
    }
    return WindowBinding(label: "\(app.applicationName) — \(title)",
                         identity: "\(win.windowID)/\(app.processID)/\(launch.timeIntervalSince1970)/\(title)")
}

func window(_ id: CGWindowID) async throws -> SCWindow {
    guard let win = try await visibleWindows().first(where: { $0.windowID == id }) else {
        throw BridgeError.invalidTarget
    }
    return win
}

func attribute(_ node: AXUIElement, _ name: String) -> CFTypeRef? {
    var value: CFTypeRef?
    guard AXUIElementCopyAttributeValue(node, name as CFString, &value) == .success else { return nil }
    return value
}

func bounds(_ node: AXUIElement) -> CGRect? {
    guard let point = attribute(node, kAXPositionAttribute), CFGetTypeID(point) == AXValueGetTypeID(),
          let size = attribute(node, kAXSizeAttribute), CFGetTypeID(size) == AXValueGetTypeID() else { return nil }
    var origin = CGPoint.zero, extent = CGSize.zero
    guard AXValueGetValue(point as! AXValue, .cgPoint, &origin),
          AXValueGetValue(size as! AXValue, .cgSize, &extent) else { return nil }
    return CGRect(origin: origin, size: extent)
}

func sameRect(_ a: CGRect, _ b: CGRect) -> Bool {
    return abs(a.minX-b.minX)<2 && abs(a.minY-b.minY)<2 && abs(a.width-b.width)<2 && abs(a.height-b.height)<2
}

func press(_ point: CGPoint, in win: SCWindow) -> String {
    guard AXIsProcessTrusted() else { return "Accessibility permission is required on the host." }
    guard let app = win.owningApplication, let title = win.title, !title.isEmpty else { return "Window identity unavailable." }
    let appElement = AXUIElementCreateApplication(app.processID)
    AXUIElementSetMessagingTimeout(appElement, 0.3)
    let windows = attribute(appElement,kAXWindowsAttribute) as? [AXUIElement] ?? []
    let matches = windows.filter { candidate in
        (attribute(candidate,kAXTitleAttribute) as? String) == title &&
        bounds(candidate).map { sameRect($0,win.frame) } == true
    }
    guard matches.count == 1, let target = matches.first else { return "The captured window could not be matched uniquely." }
    let hit = CGPoint(x: win.frame.minX + point.x * win.frame.width, y: win.frame.minY + point.y * win.frame.height)
    let roles = [kAXButtonRole,kAXCheckBoxRole,kAXRadioButtonRole]
    var queue = [target], visited = 0, candidates = [AXUIElement]()
    while let node = queue.popLast() {
        visited += 1
        guard visited <= 512 else { return "The accessibility tree exceeds this adapter's limit." }
        let role = attribute(node,kAXRoleAttribute) as? String ?? ""
        if roles.contains(role), bounds(node)?.contains(hit) == true,
           (attribute(node,kAXEnabledAttribute) as? Bool) == true {
            var pid: pid_t = 0
            guard AXUIElementGetPid(node,&pid) == .success, pid == app.processID,
                  let owner = attribute(node,kAXWindowAttribute), CFEqual(owner,target) else {continue}
            candidates.append(node)
        }
        if let children = attribute(node,kAXChildrenAttribute) as? [AXUIElement] {
            guard children.count + queue.count + visited <= 512 else { return "The accessibility tree exceeds this adapter's limit." }
            queue.append(contentsOf: children)
        }
    }
    guard candidates.count == 1 else {return "Choose one accessible button, checkbox or radio button."}
    return AXUIElementPerformAction(candidates[0],kAXPressAction as CFString) == .success ?
        "The selected control accepted the press." : "The selected control declined the press."
}

struct Click: Decodable { let x: Double; let y: Double; let stamp: String }

final class Commands: @unchecked Sendable {
    private let lock = NSLock()
    private var pending: Click?
    private var finished = false
    func read() {
        while let line = readLine() {
            guard line.utf8.count < 1024, let c = try? JSONDecoder().decode(Click.self,from: Data(line.utf8)),
                  (0...1).contains(c.x), (0...1).contains(c.y) else { continue }
            lock.lock(); pending = c; lock.unlock()
        }
        lock.lock(); finished = true; lock.unlock()
    }
    func next() -> (Bool, Click?) {
        lock.lock(); defer { lock.unlock() }
        let c = pending; pending = nil
        return (!finished,c)
    }
}

@available(macOS 14.0, *)
func serve(_ id: CGWindowID) async throws {
    guard let line = readLine(), let expected = try JSONSerialization.jsonObject(with:Data(line.utf8)) as? [String:String],
          let identity = expected["identity"] else { throw BridgeError.invalidTarget }
    let input = Commands()
    DispatchQueue.global().async {input.read()}
    while true {
        let (alive,click) = input.next()
        guard alive else {return}
        let win = try await window(id)
        guard try binding(win).identity == identity else {throw BridgeError.invalidTarget}
        let filter = SCContentFilter(desktopIndependentWindow:win)
        let cfg = SCStreamConfiguration()
        let scale = min(1,960 / max(win.frame.width,win.frame.height))
        cfg.width = max(1,Int((win.frame.width * scale).rounded()))
        cfg.height = max(1,Int((win.frame.height * scale).rounded()))
        cfg.showsCursor = false
        cfg.ignoreShadowsSingleWindow = true
        let image = try await SCScreenshotManager.captureImage(contentFilter:filter,configuration:cfg)
        let jpg = NSBitmapImageRep(cgImage:image).representation(using:.jpeg,properties:[.compressionFactor:0.65])
        guard let jpg, jpg.count < 1024 * 1024 else {throw BridgeError.unavailable}
        let stamp = SHA256.hash(data:jpg).map { String(format:"%02x",$0) }.joined()
        if let click {
            let result = click.stamp == stamp ? press(CGPoint(x:click.x,y:click.y),in:win) : "The window changed. Inspect controls again."
            try emit(["type":"feedback","data":result])
        }
        try emit(["type":"frame","data":jpg.base64EncodedString(),"stamp":stamp])
        try await Task.sleep(nanoseconds:300_000_000)
    }
}

func run() async throws {
    guard #available(macOS 14.0, *) else {throw BridgeError.unavailable}
    let args = CommandLine.arguments
    if args.count == 2 && args[1] == "list" {
        for win in try await visibleWindows() {
            if let b = try? binding(win) {try emit(["id":String(win.windowID),"label":b.label])}
        }
        return
    }
    guard args.count == 3, let id = UInt32(args[2]) else {throw BridgeError.invalidCommand}
    switch args[1] {
    case "describe": try emit(binding(try await window(id)))
    case "share": try await serve(id)
    default: throw BridgeError.invalidCommand
    }
}

Task {
    do {try await run(); exit(0)}
    catch {FileHandle.standardError.write(Data("Window helper failed (\(error)). Check the window and local permissions.\n".utf8)); exit(1)}
}
dispatchMain()
