package workflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type CheckpointStorage interface {
	Save(ctx context.Context, id string, state []byte) error
	Load(ctx context.Context, id string) ([]byte, error)
}

type InMemoryCheckpointStorage struct {
	mu   sync.Mutex
	data map[string][]byte
}

func NewInMemoryCheckpointStorage() *InMemoryCheckpointStorage {
	return &InMemoryCheckpointStorage{data: make(map[string][]byte)}
}

func (s *InMemoryCheckpointStorage) Save(_ context.Context, id string, state []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(state))
	copy(cp, state)
	s.data[id] = cp
	return nil
}

func (s *InMemoryCheckpointStorage) Load(_ context.Context, id string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.data[id]
	if !ok {
		return nil, nil
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, nil
}

type FileCheckpointStorage struct {
	Dir string
}

func NewFileCheckpointStorage(dir string) *FileCheckpointStorage {
	return &FileCheckpointStorage{Dir: dir}
}

func (s *FileCheckpointStorage) Save(_ context.Context, id string, state []byte) error {
	return os.WriteFile(filepath.Join(s.Dir, id+".json"), state, 0644)
}

func (s *FileCheckpointStorage) Load(_ context.Context, id string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, id+".json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return data, nil
}
