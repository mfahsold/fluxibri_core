import AVFoundation
import CoreImage
import CoreText
import Foundation
import ImageIO
import Vision

public typealias PhotoSink = @convention(c) (UInt64, Int32, UnsafePointer<UInt8>?, Int) -> Void

private func send(_ sink: PhotoSink, _ id: UInt64, _ kind: Int32, _ data: Data) {
    data.withUnsafeBytes { bytes in
        sink(id, kind, bytes.bindMemory(to: UInt8.self).baseAddress, bytes.count)
    }
}

private struct PhotoError: LocalizedError {
    var errorDescription: String?
    init(_ text: String) { errorDescription = text }
}

private final class PhotoCamera: NSObject, AVCaptureVideoDataOutputSampleBufferDelegate, AVCapturePhotoCaptureDelegate {
    private let queue = DispatchQueue(label: "org.fluxibri.photo.capture", qos: .userInitiated)
    private let session = AVCaptureSession()
    private let photo = AVCapturePhotoOutput()
    private let context = CIContext(options: [.cacheIntermediates: false])
    private let token: UInt64
    private let sink: PhotoSink
    private let terminal: Bool
    private var stopped = false
    private var takingPhoto = false
    private var lastPreview: TimeInterval = 0

    init(_ token: UInt64, _ sink: @escaping PhotoSink, terminal: Bool = false) {
        self.token = token
        self.sink = sink
        self.terminal = terminal
    }

    private func emit(_ kind: Int32, _ data: Data = Data()) { send(sink, token, kind, data) }

    func open() {
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { [weak self] allowed in
                self?.start(allowed, restricted: AVCaptureDevice.authorizationStatus(for: .video) == .restricted)
            }
        case .authorized:
            start(true)
        case .restricted:
            start(false, restricted: true)
        case .denied:
            start(false)
        @unknown default:
            start(false, restricted: true)
        }
    }

    private func start(_ allowed: Bool, restricted: Bool = false) {
        queue.async {
            guard !self.stopped else { return }
            guard allowed else {
                if restricted {
                    self.emit(-3, Data("This Mac restricts camera access. You can open an existing photo.".utf8))
                } else {
                    self.emit(-2, Data("Allow Fluxibri under System Settings → Privacy & Security → Camera.".utf8))
                }
                return
            }
            do {
                try self.configure()
                self.session.startRunning()
                guard self.session.isRunning else { throw PhotoError("The camera could not start.") }
                self.emit(0)
            } catch {
                self.emit(-1, Data(error.localizedDescription.utf8))
            }
        }
    }

    private func configure() throws {
        guard let device = AVCaptureDevice.default(for: .video) else { throw PhotoError("No camera is available.") }
        let input = try AVCaptureDeviceInput(device: device)
        session.beginConfiguration()
        defer { session.commitConfiguration() }
        session.sessionPreset = .photo
        guard session.canAddInput(input) else { throw PhotoError("The camera input is unavailable.") }
        session.addInput(input)
        guard session.canAddOutput(photo) else { throw PhotoError("This camera cannot take photos.") }
        session.addOutput(photo)
        let preview = AVCaptureVideoDataOutput()
        preview.alwaysDiscardsLateVideoFrames = true
        guard session.canAddOutput(preview) else { throw PhotoError("Camera preview is unavailable.") }
        preview.setSampleBufferDelegate(self, queue: queue)
        session.addOutput(preview)
        if let highest = device.activeFormat.supportedMaxPhotoDimensions.max(by: {
            Int($0.width) * Int($0.height) < Int($1.width) * Int($1.height)
        }) {
            photo.maxPhotoDimensions = highest
        }
    }

    func captureOutput(_ output: AVCaptureOutput, didOutput sample: CMSampleBuffer,
                       from connection: AVCaptureConnection) {
        let now = ProcessInfo.processInfo.systemUptime
        guard !stopped, !takingPhoto, now - lastPreview > 0.14,
              let buffer = sample.imageBuffer else { return }
        lastPreview = now
        let source = CIImage(cvPixelBuffer: buffer)
        if terminal {
            if let pixels = terminalPreview(source, context: context) { emit(1, pixels) }
            return
        }
        let scale = min(1, 420 / source.extent.width)
        let image = source.transformed(by: CGAffineTransform(scaleX: scale, y: scale))
        if let data = context.jpegRepresentation(of: image, colorSpace: CGColorSpace(name: CGColorSpace.sRGB)!) {
            emit(1, data)
        }
    }

    func takePhoto() {
        queue.async {
            guard !self.stopped, !self.takingPhoto, self.session.isRunning else { return }
            self.takingPhoto = true
            let settings = AVCapturePhotoSettings()
            if self.photo.maxPhotoDimensions.width > 0 {
                settings.maxPhotoDimensions = self.photo.maxPhotoDimensions
            }
            self.photo.capturePhoto(with: settings, delegate: self)
        }
    }

    func photoOutput(_ output: AVCapturePhotoOutput, didFinishProcessingPhoto photo: AVCapturePhoto, error: Error?) {
        queue.async {
            guard !self.stopped else { return }
            self.stopOnQueue()
            if let data = photo.fileDataRepresentation(), error == nil {
                self.emit(2, data)
            } else {
                self.emit(-1, Data("The camera could not save the capture.".utf8))
            }
        }
    }

    func stop() { queue.async { self.stopOnQueue() } }

    private func stopOnQueue() {
        stopped = true
        if session.isRunning { session.stopRunning() }
    }
}

