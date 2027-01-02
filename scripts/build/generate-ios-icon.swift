import Cocoa

// Keep the bitten biscuit silhouette consistent with the macOS menu icon.
let size = 1024
let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size,
	bitsPerSample: 8, samplesPerPixel: 3, hasAlpha: false, isPlanar: false,
	colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 32)!
let context = CGContext(data: bitmap.bitmapData, width: size, height: size,
	bitsPerComponent: 8, bytesPerRow: bitmap.bytesPerRow, space: CGColorSpaceCreateDeviceRGB(),
	bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)!
context.scaleBy(x: 64, y: 64)

func color(_ red: CGFloat, _ green: CGFloat, _ blue: CGFloat) -> CGColor {
	CGColor(red: red / 255, green: green / 255, blue: blue / 255, alpha: 1)
}

let background = color(255, 246, 229)
context.setFillColor(background)
context.fill(CGRect(x: 0, y: 0, width: 16, height: 16))

// Leave the square corners opaque; iOS applies its own icon mask.
let outline = CGMutablePath()
for step in 0..<288 {
	let angle = Double(step) * .pi * 2 / 288
	let radius = 5.45 + 0.18 * cos(angle * 12)
	let point = CGPoint(x: 8 + radius * cos(angle), y: 7.8 + radius * sin(angle))
	if step == 0 { outline.move(to: point) } else { outline.addLine(to: point) }
}
outline.closeSubpath()

context.saveGState()
context.setShadow(offset: CGSize(width: 0, height: -0.16), blur: 0.32,
	color: CGColor(red: 0.45, green: 0.23, blue: 0.08, alpha: 0.16))
context.setFillColor(color(201, 125, 48))
context.addPath(outline)
context.fillPath()
context.restoreGState()

context.saveGState()
context.addPath(outline)
context.clip()
let gradient = CGGradient(colorsSpace: CGColorSpaceCreateDeviceRGB(),
	colors: [color(229, 162, 73), color(249, 201, 119)] as CFArray,
	locations: [0, 1])!
context.drawLinearGradient(gradient, start: CGPoint(x: 8, y: 2.4),
	end: CGPoint(x: 8, y: 13.4), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
context.restoreGState()

// The bite reveals the background, while the four chips echo the menu mark.
context.setFillColor(background)
context.fillEllipse(in: CGRect(x: 10.1, y: 10.0, width: 5.0, height: 5.0))
context.setFillColor(color(164, 94, 43))
for (x, y, radius) in [(5.5, 9.7, 0.68), (8.8, 8.1, 0.73),
	(5.9, 5.5, 0.61), (10.5, 5.3, 0.55)] {
	context.fillEllipse(in: CGRect(x: x - radius, y: y - radius,
		width: radius * 2, height: radius * 2))
}

let output = CommandLine.arguments.count > 1 ? CommandLine.arguments[1]
	: "ios/App/Assets.xcassets/AppIcon.appiconset/AppIcon.png"
try bitmap.representation(using: .png, properties: [:])!
	.write(to: URL(fileURLWithPath: output))
