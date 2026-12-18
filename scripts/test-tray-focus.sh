#!/bin/bash
# Run with LinkWatch open behind another app and its menu closed.
set -euo pipefail
osascript <<'APPLESCRIPT'
tell application "System Events" to tell process "LinkWatch"
  if frontmost then error "Bring another app to the front before this test"
  perform action "AXPress" of first menu bar item of menu bar 2
end tell
APPLESCRIPT
sleep 1
swift - <<'SWIFT'
import AppKit
let id = "local.linkwatch.macos"
guard let app = NSRunningApplication.runningApplications(withBundleIdentifier: id).first else { exit(1) }
let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as! [[String: Any]]
let panel = windows.contains { window in
    guard window["kCGWindowOwnerPID"] as? Int32 == app.processIdentifier,
          let bounds = window["kCGWindowBounds"] as? [String: Int],
          let width = bounds["Width"], let height = bounds["Height"] else { return false }
    return (340...390).contains(width) && height > 400
}
print("Menu visible:", panel, "LinkWatch activated:", app.isActive)
exit(panel && !app.isActive ? 0 : 1)
SWIFT
