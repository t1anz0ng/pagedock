// Prints the window number of PageDock's main window, for screencapture -l.
import CoreGraphics

let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as! [[String: Any]]
for w in list where w["kCGWindowOwnerName"] as? String == "PageDock" && w["kCGWindowLayer"] as? Int == 0 {
    print(w["kCGWindowNumber"] as! Int)
    break
}
