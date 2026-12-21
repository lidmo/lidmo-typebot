// Package store is the embedded bbolt-backed state for the connector: the
// per-phone Typebot session map and the inbound event-dedup set.
package store

import (
	"encoding/json"
	"time"

	bolt "go.etcd.io/bbolt"
)

var (
	bucketSessions = []byte("sessions")
	bucketEvents   = []byte("events")
	bucketChoices  = []byte("choices")
)

// Store wraps a bbolt database.
type Store struct {
	db *bolt.DB
}

// Open opens (creating if needed) the bbolt database at path and ensures the buckets exist.
func Open(path string) (*Store, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, err
	}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, b := range [][]byte{bucketSessions, bucketEvents, bucketChoices} {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// Session returns the Typebot session id mapped to phone, if any.
func (s *Store) Session(phone string) (sessionID string, found bool, err error) {
	err = s.db.View(func(tx *bolt.Tx) error {
		v := tx.Bucket(bucketSessions).Get([]byte(phone))
		if v != nil {
			sessionID = string(v)
			found = true
		}
		return nil
	})
	return sessionID, found, err
}

// SetSession maps phone to sessionID.
func (s *Store) SetSession(phone, sessionID string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketSessions).Put([]byte(phone), []byte(sessionID))
	})
}

// ClearSession removes any session mapping for phone.
func (s *Store) ClearSession(phone string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketSessions).Delete([]byte(phone))
	})
}

// IsEventProcessed reports whether eventID has already been marked processed. Pure read.
func (s *Store) IsEventProcessed(eventID string) (bool, error) {
	var done bool
	err := s.db.View(func(tx *bolt.Tx) error {
		done = tx.Bucket(bucketEvents).Get([]byte(eventID)) != nil
		return nil
	})
	return done, err
}

// MarkEventProcessed records eventID as processed. Called once the Typebot flow
// has advanced (before best-effort sends), so a redelivery never advances twice.
func (s *Store) MarkEventProcessed(eventID string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketEvents).Put([]byte(eventID), []byte{1})
	})
}

// SetChoices stores the WhatsApp option-id -> full Typebot label map for the
// last choice rendered to phone, so a truncated reply title can be resolved
// back to the exact label Typebot matches on.
func (s *Store) SetChoices(phone string, idToLabel map[string]string) error {
	b, err := json.Marshal(idToLabel)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketChoices).Put([]byte(phone), b)
	})
}

// Choices returns the option-id -> label map for phone, or nil if none.
func (s *Store) Choices(phone string) (map[string]string, error) {
	var out map[string]string
	err := s.db.View(func(tx *bolt.Tx) error {
		v := tx.Bucket(bucketChoices).Get([]byte(phone))
		if v == nil {
			return nil
		}
		return json.Unmarshal(v, &out)
	})
	return out, err
}

// ClearChoices removes any stored choice map for phone.
func (s *Store) ClearChoices(phone string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketChoices).Delete([]byte(phone))
	})
}
