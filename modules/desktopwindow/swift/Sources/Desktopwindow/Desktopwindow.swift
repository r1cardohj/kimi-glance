import AppKit

@MainActor func makeController() -> any Controller { DesktopWindowController() }

@MainActor final class DesktopWindowController: Controller {
    func setDesktopLevel(win: NSWindow) {
        let level = Int(CGWindowLevelForKey(.desktopIconWindow)) + 1
        win.level = NSWindow.Level(rawValue: level)
    }
}
