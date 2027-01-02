// Draw the three forward cuts as a monochrome menu bar template.
// Usage: swift tray.swift <out.png> <pixels>
import AppKit
let out = CommandLine.arguments[1], px = Double(CommandLine.arguments[2])!
let u = px / 18
let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(px), pixelsHigh: Int(px), bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.saveGraphicsState()
let c = NSGraphicsContext(bitmapImageRep: rep)!.cgContext
c.setShouldAntialias(true)
c.setFillColor(NSColor.black.cgColor)
for (x, w) in [(1.0, 2.5), (5, 3), (9.5, 4)] {
  c.move(to: CGPoint(x: x * u, y: 3.5 * u))
  c.addLine(to: CGPoint(x: (x + w) * u, y: 3.5 * u))
  c.addLine(to: CGPoint(x: (x + w + 3.5) * u, y: 14.5 * u))
  c.addLine(to: CGPoint(x: (x + 3.5) * u, y: 14.5 * u))
  c.closePath()
  c.fillPath()
}
NSGraphicsContext.restoreGraphicsState()
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: out))
