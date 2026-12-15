// Draws the menu bar template glyph: a filled squircle with the three
// isometric slabs of the app icon knocked out, back to front, so an upper
// slab still covers the one below. Top faces are clear, side faces half
// clear, and each slab's outline stays solid to keep the layers apart.
// Usage: swift tray.swift <out.png> <pixels>
import AppKit
let out = CommandLine.arguments[1], px = Double(CommandLine.arguments[2])!
let u = px / 18 // one point
let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(px), pixelsHigh: Int(px), bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.saveGraphicsState()
let g = NSGraphicsContext(bitmapImageRep: rep)!
NSGraphicsContext.current = g
let c = g.cgContext
c.setShouldAntialias(true)
// squircle: 16 pt inside the 18 pt box
let box = CGRect(x: u, y: u, width: 16 * u, height: 16 * u)
c.addPath(CGPath(roundedRect: box, cornerWidth: 4.2 * u, cornerHeight: 4.2 * u, transform: nil))
c.setFillColor(NSColor.black.cgColor); c.fillPath()
// P's slab in its own units (y down), offsets of top, middle, bottom
let k = 11.6 * u / 62, cx = px / 2, cy = px / 2
func p(_ x: Double, _ y: Double, _ dx: Double, _ dy: Double) -> CGPoint {
  CGPoint(x: cx + (x + dx) * k, y: cy - (y + dy - 2) * k)
}
func poly(_ pts: [(Double, Double)], _ dx: Double, _ dy: Double) -> CGPath {
  let m = CGMutablePath(); m.addLines(between: pts.map { p($0.0, $0.1, dx, dy) }); m.closeSubpath(); return m
}
let top = [(-22.0, 0.0), (4, -13), (26, -2), (0, 11)]
let left = [(-22.0, 0.0), (0, 11), (0, 17), (-22, 6)]
let right = [(0.0, 11.0), (26, -2), (26, 4), (0, 17)]
let hull = [(-22.0, 0.0), (4, -13), (26, -2), (26, 4), (0, 17), (-22, 6)]
for (dx, dy) in [(-4.0, 16.0), (4, 0), (-4, -16)] {
  c.setBlendMode(.copy)
  // solid rim around the slab, so it reads apart from the hole below
  c.addPath(poly(hull, dx, dy)); c.setStrokeColor(NSColor.black.cgColor); c.setLineWidth(1.1 * u); c.setLineJoin(.round); c.strokePath()
  c.addPath(poly(hull, dx, dy)); c.setFillColor(NSColor.black.cgColor); c.fillPath()
  c.addPath(poly(left, dx, dy)); c.setFillColor(NSColor.black.withAlphaComponent(0.55).cgColor); c.fillPath()
  c.addPath(poly(right, dx, dy)); c.setFillColor(NSColor.black.withAlphaComponent(0.35).cgColor); c.fillPath()
  c.addPath(poly(top, dx, dy)); c.setFillColor(NSColor.clear.cgColor); c.fillPath()
}
NSGraphicsContext.restoreGraphicsState()
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: out))
