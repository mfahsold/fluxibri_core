import Darwin
import Foundation

@main
struct ProtocolTest {
    static func main() throws {
        exerciseOpcodesAndFraming()
        try exerciseInterruptDecodeAndStatus()
        try exerciseSocketRoundTrip()
        exerciseAudioSendQueueBoundedDropOldest()
        try exerciseNonBlockingAudioBackpressureAndInterruptOrdering()
        exerciseStartPreferences()
        exerciseEffectiveTurnDetector()
        exerciseDiagnosticsEnglish()
        print("protocol ok: INTERRUPT (0x05) framing, async bounded audio writer & backpressure, JSON/empty round-trip, STATUS turn_commit/interrupted dispatch, HELLO turn_detector fail-closed, English diagnostics")
    }

    private static func exerciseOpcodesAndFraming() {
        precondition(Message.audio.rawValue == 0x01)
        precondition(Message.start.rawValue == 0x02)
        precondition(Message.prepare.rawValue == 0x03)
        precondition(Message.utterance.rawValue == 0x04)
        precondition(Message.interrupt.rawValue == 0x05)
        precondition(Message.status.rawValue == 0x18)

        let emptyFrame = encodeMessage(.interrupt)
        precondition(emptyFrame == [0x05, 0, 0, 0, 0], "Empty INTERRUPT frame must use 5-byte header")
        let decodedEmpty = try! decodeMessage(emptyFrame)
        precondition(decodedEmpty.kind == Message.interrupt.rawValue && decodedEmpty.payload.isEmpty)

        let jsonBytes = Array(#"{"reason":"atd_barge_in"}"#.utf8)
        let jsonFrame = encodeMessage(.interrupt, payload: jsonBytes)
        precondition(jsonFrame[0] == 0x05)
        precondition(jsonFrame.count == 5 + jsonBytes.count)
        let decodedJSONFrame = try! decodeMessage(jsonFrame)
        precondition(decodedJSONFrame.kind == 0x05 && decodedJSONFrame.payload == jsonBytes)

        // Truncated header and payload-length mismatch must fail closed.
        precondition((try? decodeMessage([0x05, 1, 0, 0])) == nil)
        precondition((try? decodeMessage([0x05, 4, 0, 0, 0, 0x7B])) == nil)
    }

    private static func exerciseInterruptDecodeAndStatus() throws {
        let empty = try decodeInterrupt([])
        precondition(empty.reason == nil && empty.rawJSON.isEmpty && empty.body.isEmpty)

        let withReason = try decodeInterrupt(Array(#"{"reason":"atd_barge_in"}"#.utf8))
        precondition(withReason.reason == "atd_barge_in")

        let emptyObject = try decodeInterrupt(Array("{}".utf8))
        precondition(emptyObject.reason == nil && emptyObject.rawJSON == "{}")

        precondition((try? decodeInterrupt(Array("not-json".utf8))) == nil)
        precondition((try? decodeInterrupt(Array("[1,2,3]".utf8))) == nil)

        // Incoming INTERRUPT decoding
        let incomingInterrupt = try decodeVoiceIncoming(
            kind: Message.interrupt.rawValue,
            payload: Array(#"{"reason":"user_barge_in"}"#.utf8)
        )
        guard case .interrupt(let parsed) = incomingInterrupt, parsed.reason == "user_barge_in" else {
            preconditionFailure("Expected .interrupt with reason")
        }

        // STATUS with `state: "turn_commit"` (and with both `stage` + `state`)
        let commitStateOnly = try decodeVoiceIncoming(
            kind: Message.status.rawValue,
            payload: Array(#"{"state":"turn_commit"}"#.utf8)
        )
        guard case .status(let s1) = commitStateOnly, s1.turnCommit, !s1.done, !s1.isInterrupted else {
            preconditionFailure("Expected turn_commit status from state key")
        }

        let commitDual = try decodeVoiceIncoming(
            kind: Message.status.rawValue,
            payload: Array(#"{"stage":"turn_commit","state":"turn_commit"}"#.utf8)
        )
        guard case .status(let s2) = commitDual, s2.turnCommit, !s2.done else {
            preconditionFailure("Expected turn_commit status from stage+state keys")
        }

        // STATUS interrupted done vs normal done
        let interruptedDone = try decodeVoiceIncoming(
            kind: Message.status.rawValue,
            payload: Array(#"{"stage":"done","state":"done","interrupted":true}"#.utf8)
        )
        guard case .status(let s3) = interruptedDone, s3.done, s3.isInterrupted else {
            preconditionFailure("Expected interrupted done status")
        }

        let normalDone = try decodeVoiceIncoming(
            kind: Message.status.rawValue,
            payload: Array(#"{"stage":"done"}"#.utf8)
        )
        guard case .status(let s4) = normalDone, s4.done, !s4.isInterrupted, !s4.turnCommit else {
            preconditionFailure("Normal done status must stay backward-compatible")
        }
    }

    private static func exerciseSocketRoundTrip() throws {
        var fds: [Int32] = [-1, -1]
        precondition(socketpair(AF_UNIX, SOCK_STREAM, 0, &fds) == 0, "socketpair must succeed")
        let client = Connection(fd: fds[0])
        let peer = Connection(fd: fds[1])
        defer {
            client.close()
            peer.close()
        }

        var interruptReasons: [String] = []
        var turnCommits = 0
        var interruptedStatuses = 0
        peer.onInterrupt = { interruptReasons.append($0.reason ?? "<empty>") }
        peer.onTurnCommit = { _ in turnCommits += 1 }
        peer.onInterrupted = { _ in interruptedStatuses += 1 }

        // 1. INTERRUPT with JSON reason
        try client.sendInterrupt(reason: "atd_barge_in")
        guard let msg1 = try voiceNext(peer), case .interrupt(let i1) = msg1 else {
            preconditionFailure("Expected INTERRUPT frame over Unix socket")
        }
        precondition(i1.reason == "atd_barge_in")
        precondition(interruptReasons == ["atd_barge_in"])

        // 2. INTERRUPT with empty payload
        try client.sendInterrupt()
        guard let msg2 = try voiceNext(peer), case .interrupt(let i2) = msg2 else {
            preconditionFailure("Expected empty INTERRUPT frame over Unix socket")
        }
        precondition(i2.reason == nil && i2.rawJSON.isEmpty)
        precondition(interruptReasons == ["atd_barge_in", "<empty>"])

        // 3. STATUS turn_commit callback dispatch
        try client.sendJSON(.status, ["state": "turn_commit"])
        guard let msg3 = try voiceNext(peer), case .status(let st1) = msg3 else {
            preconditionFailure("Expected STATUS turn_commit")
        }
        precondition(st1.turnCommit && turnCommits == 1)

        // 4. STATUS done + interrupted callback dispatch
        try client.sendJSON(.status, ["stage": "done", "state": "done", "interrupted": true])
        guard let msg4 = try voiceNext(peer), case .status(let st2) = msg4 else {
            preconditionFailure("Expected STATUS done interrupted")
        }
        precondition(st2.done && st2.isInterrupted && interruptedStatuses == 1)

        // 5. Exact 10,240-byte AUDIO (0x01) turn chunk round-trip
        peer.setReadTimeout(seconds: 5)
        let chunk = [UInt8](repeating: 0x3C, count: TurnChunker.chunkBytes)
        let group = DispatchGroup()
        group.enter()
        DispatchQueue.global().async {
            client.sendAudioChunk(chunk)
            group.leave()
        }
        guard let (kind, payload) = peer.readMessage() else {
            preconditionFailure("Expected AUDIO turn chunk")
        }
        group.wait()
        precondition(kind == Message.audio.rawValue && payload.count == 10_240 && payload == chunk)
    }

    private static func exerciseStartPreferences() {
        let baseline = voiceStartPreferences(halfDuplex: true, answerPreviews: false)
        precondition(baseline["speak_first"] as? Bool == false)
        precondition(baseline["turn_detector"] == nil && baseline["aec"] == nil,
                     "Default DSP/no-AEC START preferences must stay backward-compatible")

        let optIn = voiceStartPreferences(
            halfDuplex: true, answerPreviews: true,
            turnDetector: .atdNano, useAEC: true
        )
        precondition(optIn["turn_detector"] as? String == "atd_nano")
        precondition(optIn["aec"] as? Bool == true)
    }

    private static func exerciseEffectiveTurnDetector() {
        // Server confirms requested backend.
        precondition(effectiveTurnDetector(
            hello: ["turn_detector": "smart_turn_v3"], requested: .smartTurnV3) == .smartTurnV3)
        precondition(effectiveTurnDetector(
            hello: ["turn_detector": "atd_nano"], requested: .atdNano) == .atdNano)

        // Server fallback to "dsp" overrides client opt-in so audio stays muted during playback.
        precondition(effectiveTurnDetector(
            hello: ["turn_detector": "dsp"], requested: .atdNano) == .dsp)
        precondition(effectiveTurnDetector(
            hello: ["turn_detector": "dsp"], requested: .smartTurnV3) == .dsp)

        // Server omitting "turn_detector" MUST fail closed to .dsp to prevent 16 kHz/48 kHz mismatch.
        precondition(effectiveTurnDetector(
            hello: ["frame_samples": 4800, "step_ms": 100.0], requested: .smartTurnV3) == .dsp)
        precondition(effectiveTurnDetector(
            hello: ["frame_samples": 4800, "step_ms": 100.0], requested: .atdNano) == .dsp)

        // Unknown or non-string server value fails closed to .dsp.
        precondition(effectiveTurnDetector(
            hello: ["turn_detector": "unknown_backend"], requested: .atdNano) == .dsp)
        precondition(effectiveTurnDetector(
            hello: ["turn_detector": 42], requested: .atdNano) == .dsp)
    }

    private static func exerciseAudioSendQueueBoundedDropOldest() {
        let queue = AudioSendQueue(maxChunks: 3, maxBytes: 10)
        precondition(queue.enqueue([1, 2, 3, 4]))
        precondition(queue.enqueue([5, 6, 7, 8]))
        precondition(queue.pendingChunks == 2 && queue.pendingBytes == 8 && queue.droppedChunks == 0)

        // Exceeds byte budget (8 + 4 > 10): drops oldest chunk [1,2,3,4].
        precondition(queue.enqueue([9, 10, 11, 12]))
        precondition(queue.pendingChunks == 2 && queue.pendingBytes == 8 && queue.droppedChunks == 1)
        precondition(queue.dequeue() == [5, 6, 7, 8])
        precondition(queue.dequeue() == [9, 10, 11, 12])
        precondition(queue.dequeue() == nil)

        // Exceeds chunk count limit (maxChunks = 3): drops oldest.
        precondition(queue.enqueue([1]))
        precondition(queue.enqueue([2]))
        precondition(queue.enqueue([3]))
        precondition(queue.enqueue([4]))
        precondition(queue.pendingChunks == 3 && queue.droppedChunks == 2)
        precondition(queue.dequeue() == [2])
        precondition(queue.dequeue() == [3])
        precondition(queue.dequeue() == [4])
        precondition(queue.dequeue() == nil)

        // Closed queue refuses new chunks and drains empty.
        precondition(queue.enqueue([42]))
        queue.close()
        precondition(queue.pendingChunks == 0 && queue.dequeue() == nil)
        precondition(!queue.enqueue([99]))
    }

    private static func exerciseNonBlockingAudioBackpressureAndInterruptOrdering() throws {
        // 1. Audio chunks followed by INTERRUPT preserve atomic framing and FIFO order.
        var orderFds: [Int32] = [-1, -1]
        precondition(socketpair(AF_UNIX, SOCK_STREAM, 0, &orderFds) == 0)
        let sender = Connection(fd: orderFds[0])
        let receiver = Connection(fd: orderFds[1])
        defer {
            sender.close()
            receiver.close()
        }
        receiver.setReadTimeout(seconds: 5)

        let chunkA = [UInt8](repeating: 0x11, count: TurnChunker.chunkBytes)
        let chunkB = [UInt8](repeating: 0x22, count: TurnChunker.chunkBytes)
        sender.sendAudioChunk(chunkA)
        sender.sendAudioChunk(chunkB)

        let interruptDone = DispatchGroup()
        interruptDone.enter()
        var interruptError: Error?
        DispatchQueue.global().async {
            do {
                try sender.sendInterrupt(reason: "atd_barge_in")
            } catch {
                interruptError = error
            }
            interruptDone.leave()
        }

        guard let (k1, p1) = receiver.readMessage(),
              let (k2, p2) = receiver.readMessage(),
              let (k3, p3) = receiver.readMessage() else {
            preconditionFailure("Expected 2 AUDIO frames followed by INTERRUPT")
        }
        interruptDone.wait()
        precondition(interruptError == nil)
        precondition(k1 == Message.audio.rawValue && p1 == chunkA)
        precondition(k2 == Message.audio.rawValue && p2 == chunkB)
        precondition(k3 == Message.interrupt.rawValue)
        let parsedInterrupt = try decodeInterrupt(p3)
        precondition(parsedInterrupt.reason == "atd_barge_in")

        // 2. Stalled peer: pumping >2 MiB of audio chunks never blocks the RT caller
        //    and evicts oldest chunks instead of growing unboundedly.
        var stallFds: [Int32] = [-1, -1]
        precondition(socketpair(AF_UNIX, SOCK_STREAM, 0, &stallFds) == 0)
        let stalledClient = Connection(fd: stallFds[0], maxAudioChunks: 8, maxAudioBytes: 8 * TurnChunker.chunkBytes)
        let silentPeer = Connection(fd: stallFds[1])
        let bigChunk = [UInt8](repeating: 0x5A, count: TurnChunker.chunkBytes)
        let started = now()
        for _ in 0..<250 {
            stalledClient.sendAudioChunk(bigChunk)
        }
        let elapsed = now() - started
        precondition(elapsed < 1.0, "sendAudioChunk must never block on a stalled socket (took \(elapsed)s)")
        precondition(stalledClient.droppedAudioChunks > 0, "Bounded audio ring buffer must drop oldest chunks under backpressure")
        stalledClient.close()
        silentPeer.close()
    }

    private static func exerciseDiagnosticsEnglish() {
        let defaultLine = errorLine([:])
        precondition(defaultLine == "⚠ ERROR [server_error]: Unknown server error",
                     "Unexpected default error line: \(defaultLine)")
        precondition(!defaultLine.contains("FEHLER") && !defaultLine.contains("Unbekannter"))
        let customLine = errorLine(["code": "power_busy", "message": "Voice slot busy"])
        precondition(customLine == "⚠ ERROR [power_busy]: Voice slot busy")
    }
}
