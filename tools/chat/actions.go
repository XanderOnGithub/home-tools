package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// actionTTL is how long a card can be confirmed: long enough to read it,
// short enough that an old card can't do something nobody expects.
const actionTTL = 10 * time.Minute

const maxPending = 50

// ActionState is where a card is: pending → running → done | failed,
// or cancelled / expired.
type ActionState string

const (
	Pending   ActionState = "pending"
	Running   ActionState = "running"
	Done      ActionState = "done"
	Failed    ActionState = "failed"
	Cancelled ActionState = "cancelled"
)

// ActionView is a card as the page shows it.
type ActionView struct {
	ID      string      `json:"id"`
	Title   string      `json:"title"`
	Details []Detail    `json:"details"`
	Warning string      `json:"warning,omitempty"`
	Verb    string      `json:"verb"`
	Area    string      `json:"area"` // games, discord, fitness: whose mascot the card shows
	State   ActionState `json:"state"`
	Result  string      `json:"result,omitempty"` // done: what happened; failed: why
	Expires time.Time   `json:"expires"`
}

type action struct {
	view ActionView
	user string
	run  func(context.Context) (string, error)
}

// Actions holds the cards waiting for Confirm, in memory only: a restart
// forgets them, which is the safe way to fail.
type Actions struct {
	mu   sync.Mutex
	byID map[string]*action
}

func NewActions() *Actions { return &Actions{byID: map[string]*action{}} }

var (
	ErrNoAction = errors.New("this is no longer available; ask again")
	ErrUsed     = errors.New("this was already confirmed or cancelled")
)

// Add stores act for user and returns its card.
func (a *Actions) Add(act *Action, user string, now time.Time) ActionView {
	b := make([]byte, 12)
	rand.Read(b)
	v := ActionView{ID: hex.EncodeToString(b), Title: act.Title, Details: act.Details, Warning: act.Warning,
		Verb: act.Verb, Area: act.Area, State: Pending, Expires: now.Add(actionTTL)}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, x := range a.byID {
		if now.After(x.view.Expires) || len(a.byID) >= maxPending && x.view.State != Running {
			delete(a.byID, id)
		}
	}
	a.byID[v.ID] = &action{view: v, user: user, run: act.Run}
	return v
}

// claim moves a pending card to state, or says why it can't.
func (a *Actions) claim(id string, state ActionState, now time.Time) (*action, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	x, ok := a.byID[id]
	switch {
	case !ok || now.After(x.view.Expires) && x.view.State == Pending:
		return nil, ErrNoAction
	case x.view.State != Pending:
		return nil, ErrUsed
	}
	x.view.State = state
	return x, nil
}

// Confirm runs a pending card once and returns how it went. Only a
// person's button press calls this; the model never can.
func (a *Actions) Confirm(ctx context.Context, id string, now time.Time) (ActionView, error) {
	x, err := a.claim(id, Running, now)
	if err != nil {
		return ActionView{}, err
	}
	result, err := x.run(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	x.view.State, x.view.Result = Done, result
	if err != nil {
		x.view.State, x.view.Result = Failed, err.Error()
	}
	return x.view, nil
}

// Cancel drops a pending card.
func (a *Actions) Cancel(id string, now time.Time) (ActionView, error) {
	x, err := a.claim(id, Cancelled, now)
	if err != nil {
		return ActionView{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return x.view, nil
}
