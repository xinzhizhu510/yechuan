package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"
)

var (
	ErrProbeWrite   = errors.New("COS 写入测试失败，请检查地域、桶名、凭据和写入权限")
	ErrProbeRead    = errors.New("COS 回读校验失败，请检查读取权限和网络连接")
	ErrProbeCleanup = errors.New("COS 测试文件清理失败，请检查删除权限并核对前缀下的 .yechuan-check 目录")
)

// Probe 使用随机键和随机内容，不借用任何用户文件，也不需要列桶权限。
// 中断或上传响应丢失时仍尝试删除，清理失败不允许启用该配置。
func (s Store) Probe(ctx context.Context) (err error) {
	if s.client == nil || !s.writeCOS {
		return ErrUnavailable
	}
	var nonce [16]byte
	var data [32]byte
	rand.Read(nonce[:])
	rand.Read(data[:])
	key := s.prefix + "/.yechuan-check/" + hex.EncodeToString(nonce[:])
	probe, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if probe.Err() != nil {
		return ErrProbeWrite
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		if e := s.client.Remove(cleanup, key); e != nil && err == nil {
			err = ErrProbeCleanup
		}
	}()
	if e := s.client.Put(probe, key, data[:]); e != nil {
		return ErrProbeWrite
	}
	got, e := s.client.Get(probe, key, int64(len(data)))
	if e != nil || !bytes.Equal(data[:], got) {
		return ErrProbeRead
	}
	return nil
}
