import CoreImage
import Foundation
import Vision

guard CommandLine.arguments.count == 3 else {
    fputs("Usage: fluxibri-vision-matte <input> <output_mask.png>\n", stderr)
    exit(2)
}

let inputURL = URL(fileURLWithPath: CommandLine.arguments[1])
let outputURL = URL(fileURLWithPath: CommandLine.arguments[2])

if #available(macOS 14.0, *) {
    guard let ciInput = CIImage(contentsOf: inputURL) else {
        fputs("Could not decode the input image for Vision matting.\n", stderr)
        exit(4)
    }

    let handler = VNImageRequestHandler(ciImage: ciInput, options: [:])
    let request = VNGenerateForegroundInstanceMaskRequest()

    do {
        try handler.perform([request])
        guard let observation = request.results?.first, !observation.allInstances.isEmpty else {
            fputs("No foreground subject was detected by Apple Vision.\n", stderr)
            exit(5)
        }
        let maskBuffer = try observation.generateScaledMaskForImage(
            forInstances: observation.allInstances,
            from: handler
        )
        let maskCI = CIImage(cvPixelBuffer: maskBuffer)
        let context = CIContext(options: [.useSoftwareRenderer: false])
        let graySpace = CGColorSpaceCreateDeviceGray()
        guard let pngData = context.pngRepresentation(
            of: maskCI,
            format: .L8,
            colorSpace: graySpace,
            options: [:]
        ) else {
            fputs("Could not encode the grayscale foreground mask.\n", stderr)
            exit(6)
        }
        try pngData.write(to: outputURL, options: .atomic)
    } catch {
        fputs("Apple Vision foreground matting failed: \(error.localizedDescription)\n", stderr)
        exit(1)
    }
} else {
    fputs("Apple Vision foreground matting requires macOS 14 or newer.\n", stderr)
    exit(3)
}
