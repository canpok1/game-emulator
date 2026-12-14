package gb

import "testing"

// cgbWrite は addr に v を書く操作（テスト用）。
type cgbWrite struct {
	addr uint16
	v    byte
}

func TestBusCGBRegisters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		model  model // 0 なら白黒の GB
		writes []cgbWrite
		addr   uint16
		want   byte
	}{
		{name: "when WBK is written, read back only bits 0-2", model: modelCGB, writes: []cgbWrite{{wbkAddr, 0x0D}}, addr: wbkAddr, want: 0xFD},
		{name: "when VBK is written, read back only bit 0", model: modelCGB, writes: []cgbWrite{{vbkAddr, 0x03}}, addr: vbkAddr, want: 0xFF},
		{name: "when RP is written, keep writable bits and read bit 1 as no signal", model: modelCGB, writes: []cgbWrite{{rpAddr, 0x00}}, addr: rpAddr, want: 0x3E},
		{name: "when RP is written all ones, read $FF", model: modelCGB, writes: []cgbWrite{{rpAddr, 0xFF}}, addr: rpAddr, want: 0xFF},
		{name: "when OPRI is written, read back only bit 0", model: modelCGB, writes: []cgbWrite{{opriAddr, 0xFE}}, addr: opriAddr, want: 0xFE},
		{name: "when $FF72 is written, read back all bits", model: modelCGB, writes: []cgbWrite{{ff72Addr, 0x5A}}, addr: ff72Addr, want: 0x5A},
		{name: "when $FF74 is written, read back all bits", model: modelCGB, writes: []cgbWrite{{ff74Addr, 0xA5}}, addr: ff74Addr, want: 0xA5},
		{name: "when $FF75 is written, read back only bits 4-6", model: modelCGB, writes: []cgbWrite{{ff75Addr, 0x8F}}, addr: ff75Addr, want: 0x8F},
		{name: "when $FF75 bits 4-6 are written, read them back", model: modelCGB, writes: []cgbWrite{{ff75Addr, 0x50}}, addr: ff75Addr, want: 0xDF},
		{name: "when GBC power is on, OPRI is $FE", model: modelCGB, addr: opriAddr, want: 0xFE},
		{name: "when GBC power is on, $FF72 is $00", model: modelCGB, addr: ff72Addr, want: 0x00},
		{name: "when GBC power is on, $FF75 is $8F", model: modelCGB, addr: ff75Addr, want: 0x8F},
		{name: "when sound is off, PCM12 is $00", model: modelCGB, addr: pcm12Addr, want: 0x00},
		{name: "when PCM34 is written, ignore it", model: modelCGB, writes: []cgbWrite{{pcm34Addr, 0xFF}}, addr: pcm34Addr, want: 0x00},
		{name: "when DMG writes WBK, read open bus", writes: []cgbWrite{{wbkAddr, 0x02}}, addr: wbkAddr, want: 0xFF},
		{name: "when DMG writes $FF72, read open bus", writes: []cgbWrite{{ff72Addr, 0x00}}, addr: ff72Addr, want: 0xFF},
		{name: "when DMG reads PCM12, read open bus", addr: pcm12Addr, want: 0xFF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			for _, w := range tt.writes {
				b.write(w.addr, w.v)
			}
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

func TestBusWRAMBank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		model  model // 0 なら白黒の GB
		writes []cgbWrite
		addr   uint16
		want   byte
	}{
		{name: "when WBK is 0, $D000 is bank 1", model: modelCGB, writes: []cgbWrite{{wbkAddr, 1}, {0xD000, 0x11}, {wbkAddr, 0}}, addr: 0xD000, want: 0x11},
		{name: "when WBK is 2, $D000 is bank 2", model: modelCGB, writes: []cgbWrite{{wbkAddr, 2}, {0xD000, 0x22}, {wbkAddr, 1}, {0xD000, 0x11}, {wbkAddr, 2}}, addr: 0xD000, want: 0x22},
		{name: "when WBK is 7, $DFFF is the end of bank 7", model: modelCGB, writes: []cgbWrite{{wbkAddr, 7}, {0xDFFF, 0x77}, {wbkAddr, 1}, {wbkAddr, 7}}, addr: 0xDFFF, want: 0x77},
		{name: "when bank 7 is written, bank 1 does not change", model: modelCGB, writes: []cgbWrite{{wbkAddr, 7}, {0xDFFF, 0x77}, {wbkAddr, 1}}, addr: 0xDFFF, want: 0x00},
		{name: "when WBK upper bits are written, select bank by bits 0-2", model: modelCGB, writes: []cgbWrite{{wbkAddr, 2}, {0xD000, 0x22}, {wbkAddr, 1}, {wbkAddr, 0xFA}}, addr: 0xD000, want: 0x22},
		{name: "when WBK changes, $C000 stays bank 0", model: modelCGB, writes: []cgbWrite{{0xC000, 0x99}, {wbkAddr, 5}}, addr: 0xC000, want: 0x99},
		{name: "when echo RAM is read, follow WBK", model: modelCGB, writes: []cgbWrite{{wbkAddr, 3}, {0xD123, 0x33}}, addr: 0xF123, want: 0x33},
		{name: "when DMG writes WBK, $D000 stays bank 1", writes: []cgbWrite{{0xD000, 0x11}, {wbkAddr, 2}}, addr: 0xD000, want: 0x11},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			for _, w := range tt.writes {
				b.write(w.addr, w.v)
			}
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

func TestBusVRAMBank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		model     model // 0 なら白黒の GB
		writes    []cgbWrite
		addr      uint16
		want      byte
		wantBank1 byte // ppu.vram のバンク 1 の同じ位置の値
	}{
		{name: "when VBK is 1, write to bank 1", model: modelCGB, writes: []cgbWrite{{vbkAddr, 1}, {0x8010, 0xAB}}, addr: 0x8010, want: 0xAB, wantBank1: 0xAB},
		{name: "when VBK is back to 0, read bank 0", model: modelCGB, writes: []cgbWrite{{vbkAddr, 1}, {0x9FFF, 0xAB}, {vbkAddr, 0}}, addr: 0x9FFF, want: 0x00, wantBank1: 0xAB},
		{name: "when DMG writes VBK, stay bank 0", writes: []cgbWrite{{vbkAddr, 1}, {0x8010, 0xAB}}, addr: 0x8010, want: 0xAB, wantBank1: 0x00},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			for _, w := range tt.writes {
				b.write(w.addr, w.v)
			}
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
			if got := b.ppu.vram[vramBankSize+int(tt.addr-vramStart)]; got != tt.wantBank1 {
				t.Errorf("wrong bank 1 value\nwant:%#02x\ngot :%#02x", tt.wantBank1, got)
			}
		})
	}
}

func TestBusPCM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint16
		want byte
	}{
		{name: "when channels are sounding, PCM12 has CH1 in low and CH2 in high bits", addr: pcm12Addr, want: 0x53},
		{name: "when channels are sounding, PCM34 has CH3 in low and CH4 in high bits", addr: pcm34Addr, want: 0x97},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelCGB)
			// デューティ 50% の最後のステップ（1 を出す）で、出力がそのまま音量になる
			b.apu.ch1.silent, b.apu.ch2.silent = false, false
			b.apu.ch1.active, b.apu.ch1.duty, b.apu.ch1.step, b.apu.ch1.envelope.volume = true, 2, 7, 3
			b.apu.ch2.active, b.apu.ch2.duty, b.apu.ch2.step, b.apu.ch2.envelope.volume = true, 2, 7, 5
			b.apu.ch3.active, b.apu.ch3.sample, b.apu.ch3.level = true, 7, 1 // 音量 100%
			b.apu.ch4.active, b.apu.ch4.out, b.apu.ch4.envelope.volume = true, 1, 9
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}