@_cdecl("fluxibri_photo_open")
public func photoOpen(_ id: UInt64, _ sink: @escaping PhotoSink) -> UnsafeMutableRawPointer {
    let camera = PhotoCamera(id, sink)
    camera.open()
    return Unmanaged.passRetained(camera).toOpaque()
}

@_cdecl("fluxibri_photo_open_terminal")
public func photoOpenTerminal(_ id: UInt64, _ sink: @escaping PhotoSink) -> UnsafeMutableRawPointer {
    let camera = PhotoCamera(id, sink, terminal: true)
    camera.open()
    return Unmanaged.passRetained(camera).toOpaque()
}

@_cdecl("fluxibri_photo_capture")
public func photoCapture(_ handle: UnsafeMutableRawPointer) {
    Unmanaged<PhotoCamera>.fromOpaque(handle).takeUnretainedValue().takePhoto()
}

@_cdecl("fluxibri_photo_close")
public func photoClose(_ handle: UnsafeMutableRawPointer) {
    Unmanaged<PhotoCamera>.fromOpaque(handle).takeRetainedValue().stop()
}

private struct PhotoJob: Decodable {
    let operation: String
    let input: String
    let output: String?
    let subject: Int?
    let point: [Double]?
    let background: String?
    let reference: String?
    let slogan: String?
    let layout: String?
    let ink: String?
    let logo: String?
    let preview: String?
}

private enum ShirtLayout: String {
    case headlineAbove = "headline_above"
    case headlineBelow = "headline_below"

    var artwork: CGRect {
        switch self {
        case .headlineAbove: CGRect(x: 360, y: 820, width: 2880, height: 2540)
        case .headlineBelow: CGRect(x: 360, y: 1590, width: 2880, height: 2790)
        }
    }

    var headline: CGRect {
        switch self {
        case .headlineAbove: CGRect(x: 360, y: 3550, width: 2880, height: 830)
        case .headlineBelow: CGRect(x: 360, y: 710, width: 2880, height: 720)
        }
    }
}

private enum ShirtInk: String {
    case dark
    case light

    var color: CGColor {
        switch self {
        case .dark: CGColor(red: 0.075, green: 0.098, blue: 0.13, alpha: 1)
        case .light: CGColor(red: 0.98, green: 0.97, blue: 0.93, alpha: 1)
        }
    }

    var garment: CGColor {
        switch self {
        case .dark: CGColor(red: 0.96, green: 0.93, blue: 0.86, alpha: 1)
        case .light: CGColor(red: 0.14, green: 0.17, blue: 0.20, alpha: 1)
        }
    }
}

