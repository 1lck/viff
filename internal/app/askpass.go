package app

import (
	"context"

	"viff/internal/gitcli"
)

// AskpassPrompt is a pending SSH passphrase or confirmation request raised by
// an interactive Git command running in this workspace.
type AskpassPrompt struct {
	ID      uint64
	Prompt  string
	Mode    gitcli.AskpassMode
	replyCh chan gitcli.AskpassResponse
}

type askpassSetter interface {
	SetAskpass(gitcli.AskpassHandler)
}

func (w *Workspace) bindAskpass(b Git) {
	if s, ok := b.(askpassSetter); ok {
		s.SetAskpass(w.handleAskpass)
	}
}

// PendingAskpass returns the oldest queued askpass prompt waiting for user
// input on the UI thread, or nil when none is active.
func (w *Workspace) PendingAskpass() *AskpassPrompt {
	if len(w.askpassQueue) == 0 {
		return nil
	}
	return w.askpassQueue[0]
}

// ResolveAskpass answers the prompt identified by id and unblocks the waiting
// SSH_ASKPASS helper. It must be called on the UI thread.
func (w *Workspace) ResolveAskpass(id uint64, value string, confirmed bool) {
	for i, p := range w.askpassQueue {
		if p.ID != id {
			continue
		}
		w.askpassQueue = append(w.askpassQueue[:i], w.askpassQueue[i+1:]...)
		select {
		case p.replyCh <- gitcli.AskpassResponse{Value: value, Confirmed: confirmed}:
		default:
		}
		if w.invalidate != nil {
			w.invalidate()
		}
		return
	}
}

func (w *Workspace) dropAskpass(target *AskpassPrompt) {
	for i, p := range w.askpassQueue {
		if p != target {
			continue
		}
		w.askpassQueue = append(w.askpassQueue[:i], w.askpassQueue[i+1:]...)
		return
	}
}

func (w *Workspace) cancelAllAskpass() {
	for _, p := range w.askpassQueue {
		select {
		case p.replyCh <- gitcli.AskpassResponse{}:
		default:
		}
	}
	w.askpassQueue = nil
}

func (w *Workspace) handleAskpass(ctx context.Context, req gitcli.AskpassRequest) (gitcli.AskpassResponse, error) {
	if err := ctx.Err(); err != nil {
		return gitcli.AskpassResponse{}, err
	}
	if w.lifetime != nil {
		if err := w.lifetime.Err(); err != nil {
			return gitcli.AskpassResponse{}, err
		}
	}
	replyCh := make(chan gitcli.AskpassResponse, 1)
	p := &AskpassPrompt{
		Prompt:  req.Prompt,
		Mode:    req.Mode,
		replyCh: replyCh,
	}
	w.post(func() {
		if ctx.Err() != nil {
			return
		}
		p.ID = w.id()
		w.askpassQueue = append(w.askpassQueue, p)
	})

	var lifeDone <-chan struct{}
	if w.lifetime != nil {
		lifeDone = w.lifetime.Done()
	}
	select {
	case resp := <-replyCh:
		return resp, nil
	case <-ctx.Done():
		w.post(func() { w.dropAskpass(p) })
		return gitcli.AskpassResponse{}, ctx.Err()
	case <-lifeDone:
		return gitcli.AskpassResponse{}, context.Canceled
	}
}
