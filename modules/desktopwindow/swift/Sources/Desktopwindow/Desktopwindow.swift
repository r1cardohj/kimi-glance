import AppKit
import CoreGraphics
import Foundation

@MainActor func makeController() -> any Controller { DesktopWindowController() }

@MainActor final class DesktopWindowController: Controller {
    func setDesktopLevel(win: NSWindow) {
        let level = Int(CGWindowLevelForKey(.desktopIconWindow)) + 1
        win.level = NSWindow.Level(rawValue: level)
    }

    func desktopWidgetFrames() -> [Frame] {
        let options: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
        guard let windows = CGWindowListCopyWindowInfo(options, kCGNullWindowID) as? [[String: Any]] else {
            return []
        }
        let desktopIconLevel = Int(CGWindowLevelForKey(.desktopIconWindow))
        let ownPID = Int32(getpid())
        let ignoredOwners: Set<String> = ["Window Server", "WindowManager", "Window Server Service"]

        return windows.compactMap { info in
            guard let pidNumber = info[kCGWindowOwnerPID as String] as? NSNumber,
                  Int32(pidNumber.int32Value) != ownPID,
                  let layerNumber = info[kCGWindowLayer as String] as? NSNumber else {
                return nil
            }
            let layer = layerNumber.intValue
            guard layer > desktopIconLevel && layer < 0 else { return nil }

            let owner = info[kCGWindowOwnerName as String] as? String ?? ""
            guard !ignoredOwners.contains(owner) else { return nil }
            guard let bounds = info[kCGWindowBounds as String] as? [String: Any],
                  let x = (bounds["X"] as? NSNumber)?.intValue,
                  let y = (bounds["Y"] as? NSNumber)?.intValue,
                  let width = (bounds["Width"] as? NSNumber)?.intValue,
                  let height = (bounds["Height"] as? NSNumber)?.intValue,
                  width >= 40, height >= 40 else {
                return nil
            }
            return Frame(x: x, y: y, width: width, height: height)
        }
    }
}