// Two rows of pixels fit one row of terminal character cells.
private func terminalPreview(_ image: CIImage, context: CIContext) -> Data? {
    let color = CGColorSpace(name: CGColorSpace.sRGB)!
    let scale = min(64 / image.extent.width, 36 / image.extent.height)
    let width = max(1, Int((image.extent.width * scale).rounded()))
    let height = max(1, Int((image.extent.height * scale).rounded()))
    let bounds = CGRect(x: 0, y: 0, width: width, height: height)
    let resized = image.transformed(by: CGAffineTransform(translationX: -image.extent.minX,
                                                           y: -image.extent.minY))
        .transformed(by: CGAffineTransform(scaleX: scale, y: scale))
    guard let pixels = context.createCGImage(resized, from: bounds, format: .RGBA8, colorSpace: color),
          let bitmap = CGContext(data: nil, width: width, height: height, bitsPerComponent: 8,
                                 bytesPerRow: width * 4, space: color,
                                 bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue),
          let bytes = bitmap.data?.assumingMemoryBound(to: UInt8.self) else { return nil }
    bitmap.setFillColor(red: 0.18, green: 0.18, blue: 0.18, alpha: 1)
    bitmap.fill(bounds)
    bitmap.draw(pixels, in: bounds)
    var data = Data([UInt8(width), UInt8(height)])
    data.append(bytes, count: width * height * 4)
    return data
}

private struct PhotoProcessor {
    let context = CIContext(options: [.cacheIntermediates: false])
    let color = CGColorSpace(name: CGColorSpace.sRGB)!

    func read(_ path: String) throws -> CIImage {
        let url = URL(fileURLWithPath: path)
        guard let source = CGImageSourceCreateWithURL(url as CFURL, nil),
              let info = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
              let width = info[kCGImagePropertyPixelWidth] as? Int,
              let height = info[kCGImagePropertyPixelHeight] as? Int,
              width > 0, height > 0, width <= 12_000, height <= 12_000,
              width * height <= 48_000_000,
              let image = CIImage(contentsOf: url, options: [.applyOrientationProperty: true]) else {
            throw PhotoError("Open a valid picture up to 48 megapixels.")
        }
        return image
    }

    func resize(_ image: CIImage, to extent: CGRect) -> CIImage {
        let scale = max(extent.width / image.extent.width, extent.height / image.extent.height)
        let scaled = image.applyingFilter("CILanczosScaleTransform", parameters: [kCIInputScaleKey: scale])
        return scaled.transformed(by: CGAffineTransform(translationX: extent.midX - scaled.extent.midX,
                                                       y: extent.midY - scaled.extent.midY)).cropped(to: extent)
    }

    func canvas(_ image: CIImage, longEdge: CGFloat) -> CGRect {
        let scale = longEdge / max(image.extent.width, image.extent.height)
        return CGRect(x: 0, y: 0, width: (image.extent.width * scale).rounded(),
                      height: (image.extent.height * scale).rounded())
    }

    private func renderPixels(_ image: CIImage) throws -> CGImage {
        guard let pixels = context.createCGImage(image, from: image.extent, format: .RGBA8, colorSpace: color) else {
            throw PhotoError("The print layer could not be decoded.")
        }
        return pixels
    }

    private func transparentArtwork(_ source: CIImage) throws -> CGImage {
        let pixels = try renderPixels(source)
        let width = pixels.width, height = pixels.height
        let rowBytes = width * 4
        guard let bitmap = CGContext(data: nil, width: width, height: height, bitsPerComponent: 8,
                                     bytesPerRow: rowBytes, space: color,
                                     bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue),
              let data = bitmap.data?.assumingMemoryBound(to: UInt8.self) else {
            throw PhotoError("The illustration could not be prepared for print.")
        }
        let bounds = CGRect(x: 0, y: 0, width: width, height: height)
        bitmap.clear(bounds)
        bitmap.draw(pixels, in: bounds)
        var left = width, right = -1, top = height, bottom = -1
        var hasClearPixels = false
        for y in 0..<height {
            let row = data + y * rowBytes
            for x in 0..<width {
                let alpha = row[x * 4 + 3]
                if alpha < 12 {
                    hasClearPixels = true
                } else {
                    left = min(left, x)
                    right = max(right, x)
                    top = min(top, y)
                    bottom = max(bottom, y)
                }
            }
        }
        guard hasClearPixels, left <= right, top <= bottom,
              let trimmed = pixels.cropping(to: CGRect(x: left, y: top, width: right - left + 1,
                                                       height: bottom - top + 1)) else {
            throw PhotoError("The print needs a visible illustration with a transparent background.")
        }
        return trimmed
    }

    private func fit(_ image: CGImage, in box: CGRect) -> CGRect {
        let width = CGFloat(image.width), height = CGFloat(image.height)
        let scale = min(box.width / width, box.height / height)
        return CGRect(x: box.midX - width * scale / 2, y: box.midY - height * scale / 2,
                      width: width * scale, height: height * scale)
    }

