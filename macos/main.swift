import Cocoa
import InputMethodKit

let application = NSApplication.shared
application.setActivationPolicy(.accessory)
CoreService.prewarm()
let server = IMKServer(name: "MovsbTaosuConnection", bundleIdentifier: Bundle.main.bundleIdentifier!)!
application.run()
withExtendedLifetime(server) {}
