// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
)

// SaveState replaces one bot's timer or history file atomically. An interrupted
// run must not truncate the only record of warnings that were already sent.
func SaveState(path string, data []byte) error {
	if os.Getenv("DRY_RUN") == "true" {
		return nil
	}
	return writeAtomic(path, data)
}

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".ghbot-state-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}

// ItemBudget counts affected items, not requests. Preview and write runs
// spend the same budget. Standalone installations without a cap keep their
// existing behavior. Call take only when the item actually needs a change.
func ItemBudget() func() bool {
	value := os.Getenv("MAX_ITEMS_PER_RUN")
	if value == "" {
		return func() bool { return true }
	}
	left, err := strconv.Atoi(value)
	if err != nil || left < 1 || left > 1000 {
		log.Fatal("MAX_ITEMS_PER_RUN must be between 1 and 1000")
	}
	return func() bool {
		if left == 0 {
			log.Printf("stopping at MAX_ITEMS_PER_RUN=%s", value)
			return false
		}
		left--
		return true
	}
}