    private func typeset(_ text: String, font: String, size: CGFloat, ink: CGColor) -> NSAttributedString {
        NSAttributedString(string: text, attributes: [
            NSAttributedString.Key(kCTFontAttributeName as String): CTFontCreateWithName(font as CFString, size, nil),
            NSAttributedString.Key(kCTForegroundColorAttributeName as String): ink
        ])
    }

    private func drawHeadline(_ text: String, in box: CGRect, ink: CGColor, bitmap: CGContext) throws {
        let words = text.split(separator: " ")
        for size in stride(from: 360, through: 96, by: -12) {
            func line(_ value: String) -> CTLine {
                CTLineCreateWithAttributedString(typeset(value, font: "HelveticaNeue-CondensedBlack",
                                                         size: CGFloat(size), ink: ink))
            }
            func width(_ value: CTLine) -> CGFloat {
                CTLineGetTypographicBounds(value, nil, nil, nil)
            }
            let single = line(text)
            let lines: [CTLine]
            if width(single) <= box.width {
                lines = [single]
            } else {
                var best: (left: CTLine, right: CTLine, imbalance: CGFloat)?
                for split in words.indices.dropFirst() {
                    let left = line(words[..<split].joined(separator: " "))
                    let right = line(words[split...].joined(separator: " "))
                    let lhs = width(left), rhs = width(right)
                    guard max(lhs, rhs) <= box.width else { continue }
                    let imbalance = abs(lhs - rhs)
                    if best.map({ imbalance < $0.imbalance }) ?? true {
                        best = (left, right, imbalance)
                    }
                }
                guard let best else { continue }
                lines = [best.left, best.right]
            }
            let metrics = lines.map { line in
                var ascent: CGFloat = 0, descent: CGFloat = 0
                let width = CTLineGetTypographicBounds(line, &ascent, &descent, nil)
                return (width: width, ascent: ascent, descent: descent)
            }
            let gap = CGFloat(size) * 0.12
            let height = metrics.reduce(CGFloat.zero) { $0 + $1.ascent + $1.descent }
                + CGFloat(lines.count - 1) * gap
            guard height <= box.height, metrics.allSatisfy({ $0.width <= box.width }) else { continue }
            var top = box.midY + height / 2
            for (line, metrics) in zip(lines, metrics) {
                bitmap.textPosition = CGPoint(x: box.midX - metrics.width / 2, y: top - metrics.ascent)
                CTLineDraw(line, bitmap)
                top -= metrics.ascent + metrics.descent + gap
            }
            return
        }
        throw PhotoError("The slogan does not fit the print layout.")
    }

    private func drawBrand(_ artwork: CIImage, ink: CGColor, bitmap: CGContext, center: CGPoint) throws {
        let extent = artwork.extent
        let clear = CIImage(color: .clear).cropped(to: extent)
        let mark = CIImage(color: CIColor(cgColor: ink)).cropped(to: extent).applyingFilter(
            "CIBlendWithAlphaMask",
            parameters: [kCIInputBackgroundImageKey: clear, kCIInputMaskImageKey: artwork])
        let pixels = try renderPixels(mark.cropped(to: extent))
        let wordmark = CTLineCreateWithAttributedString(
            typeset("Lixity", font: "HelveticaNeue-Bold", size: 144, ink: ink))
        var ascent: CGFloat = 0, descent: CGFloat = 0
        let textWidth = CTLineGetTypographicBounds(wordmark, &ascent, &descent, nil)
        let markSize: CGFloat = 180, spacing: CGFloat = 44
        let left = center.x - (markSize + spacing + textWidth) / 2
        let box = CGRect(x: left, y: center.y - markSize / 2, width: markSize, height: markSize)
        bitmap.draw(pixels, in: fit(pixels, in: box))
        bitmap.textPosition = CGPoint(x: box.maxX + spacing, y: center.y - (ascent - descent) / 2)
        CTLineDraw(wordmark, bitmap)
    }

