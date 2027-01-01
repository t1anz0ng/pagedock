// Sets the main display to the given size. Meant for the computers that run the tests.
import CoreGraphics

let want = CommandLine.arguments.dropFirst().compactMap { Int($0) }
let modes = CGDisplayCopyAllDisplayModes(CGMainDisplayID(), nil) as! [CGDisplayMode]
guard want.count == 2, let mode = modes.first(where: { $0.width == want[0] && $0.height == want[1] }) else { fatalError("no such size") }
var config: CGDisplayConfigRef?
CGBeginDisplayConfiguration(&config)
CGConfigureDisplayWithDisplayMode(config, CGMainDisplayID(), mode, nil)
print(CGCompleteDisplayConfiguration(config, .forSession).rawValue)
