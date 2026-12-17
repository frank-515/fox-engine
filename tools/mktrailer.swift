// mktrailer encodes a folder of raw RGBA frames into an H.264 mp4.
//
// Why Swift and not ffmpeg: the repo has no video dependency, and adding one to
// cut a thirty-second promo is a bad trade for a project that builds with `go
// build ./...`. macOS already ships AVFoundation, so the encoder is forty lines of
// system API and one file in tools/.
//
// Usage:
//
//	swift tools/mktrailer.swift <frame-dir> <out.mp4> [scale] [bitrate]
//
// The frame directory is what `ember -movie <dir>` writes: frames.rgba (concatenated
// RGBA8, w*h*4 bytes each) and frames.json ({w,h,fps,frames}).
//
// The upscale is nearest-neighbour on purpose: the canvas is 480x270 pixel art, and
// a bilinear blow-up would turn every 2-pixel eye into a grey smear.

import AVFoundation
import CoreGraphics
import CoreVideo
import Foundation

func die(_ msg: String) -> Never {
    FileHandle.standardError.write((msg + "\n").data(using: .utf8)!)
    exit(1)
}

func readJSON(_ path: String) -> [String: Any] {
    guard let data = FileManager.default.contents(atPath: path),
          let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
    else { die("mktrailer: cannot read \(path)") }
    return obj
}

let args = CommandLine.arguments
if args.count < 3 {
    die("usage: mktrailer <frame-dir> <out.mp4> [scale] [bitrate]")
}
let dir = args[1]
let out = args[2]
let scale = args.count > 3 ? (Int(args[3]) ?? 4) : 4
let bitrate = args.count > 4 ? (Int(args[4]) ?? 12_000_000) : 12_000_000

let meta = readJSON(dir + "/frames.json")
let sw = meta["w"] as? Int ?? 480
let sh = meta["h"] as? Int ?? 270
let fps = meta["fps"] as? Int ?? 30
let count = meta["frames"] as? Int ?? 0
if count == 0 { die("mktrailer: no frames") }

let dw = sw * scale
let dh = sh * scale

guard let input = FileHandle(forReadingAtPath: dir + "/frames.rgba") else {
    die("mktrailer: cannot open frames.rgba")
}

let fm = FileManager.default
if fm.fileExists(atPath: out) { try? fm.removeItem(atPath: out) }

let url = URL(fileURLWithPath: out)
guard let writer = try? AVAssetWriter(outputURL: url, fileType: .mp4) else {
    die("mktrailer: cannot create writer")
}
let settings: [String: Any] = [
    AVVideoCodecKey: AVVideoCodecType.h264,
    AVVideoWidthKey: dw,
    AVVideoHeightKey: dh,
    AVVideoCompressionPropertiesKey: [
        AVVideoAverageBitRateKey: bitrate,
        AVVideoMaxKeyFrameIntervalKey: fps,
        AVVideoProfileLevelKey: AVVideoProfileLevelH264HighAutoLevel,
    ],
]
let inDesc = AVAssetWriterInput(mediaType: .video, outputSettings: settings)
inDesc.expectsMediaDataInRealTime = false
let attrs: [String: Any] = [
    kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32BGRA,
    kCVPixelBufferWidthKey as String: dw,
    kCVPixelBufferHeightKey as String: dh,
    kCVPixelBufferMetalCompatibilityKey as String: true,
]
let adaptor = AVAssetWriterInputPixelBufferAdaptor(
    assetWriterInput: inDesc, sourcePixelBufferAttributes: attrs)
writer.add(inDesc)
guard writer.startWriting() else {
    die("mktrailer: startWriting failed: \(writer.error?.localizedDescription ?? "?")")
}
writer.startSession(atSourceTime: .zero)

let srcLen = sw * sh * 4
var frame = [UInt8](repeating: 0, count: srcLen)

for i in 0..<count {
    let chunk = input.readData(ofLength: srcLen)
    if chunk.count != srcLen { die("mktrailer: short read at frame \(i)") }
    chunk.copyBytes(to: &frame, count: srcLen)

    var pbOut: CVPixelBuffer?
    guard let pool = adaptor.pixelBufferPool,
          CVPixelBufferPoolCreatePixelBuffer(nil, pool, &pbOut) == kCVReturnSuccess,
          let pb = pbOut
    else { die("mktrailer: no pixel buffer for frame \(i)") }

    CVPixelBufferLockBaseAddress(pb, [])
    let base = CVPixelBufferGetBaseAddress(pb)!.assumingMemoryBound(to: UInt8.self)
    let stride = CVPixelBufferGetBytesPerRow(pb)
    frame.withUnsafeBufferPointer { src in
        for y in 0..<sh {
            let srow = y * sw * 4
            // One source row becomes `scale` destination rows; each pixel becomes
            // `scale` pixels. Nearest-neighbour, written row-major into BGRA.
            for sub in 0..<scale {
                let drow = (y * scale + sub) * stride
                var d = drow
                for x in 0..<sw {
                    let s = srow + x * 4
                    let r = src[s], g = src[s + 1], b = src[s + 2], a = src[s + 3]
                    for _ in 0..<scale {
                        base[d] = b
                        base[d + 1] = g
                        base[d + 2] = r
                        base[d + 3] = a
                        d += 4
                    }
                }
            }
        }
    }
    CVPixelBufferUnlockBaseAddress(pb, [])

    let pts = CMTime(value: CMTimeValue(i), timescale: CMTimeScale(fps))
    while !inDesc.isReadyForMoreMediaData { usleep(2000) }
    if !adaptor.append(pb, withPresentationTime: pts) {
        die("mktrailer: append failed at frame \(i): \(writer.error?.localizedDescription ?? "?")")
    }
    if i % 60 == 0 {
        FileHandle.standardError.write("mktrailer: \(i)/\(count)\r".data(using: .utf8)!)
    }
}

inDesc.markAsFinished()
let done = DispatchSemaphore(value: 0)
writer.finishWriting { done.signal() }
done.wait()
if writer.status != .completed {
    die("mktrailer: finish failed: \(writer.error?.localizedDescription ?? "?")")
}
print("mktrailer: \(out) \(dw)x\(dh) \(count) frames @ \(fps) fps")