    private func writePrintPNG(_ image: CGImage, to url: URL, dpi: Int? = nil) throws {
        guard let png = CGImageDestinationCreateWithURL(url as CFURL, "public.png" as CFString, 1, nil) else {
            throw PhotoError("The PNG could not be created.")
        }
        let properties = dpi.map { [kCGImagePropertyDPIWidth: $0, kCGImagePropertyDPIHeight: $0] as CFDictionary }
        CGImageDestinationAddImage(png, image, properties)
        guard CGImageDestinationFinalize(png) else { throw PhotoError("The PNG could not be saved.") }
    }

    private func shirtPreview(_ image: CGImage, ink: ShirtInk) throws -> CGImage {
        let extent = canvas(CIImage(cgImage: image), longEdge: 768)
        let width = Int(extent.width), height = Int(extent.height)
        guard let bitmap = CGContext(data: nil, width: width, height: height, bitsPerComponent: 8,
                                     bytesPerRow: width * 4, space: color,
                                     bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else {
            throw PhotoError("The garment preview could not be created.")
        }
        bitmap.interpolationQuality = .high
        bitmap.setFillColor(ink.garment)
        bitmap.fill(extent)
        bitmap.draw(image, in: extent)
        guard let proof = bitmap.makeImage() else { throw PhotoError("The garment preview could not be created.") }
        return proof
    }

    private func shirtPrint(_ job: PhotoJob, source: CIImage, destination: URL) throws -> [String: Int] {
        guard let slogan = job.slogan, !slogan.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              slogan.utf16.count <= 160, slogan.rangeOfCharacter(from: .controlCharacters) == nil,
              let layout = ShirtLayout(rawValue: job.layout ?? "headline_above"),
              let ink = ShirtInk(rawValue: job.ink ?? "dark"), let logo = job.logo else {
            throw PhotoError("The shirt print needs a short slogan, layout, ink and a Lixity mark.")
        }
        // 12 × 16 inches at 300 pixels per inch.
        let width = 3600, height = 4800, dpi = 300
        guard let bitmap = CGContext(data: nil, width: width, height: height, bitsPerComponent: 8,
                                     bytesPerRow: width * 4, space: color,
                                     bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else {
            throw PhotoError("The print canvas could not be created.")
        }
        bitmap.clear(CGRect(x: 0, y: 0, width: width, height: height))
        bitmap.interpolationQuality = .high
        let artwork = try transparentArtwork(source)
        bitmap.draw(artwork, in: fit(artwork, in: layout.artwork))
        try drawHeadline(slogan, in: layout.headline, ink: ink.color, bitmap: bitmap)
        try drawBrand(read(logo), ink: ink.color, bitmap: bitmap, center: CGPoint(x: 1800, y: 520))
        guard let image = bitmap.makeImage() else {
            throw PhotoError("The print PNG could not be created.")
        }
        if let preview = job.preview.map({ URL(fileURLWithPath: $0) }) {
            guard preview.standardizedFileURL != destination.standardizedFileURL else {
                throw PhotoError("The garment preview needs its own file.")
            }
            try writePrintPNG(shirtPreview(image, ink: ink), to: preview)
        }
        try writePrintPNG(image, to: destination, dpi: dpi)
        return ["width": width, "height": height, "dpi": dpi, "subjects": 0, "selected": 0]
    }

    private func shirtReference(_ source: CIImage, destination: URL) throws -> [String: Int] {
        let extent = canvas(source, longEdge: min(768, max(source.extent.width, source.extent.height)))
        let neutral = CIImage(color: CIColor(red: 0.54, green: 0.54, blue: 0.54)).cropped(to: extent)
        let flat = resize(source, to: extent).composited(over: neutral).cropped(to: extent)
        try context.writeJPEGRepresentation(of: flat, to: destination, colorSpace: color)
        return ["width": Int(extent.width), "height": Int(extent.height), "subjects": 0, "selected": 0]
    }

    @available(macOS 14.0, *)
    func cutout(_ source: CIImage, subject: Int, point: [Double]?) throws -> (CIImage, Int, Int) {
        let handler = VNImageRequestHandler(ciImage: source)
        let request = VNGenerateForegroundInstanceMaskRequest()
        try handler.perform([request])
        guard let result = request.results?.first, !result.allInstances.isEmpty else {
            throw PhotoError("No foreground subject found. Try a photo with a clear subject.")
        }
        let pixels = result.instanceMask
        var area = [Int: Int]()
        var picked = 0
        if CVPixelBufferGetPixelFormatType(pixels) == kCVPixelFormatType_OneComponent8 {
            CVPixelBufferLockBaseAddress(pixels, .readOnly)
            if let bytes = CVPixelBufferGetBaseAddress(pixels)?.assumingMemoryBound(to: UInt8.self) {
                let stride = CVPixelBufferGetBytesPerRow(pixels)
                let width = CVPixelBufferGetWidth(pixels), height = CVPixelBufferGetHeight(pixels)
                for y in 0..<height {
                    for x in 0..<width {
                        area[Int(bytes[y * stride + x]), default: 0] += 1
                    }
                }
                if let point, point.count == 2, point.allSatisfy({ $0.isFinite && $0 >= 0 && $0 <= 1 }) {
                    let x = min(width - 1, Int(point[0] * Double(width)))
                    let y = min(height - 1, Int(point[1] * Double(height)))
                    picked = Int(bytes[y * stride + x])
                }
            }
            CVPixelBufferUnlockBaseAddress(pixels, .readOnly)
        }
        let instances = Array(result.allInstances).sorted {
            let left = area[$0, default: 0], right = area[$1, default: 0]
            return left == right ? $0 < $1 : left > right
        }
        let index = instances.firstIndex(of: picked) ?? max(0, subject) % instances.count
        let selected = instances[index]
        let mask = CIImage(cvPixelBuffer: try result.generateScaledMaskForImage(forInstances: IndexSet(integer: selected), from: handler))
        let empty = CIImage(color: .clear).cropped(to: source.extent)
        return (source.applyingFilter("CIBlendWithMask", parameters: [
            kCIInputBackgroundImageKey: empty, kCIInputMaskImageKey: resize(mask, to: source.extent)
        ]).cropped(to: source.extent), instances.count, index)
    }

    func run(_ job: PhotoJob) throws -> [String: Int] {
        guard let destination = job.output else { throw PhotoError("The photo output path is missing.") }
        let source = try read(job.input)
        let outputURL = URL(fileURLWithPath: destination)
        let target = canvas(source, longEdge: 4096)
        var subjects = 0
        var selected = 0
        let output: CIImage
        switch job.operation {
        case "original":
            output = source
        case "cutout":
            guard #available(macOS 14.0, *) else { throw PhotoError("Subject cutouts require macOS 14 or later.") }
            let (foreground, count, index) = try cutout(source, subject: job.subject ?? 0, point: job.point)
            output = foreground
            subjects = count
            selected = index
            if let reference = job.reference {
                let extent = canvas(source, longEdge: 1280)
                let neutral = CIImage(color: CIColor(red: 0.54, green: 0.54, blue: 0.54)).cropped(to: extent)
                let flat = resize(foreground, to: extent).composited(over: neutral).cropped(to: extent)
                try context.writeJPEGRepresentation(of: flat, to: URL(fileURLWithPath: reference), colorSpace: color)
            }
        case "composite":
            guard let background = job.background else { throw PhotoError("The background render is missing.") }
            output = resize(source, to: target).composited(over: resize(try read(background), to: target)).cropped(to: target)
        case "shirt_print":
            return try shirtPrint(job, source: source, destination: outputURL)
        case "shirt_reference":
            return try shirtReference(source, destination: outputURL)
        default:
            throw PhotoError("Unknown photo processing operation.")
        }
        try context.writePNGRepresentation(of: output, to: outputURL, format: .RGBA8, colorSpace: color)
        return ["subjects": subjects, "selected": selected,
                "width": Int(output.extent.width), "height": Int(output.extent.height)]
    }
}

@_cdecl("fluxibri_photo_process")
public func photoProcess(_ id: UInt64, _ input: UnsafePointer<UInt8>, _ size: Int, _ sink: PhotoSink) {
    do {
        let job = try JSONDecoder().decode(PhotoJob.self, from: Data(bytes: input, count: size))
        let processor = PhotoProcessor()
        if job.operation == "preview" {
            guard let pixels = try terminalPreview(processor.read(job.input), context: processor.context) else {
                throw PhotoError("The photo preview could not be created.")
            }
            send(sink, id, 0, pixels)
        } else {
            let result = try processor.run(job)
            send(sink, id, 0, try JSONSerialization.data(withJSONObject: result))
        }
    } catch {
        send(sink, id, -1, Data(error.localizedDescription.utf8))
    }
}
