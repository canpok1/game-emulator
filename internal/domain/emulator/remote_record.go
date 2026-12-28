package emulator

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// maxRecordingSaveWait は Remote.StopRecording が動画の保存を待つ長さの上限。
const maxRecordingSaveWait = time.Minute

// 録画の操作を断る理由。
var (
	errRemoteNoVideo        = errors.New("recording is not available in this window")
	errRemoteRecording      = errors.New("already recording")
	errRemoteNotRecording   = errors.New("not recording")
	errRemotePersonRecord   = errors.New("the person watching started the recording, only they can stop it")
	errRemoteRecordingEmpty = errors.New("recording was stopped but nothing was recorded, no file was saved")
	errRemoteRecordingEnded = errors.New("it was stopped by the person watching or by opening another rom, and saved unless nothing was recorded")
	errRemoteRecordingSave  = errors.New("recording was stopped but is still being saved after the longest wait, it keeps being saved")
)

// StartRecording は録画を始め、保存先のパスを返す（F9 で始めるのと同じ）。常時録画とは別に動く。
// もう録画しているときと、人が開いたメニューでゲームを止めているあいだは断る。
func (r *Remote) StartRecording(ctx context.Context) (string, error) {
	var path string
	err := r.do(ctx, func(a *App) error {
		if err := a.checkRecordable(); err != nil {
			return fmt.Errorf("failed to start recording from remote: %w", err)
		}
		if a.rec != nil {
			return fmt.Errorf("failed to start recording from remote: %w", errRemoteRecording)
		}
		if err := a.startRecording(); err != nil {
			return fmt.Errorf("failed to start recording from remote: %w", err)
		}
		a.rec.byRemote = true
		a.remoteRecordEnd = nil
		a.rebuildRecordItem()
		path = a.rec.path
		return nil
	})
	return path, err
}

// StopRecording は StartRecording で始めた録画を止め、保存し終えるまで待って、保存したファイルのパスと録画した長さ（ゲームの時間）を返す。
// 人が始めた録画は、人が撮りたいところを途中で切らないように止めない。人が開いたメニューでゲームを止めているあいだも断る。
// 何も映っていないとき・保存に失敗したとき・maxRecordingSaveWait のあいだに保存が終わらないときもエラーを返すが、録画は止まっている。
// AI が始めた録画がもう終わっていたとき（人が止めた・書き込みに失敗したなど）は、その理由を 1 度だけ返す。
func (r *Remote) StopRecording(ctx context.Context) (string, time.Duration, error) {
	var path string
	var length time.Duration
	result := make(chan error, 1)
	if err := r.do(ctx, func(a *App) error {
		if err := a.checkRecordable(); err != nil {
			return fmt.Errorf("failed to stop recording from remote: %w", err)
		}
		if a.rec == nil && a.remoteRecordEnd != nil {
			err := a.remoteRecordEnd
			a.remoteRecordEnd = nil
			return fmt.Errorf("failed to stop recording from remote: %w", err)
		}
		if a.rec == nil {
			return fmt.Errorf("failed to stop recording from remote: %w", errRemoteNotRecording)
		}
		if !a.rec.byRemote {
			return fmt.Errorf("failed to stop recording from remote: %w", errRemotePersonRecord)
		}
		path = a.rec.path
		length, _ = a.Recording()
		saving := a.stopRecordingWithResult(result)
		a.rebuildRecordItem()
		if !saving {
			return fmt.Errorf("failed to stop recording from remote: %w", errRemoteRecordingEmpty)
		}
		return nil
	}); err != nil {
		return "", 0, err
	}
	timer := time.NewTimer(maxRecordingSaveWait)
	defer timer.Stop()
	select {
	case err := <-result:
		if err != nil {
			return "", 0, fmt.Errorf("failed to save recording from remote; path: %v: %w", path, err)
		}
		return path, length, nil
	case <-ctx.Done():
		return "", 0, fmt.Errorf("failed to wait for recording to be saved; path: %v: %w", path, ctx.Err())
	case <-timer.C:
		return "", 0, fmt.Errorf("failed to wait for recording to be saved; path: %v: %w", path, errRemoteRecordingSave)
	}
}

// checkRecordable は、AI が録画を始める・止めることができる状態か（ROM を開いていて、録画でき、人のメニューを開いていない）を確かめる。
func (a *App) checkRecordable() error {
	if a.session == nil {
		return errRemoteNotRunning
	}
	if !a.CanRecord() {
		return errRemoteNoVideo
	}
	return a.checkNotPersonMenu()
}
