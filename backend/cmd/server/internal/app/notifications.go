package app

import (
	"fmt"
	"os"
	"path/filepath"
)

func (store *Store) NotifyClient(callID, notificationType, payload string) {
	if store.dbPath == inMemoryDatabasePath {
		return
	}
	if store.dialect == dialectPostgres {
		fmt.Printf("%s call_id=%s type=%s payload=%s\n", nowISO(), callID, notificationType, payload)
		return
	}
	path := filepath.Join(filepath.Dir(store.dbPath), "notifications.log")
	line := fmt.Sprintf("%s call_id=%s type=%s payload=%s\n", nowISO(), callID, notificationType, payload)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.WriteString(line)
}
