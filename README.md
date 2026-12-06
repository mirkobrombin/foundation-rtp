# rtp

RTP for a video sender, for Foundation programs.

- `NewPacketizer` starts a stream. `Packetizer.H264` splits an access unit in Annex B form into
  packets (RFC 6184, packetization mode 1): a NAL unit that fits travels whole, a larger one in
  FU-A fragments, and the last packet carries the marker bit. Sequence numbers wrap at 65535.
- `Packetizer.Transport` splits MPEG transport stream packets into packets (RFC 2250, payload
  type 33): whole 188-byte packets, as many as the MTU holds and seven at most, as Wi-Fi Display
  receivers expect.
- `SenderReport` writes an RTCP sender report.
- `ReadFeedback` reads an RTCP compound packet for one stream: PLI and FIR as a key-frame
  request, generic NACKs as a count of lost packets, and receiver reports as fraction lost and
  jitter.

## Use

```
dependency rtp ^0.1.0 registry foundation
```

```foundation
import rtp
import std.bytes

fn packets(unit bytes.Bytes, timestamp u64) Result<own rtp.Packets, String> {
    const made = rtp.NewPacketizer(96, 1592598101, 0, 1200) else reason {
        return .Err(reason)
    }
    var packetizer = made
    packetizer.H264(unit, timestamp)
}
```

The tests check against pion/rtp and pion/rtcp. `gen/` writes access units and feedback with
`go run . > ../testdata/vectors.txt`. With `RTP_REPORT` set, the tests write their packets, and
`go run . check < report` puts them back together with pion's H.264 depacketizer.

## License

MIT OR Apache-2.0.
