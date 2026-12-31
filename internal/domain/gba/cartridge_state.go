package gba

import (
	"bytes"
	"errors"
	"fmt"
)

// errCartridgeState は、いま差しているカートリッジと違う種類のセーブの状態を読もうとしたときのエラー。
var errCartridgeState = errors.New("state is for another type of save memory")

// cartridgeState はカートリッジの状態。Save はセーブの中身（無ければ空）で、Flash・EEPROM はその種類のときだけある。
type cartridgeState struct {
	Save   hexBytes     `json:"save"`
	Flash  *flashStatus `json:"flash,omitempty"`
	EEPROM *eepromState `json:"eeprom,omitempty"`
}

// flashStatus は Flash の、中身のほかの状態。
type flashStatus struct {
	State   flashState `json:"state"`
	Erasing bool       `json:"erasing"`
	ShowID  bool       `json:"show_id"`
	Bank    uint32     `json:"bank"`
}

// eepromState は EEPROM の、中身のほかの状態。
type eepromState struct {
	Sized     bool     `json:"sized"`
	Request   hexBytes `json:"request"`
	Left      int      `json:"left"`
	Reply     uint64   `json:"reply"`
	ReplyLeft int      `json:"reply_left"`
}

// powerOnCopy は、同じ ROM で、セーブに何も書いていないカートリッジを返す。
func (c *cartridge) powerOnCopy() *cartridge {
	n := &cartridge{rom: c.rom}
	n.attachSave()
	return n
}

func (c *cartridge) state() cartridgeState {
	var s cartridgeState
	if m := c.battery(); m != nil {
		s.Save = m.data
	}
	if f, ok := c.save.(*flash); ok {
		s.Flash = &flashStatus{State: f.state, Erasing: f.erasing, ShowID: f.showID, Bank: f.bank}
	}
	if e := c.eeprom; e != nil {
		s.EEPROM = &eepromState{Sized: e.sized, Request: e.request, Left: e.left, Reply: e.reply, ReplyLeft: e.replyLeft}
	}
	return s
}

// validate は、カートリッジ c の状態として使えるかを確かめる。
func (s *cartridgeState) validate(c *cartridge) error {
	f, isFlash := c.save.(*flash)
	if (s.Flash != nil) != isFlash || (s.EEPROM != nil) != (c.eeprom != nil) {
		return fmt.Errorf("failed to validate GBA state, wrong keys; keys: cartridge.flash, cartridge.eeprom: %w", errCartridgeState)
	}
	var errs []error
	switch m := c.battery(); {
	case c.eeprom != nil:
		errs = append(errs, s.EEPROM.validate(len(s.Save)))
	case m != nil:
		errs = append(errs, checkStateSize("cartridge.save", len(s.Save), len(m.data)))
	default:
		errs = append(errs, checkStateSize("cartridge.save", len(s.Save), 0))
	}
	if isFlash {
		errs = append(errs,
			checkStateRange("cartridge.flash.state", int64(s.Flash.State), 0, int64(flashBank)),
			checkStateRange("cartridge.flash.bank", int64(s.Flash.Bank), 0, int64(len(f.data)/flashBankSize-1)))
	}
	return errors.Join(errs...)
}

// validate は、中身の大きさが size の EEPROM の状態として使えるかを確かめる。大きさが決まっていなければ 8KB。
// ビット列は DMA で送るので、長さの上限は DMA の写す回数の上限と同じ。
func (s *eepromState) validate(size int) error {
	errs := []error{
		checkStateRange("cartridge.eeprom.left", int64(s.Left), 0, dmaLengthMax),
		checkStateRange("cartridge.eeprom.request", int64(len(s.Request)), 0, dmaLengthMax),
		checkStateRange("cartridge.eeprom.reply_left", int64(s.ReplyLeft), 0, eepromReplyBits),
	}
	if !s.Sized || size != eepromSmall {
		errs = append(errs, checkStateSize("cartridge.save", size, eepromLarge))
	}
	return errors.Join(errs...)
}

// setState は状態を戻す。セーブの中身も変わるので、.sav に書き戻す印を付ける。
func (c *cartridge) setState(s cartridgeState) {
	if m := c.battery(); m != nil {
		m.data = bytes.Clone(s.Save)
		m.dirty = true
	}
	if f, ok := c.save.(*flash); ok {
		f.state, f.erasing, f.showID, f.bank = s.Flash.State, s.Flash.Erasing, s.Flash.ShowID, s.Flash.Bank
	}
	if e := c.eeprom; e != nil {
		e.sized, e.request, e.left = s.EEPROM.Sized, bytes.Clone(s.EEPROM.Request), s.EEPROM.Left
		e.reply, e.replyLeft = s.EEPROM.Reply, s.EEPROM.ReplyLeft
	}
}
