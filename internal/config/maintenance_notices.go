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
	ID            uint64    `json:"id"`
	At            time.Time `json:"at"`
	Component     string    `json:"component"`
	Status        string    `json:"status"`
	FailedWindows int       `json:"failed_windows,omitempty"`
}

func printNotices(w io.Writer, ns []maintenanceNotice, lang string) error {
	for _, n := range ns {
		status := n.Status
		if status == "recovered" {
			status = Text(lang, "recovered", "已恢复")
		} else if n.FailedWindows > 0 {
			status += fmt.Sprintf(" (%d %s) · envpilot updates status", n.FailedWindows, Text(lang, "failed windows", "个维护窗口连续失败"))
		}
		if _, err := fmt.Fprintf(w, "%s %s: %s %s\n", updateTime(n.At), Text(lang, "Maintenance notice", "维护提醒"), n.Component, status); err != nil {
			return err
		}
	}
	return nil
}

func pendingAlerts(b scheduledTrigger, last uint64) []maintenanceNotice {
	var pending []maintenanceNotice
	for _, n := range b.Notices {
		if n.ID <= last || n.Status == "recovered" {
			continue
		}
		active := b.Active[n.Component] && n.FailedWindows > 0
		if n.Component == "config" {
			active = !b.ConfigInvalidSince.IsZero() && !n.At.Before(b.ConfigInvalidSince)
		}
		if !active {
			continue
		}
		// The user may have missed several complete fail/recover cycles.
		for i, old := range pending {
			if old.Component == n.Component {
				pending = append(pending[:i], pending[i+1:]...)
				break
			}
		}
		pending = append(pending, n)
	}
	return pending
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
		fresh, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		b = scheduledTrigger{}
		if err = json.Unmarshal(fresh, &b); err != nil {
			return err
		}
		if b.Notify == nil || !*b.Notify {
			return nil
		}
		ackFile := file + ".seen"
		ack, readErr := os.ReadFile(ackFile)
		if readErr != nil && !os.IsNotExist(readErr) {
			return readErr
		}
		last, _ := strconv.ParseUint(strings.TrimSpace(string(ack)), 10, 64)
		if last >= b.LastNotice {
			return nil
		}
		if e := printNotices(os.Stderr, pendingAlerts(b, last), lang); e != nil {
			return e
		}
		return WriteAtomic(ackFile, []byte(strconv.FormatUint(b.LastNotice, 10)+"\n"), 0600)
	})
	if errors.Is(err, ErrUpdateBusy) {
		return nil
	}
	return err
}
