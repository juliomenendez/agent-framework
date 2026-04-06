package agentframework

import "sync"

type Stream[U any, F any] struct {
	updates chan U
	done    chan struct{}
	mu      sync.Mutex
	current U
	final   F
	err     error
	closed  bool
}

func NewStream[U any, F any](producer func(push func(U), done func(F)) error) *Stream[U, F] {
	s := &Stream[U, F]{
		updates: make(chan U, 1),
		done:    make(chan struct{}),
	}
	go func() {
		defer close(s.updates)
		err := producer(
			func(u U) {
				select {
				case s.updates <- u:
				case <-s.done:
				}
			},
			func(f F) {
				s.mu.Lock()
				s.final = f
				s.mu.Unlock()
			},
		)
		if err != nil {
			s.mu.Lock()
			s.err = err
			s.mu.Unlock()
		}
	}()
	return s
}

func (s *Stream[U, F]) Next() bool {
	u, ok := <-s.updates
	if !ok {
		return false
	}
	s.mu.Lock()
	s.current = u
	s.mu.Unlock()
	return true
}

func (s *Stream[U, F]) Update() U {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

func (s *Stream[U, F]) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func (s *Stream[U, F]) Response() F {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.final
}

func (s *Stream[U, F]) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.done)
	}
	return nil
}
