package torrentd

import (
	"context"
	"io"
	"sync"
)

// Reader binds a fresh library reader to the selected file, so concurrent HTTP
// ranges have independent positions. The library prioritizes its current piece
// and sliding lookahead window, and removes that priority when the reader closes.
func (m *Manager) Reader(ctx context.Context, id string, index int, start, length int64) (io.ReadCloser, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case m.readerSlots <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	m.mu.Lock()
	s := m.sessions[id]
	info, err := selectedFile(s, &index)
	if err != nil || start < 0 || length < 0 || start > info.Length || length > info.Length-start {
		m.mu.Unlock()
		<-m.readerSlots
		if err != nil {
			return nil, err
		}
		return nil, ErrRange
	}
	readCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.readCtx, cancel)
	r := s.files[index].NewReader()
	r.SetContext(readCtx)
	r.SetReadahead(min(m.cfg.ReadaheadBytes, max(s.t.Info().PieceLength, m.cfg.PieceCacheBytes()/4)))
	_, err = r.Seek(start, io.SeekStart)
	m.mu.Unlock()
	stream := &streamReader{Reader: io.LimitReader(r, length), ctx: readCtx, onClose: func() error {
		cancel()
		stop()
		err := r.Close()
		<-m.readerSlots
		return err
	}}
	if err != nil {
		_ = stream.Close()
		return nil, err
	}
	return stream, nil
}

type streamReader struct {
	io.Reader
	ctx     context.Context
	onClose func() error
	once    sync.Once
	err     error
}

func (r *streamReader) Read(p []byte) (int, error) {
	if r.ctx != nil {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
	}
	return r.Reader.Read(p)
}

func (r *streamReader) Close() error {
	r.once.Do(func() { r.err = r.onClose() })
	return r.err
}
