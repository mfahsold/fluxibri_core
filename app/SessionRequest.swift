import Darwin
import Foundation

/// One version-1 JSON-lines request to the per-user session service.
final class SessionRequest {
    private let path: String
    private let readTimeout: Int
    private let lock = NSLock()
    private var descriptor: Int32?
    private var cancelled = false

    init(path: String, readTimeout: Int = 0) {
        self.path = path
        self.readTimeout = readTimeout
    }

    func cancel() {
        lock.lock()
        defer { lock.unlock() }
        cancelled = true
        if let descriptor {
            shutdown(descriptor, SHUT_RDWR)
        }
    }

    func call(_ method: String, parameters: [String: Any] = [:],
              onOutput: (String) -> Void = { _ in }) throws -> [String: Any] {
        try request(method, parameters: parameters, onOutput: onOutput) { _ in }
    }

    func withAttachment(to sessionID: String, _ body: () throws -> Void) throws {
        _ = try request("session.attach", parameters: ["session_id": sessionID],
                        onOutput: { _ in }) { _ in try body() }
    }

    private func request(_ method: String, parameters: [String: Any],
                         onOutput: (String) -> Void,
                         onReply: ([String: Any]) throws -> Void) throws -> [String: Any] {
        var address = sockaddr_un()
        address.sun_family = sa_family_t(AF_UNIX)
        let validPath = withUnsafeMutableBytes(of: &address.sun_path) { storage in
            let bytes = path.utf8CString
            guard bytes.count <= storage.count else { return false }
            bytes.withUnsafeBytes { storage.copyBytes(from: $0) }
            return true
        }
        guard validPath else { throw POSIXError(.ENAMETOOLONG) }
        let fd = socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else { throw socketError() }
        defer { Darwin.close(fd) }

        var enabled: Int32 = 1
        guard setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &enabled,
                         socklen_t(MemoryLayout<Int32>.size)) == 0 else { throw socketError() }
        if readTimeout > 0 {
            var timeout = timeval(tv_sec: readTimeout, tv_usec: 0)
            guard setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &timeout,
                             socklen_t(MemoryLayout<timeval>.size)) == 0 else { throw socketError() }
        }
        let status = withUnsafePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                connect(fd, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        guard status == 0 else { throw socketError() }
        lock.lock()
        let wasCancelled = cancelled
        if !wasCancelled { descriptor = fd }
        lock.unlock()
        guard !wasCancelled else { throw CancellationError() }
        defer {
            lock.lock()
            descriptor = nil
            lock.unlock()
        }

        var request = try JSONSerialization.data(withJSONObject: [
            "id": 1, "method": method, "params": parameters,
        ])
        request.append(10)
        try request.withUnsafeBytes { bytes in
            var offset = 0
            while offset < bytes.count {
                let count = Darwin.write(fd, bytes.baseAddress! + offset, bytes.count - offset)
                if count < 0 && errno == EINTR { continue }
                guard count > 0 else { throw socketError() }
                offset += count
            }
        }

        var pending = Data()
        var buffer = [UInt8](repeating: 0, count: 8192)
        while true {
            let count = buffer.withUnsafeMutableBytes { Darwin.read(fd, $0.baseAddress, $0.count) }
            if count < 0 && errno == EINTR { continue }
            guard count > 0 else { throw count == 0 ? SessionRequestError.closed : socketError() }
            pending.append(contentsOf: buffer.prefix(count))
            while let newline = pending.firstIndex(of: 10) {
                let line = Data(pending[..<newline])
                pending.removeSubrange(...newline)
                guard let response = try JSONSerialization.jsonObject(with: line) as? [String: Any],
                      response["id"] as? Int == 1 else { throw SessionRequestError.invalidReply }
                if response["event"] as? String == "ask.output", let chunk = response["text"] as? String {
                    onOutput(chunk)
                    continue
                }
                if response["ok"] as? Bool == true, let result = response["result"] as? [String: Any] {
                    try onReply(result)
                    return result
                }
                let error = response["error"] as? [String: Any]
                throw SessionRequestError.rejected(error?["message"] as? String)
            }
        }
    }

    private func socketError() -> POSIXError {
        POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO)
    }
}

private enum SessionRequestError: LocalizedError {
    case closed, invalidReply, rejected(String?)

    var errorDescription: String? {
        switch self {
        case .closed: return "The session service closed the connection."
        case .invalidReply: return "The session service returned an invalid reply."
        case .rejected(let message): return message ?? "The session service rejected this request."
        }
    }
}
