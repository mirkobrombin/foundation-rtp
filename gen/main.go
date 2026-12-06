// gen checks the rtp package against pion/rtp and pion/rtcp.
//
//	go run . > ../testdata/vectors.txt
//	go run . check < report
//
// The first writes access units and RTCP packets; the second reassembles
// the packets the tests wrote with pion's H.264 depacketizer and reads
// their sender reports with pion/rtcp.
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"strings"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
)

func unit(seed int64, sizes ...int) []byte {
	random := rand.New(rand.NewSource(seed))
	var out []byte
	for i, size := range sizes {
		if i%2 == 0 {
			out = append(out, 0, 0, 0, 1)
		} else {
			out = append(out, 0, 0, 1)
		}
		nal := make([]byte, size)
		random.Read(nal)
		nal[0] = byte(0x60 | (5 + i%3))
		for k := 1; k+2 < len(nal); k++ {
			if nal[k] == 0 && nal[k+1] == 0 {
				nal[k+1] = 1
			}
		}
		out = append(out, nal...)
	}
	return out
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "check" {
		check()
		return
	}
	units := [][]byte{
		unit(1, 20, 8, 900),
		unit(2, 5000),
		unit(3, 1188, 1189, 1190, 2400),
	}
	for _, u := range units {
		fmt.Printf("unit %s\n", hex.EncodeToString(u))
	}
	packets := []rtcp.Packet{
		&rtcp.PictureLossIndication{SenderSSRC: 1, MediaSSRC: 0x5eed1e55},
		&rtcp.FullIntraRequest{SenderSSRC: 1, MediaSSRC: 0x5eed1e55, FIR: []rtcp.FIREntry{{SSRC: 7}, {SSRC: 0x5eed1e55, SequenceNumber: 3}}},
		&rtcp.TransportLayerNack{SenderSSRC: 1, MediaSSRC: 0x5eed1e55, Nacks: []rtcp.NackPair{{PacketID: 100, LostPackets: 0b101}, {PacketID: 300}}},
		&rtcp.ReceiverReport{SSRC: 1, Reports: []rtcp.ReceptionReport{{SSRC: 9, FractionLost: 200, Jitter: 9999}, {SSRC: 0x5eed1e55, FractionLost: 26, Jitter: 120}}},
		&rtcp.PictureLossIndication{SenderSSRC: 1, MediaSSRC: 42},
	}
	expected := []string{"true 0 0 0", "true 0 0 0", "false 4 0 0", "false 0 26 120", "false 0 0 0"}
	for i, packet := range packets {
		raw, err := packet.Marshal()
		if err != nil {
			panic(err)
		}
		fmt.Printf("feedback %s %s\n", hex.EncodeToString(raw), expected[i])
	}
	compound, err := rtcp.Marshal(packets[3:5])
	if err != nil {
		panic(err)
	}
	fmt.Printf("feedback %s false 0 26 120\n", hex.EncodeToString(compound))
}

func check() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 1<<22), 1<<22)
	failed := 0
	report := func(name string, ok bool) {
		fmt.Println(name, ok)
		if !ok {
			failed++
		}
	}
	var units [][]byte
	data, _ := os.ReadFile("../testdata/vectors.txt")
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "unit ") {
			u, _ := hex.DecodeString(line[5:])
			units = append(units, u)
		}
	}
	for scanner.Scan() {
		f := strings.Fields(scanner.Text())
		switch f[0] {
		case "packets":
			index := 0
			fmt.Sscan(f[1], &index)
			var depacketizer codecs.H264Packet
			var out []byte
			ok := true
			for k, text := range f[2:] {
				raw, _ := hex.DecodeString(text)
				var packet rtp.Packet
				if err := packet.Unmarshal(raw); err != nil || len(raw) > 1200 {
					ok = false
					break
				}
				ok = ok && packet.PayloadType == 96 && packet.SSRC == 0x5eed1e55 && packet.Marker == (k == len(f)-3)
				payload, err := depacketizer.Unmarshal(packet.Payload)
				if err != nil {
					ok = false
					break
				}
				out = append(out, payload...)
			}
			report(fmt.Sprintf("unit %d", index), ok && bytes.Equal(normalized(out), normalized(units[index])))
		case "transport":
			stream, _ := hex.DecodeString(f[1])
			var out []byte
			ok := len(f) == 5
			for _, text := range f[2:] {
				raw, _ := hex.DecodeString(text)
				var packet rtp.Packet
				if err := packet.Unmarshal(raw); err != nil {
					ok = false
					break
				}
				ok = ok && packet.PayloadType == 33 && !packet.Marker && packet.Timestamp == 4 && len(packet.Payload)%188 == 0 && len(packet.Payload) <= 7*188
				out = append(out, packet.Payload...)
			}
			report("transport", ok && bytes.Equal(out, stream))
		case "report":
			raw, _ := hex.DecodeString(f[1])
			packets, err := rtcp.Unmarshal(raw)
			ok := err == nil && len(packets) == 1
			if ok {
				sr, isSR := packets[0].(*rtcp.SenderReport)
				ok = isSR && sr.SSRC == 0x5eed1e55 && sr.NTPTime == 0xe123456789abcdef && sr.RTPTime == 90000 && sr.PacketCount == 12 && sr.OctetCount == 3456
			}
			report("sender report", ok)
		}
	}
	if failed > 0 {
		os.Exit(1)
	}
}

func normalized(stream []byte) []byte {
	return bytes.ReplaceAll(stream, []byte{0, 0, 0, 1}, []byte{0, 0, 1})
}
