import AppKit
import CoreGraphics
import Foundation

guard CommandLine.arguments.count >= 3 else {
    fputs("usage: mask-icon <in.png> <out.png>\n", stderr)
    exit(1)
}
let inPath = CommandLine.arguments[1]
let outPath = CommandLine.arguments[2]

guard let srcImg = NSImage(contentsOfFile: inPath),
      let srcCg = srcImg.cgImage(forProposedRect: nil, context: nil, hints: nil) else {
    fputs("failed to load \(inPath)\n", stderr)
    exit(1)
}

let size = 1024
let s = CGFloat(size)
let cs = CGColorSpaceCreateDeviceRGB()
guard let ctx = CGContext(
    data: nil,
    width: size,
    height: size,
    bitsPerComponent: 8,
    bytesPerRow: size * 4,
    space: cs,
    bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
) else {
    fputs("failed to create CGContext\n", stderr)
    exit(1)
}

// Apple HIG macOS icon proportions: 824x824 squircle centered in 1024x1024 canvas
let inset: CGFloat = 100.0
let rect = CGRect(x: inset, y: inset, width: s - inset * 2, height: s - inset * 2)
let radius: CGFloat = 185.0
let squircle = CGPath(roundedRect: rect, cornerWidth: radius, cornerHeight: radius, transform: nil)

// Soft macOS icon drop shadow
ctx.saveGState()
ctx.setShadow(offset: CGSize(width: 0, height: -16), blur: 34, color: CGColor(red: 0, green: 0, blue: 0, alpha: 0.45))
ctx.addPath(squircle)
ctx.setFillColor(CGColor(red: 0.04, green: 0.05, blue: 0.09, alpha: 1.0))
ctx.fillPath()
ctx.restoreGState()

// Draw Nano Banana artwork clipped cleanly to the macOS squircle
ctx.saveGState()
ctx.addPath(squircle)
ctx.clip()
ctx.interpolationQuality = .high
ctx.draw(srcCg, in: rect)
ctx.restoreGState()

// Subtle specular rim highlight for native macOS polish
ctx.saveGState()
ctx.addPath(squircle)
ctx.setStrokeColor(CGColor(red: 0.85, green: 0.90, blue: 1.0, alpha: 0.22))
ctx.setLineWidth(5.0)
ctx.strokePath()
ctx.restoreGState()

guard let outCg = ctx.makeImage() else { exit(1) }
let rep = NSBitmapImageRep(cgImage: outCg)
guard let png = rep.representation(using: .png, properties: [:]) else { exit(1) }
try png.write(to: URL(fileURLWithPath: outPath))
print("masked \(outPath)")
