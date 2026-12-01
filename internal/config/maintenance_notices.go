package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type maintenanceNotice struct {
	ID        uint64    `json:"id"`
	At        time.Time `json:"at"`
	Component string    `json:"component"`
	Status    string    `json:"status"`
}

func printNotices(w io.Writer, ns []maintenanceNotice, lang string) error {
	for _, n := range ns {
		status := n.Status
		if status == "recovered" {
			status = Text(lang, "recovered", "已恢复")
		}
		if _, err := fmt.Fprintf(w, "%s %s: %s %s\n", updateTime(n.At), Text(lang, "Maintenance notice", "维护提醒"), n.Component, status); err != nil {
			return err
		}
	}
	return nil
}

// Explicit notices queries are read-only. Interactive display acknowledges its
// sequence only after printing, independently for each node/configuration.
func MaintenanceNotices(path, lang, format string, interactive bool) error {
	if path == "" {
		path = filepath.Join(Dir(), "config.yaml")
	}
	file := updateStatePath(path) + ".trigger"
	var b scheduledTrigger
	raw, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if err = json.Unmarshal(raw, &b); err != nil {
			return fmt.Errorf("E_UPDATE_TRIGGER_STATE")
		}
	}
	if !interactive {
		if b.Notices == nil {
			b.Notices = []maintenanceNotice{}
		}
		if format == "json" {
			return json.NewEncoder(os.Stdout).Encode(b.Notices)
		}
		if len(b.Notices) == 0 {
			fmt.Println(Text(lang, "No maintenance notices.", "暂无维护提醒。"))
			return nil
		}
		return printNotices(os.Stdout, b.Notices, lang)
	}
	if len(b.Notices) == 0 || b.Notify == nil || !*b.Notify {
		return nil
	}
	tty := func(f *os.File) bool { st, e := f.Stat(); return e == nil && st.Mode()&os.ModeCharDevice != 0 }
	if !tty(os.Stdin) || !tty(os.Stderr) || os.Getenv("EP_NON_INTERACTIVE") == "1" {
		return nil
	}
	err = WithUpdateLock(func() error {
		ackFile := file + ".seen"
		ack, readErr := os.ReadFile(ackFile)
		if readErr != nil && !os.IsNotExist(readErr) {
			return readErr
		}
		last, _ := strconv.ParseUint(strings.TrimSpace(string(ack)), 10, 64)
		if last >= b.LastNotice {
			return nil
		}
		for _, n := range b.Notices {
			if n.ID > last {
				if e := printNotices(os.Stderr, []maintenanceNotice{n}, lang); e != nil {
					return e
				}
			}
		}
		return WriteAtomic(ackFile, []byte(strconv.FormatUint(b.LastNotice, 10)+"\n"), 0600)
	})
	if errors.Is(err, ErrUpdateBusy) {
		return nil
	}
	return err
}
