package config

import (
	"fmt"
	"io"
	"os"
	"time"
)

// Last transaction and last scheduled probe can be days apart. Never
// attribute yesterday's installation error to today's upstream check.
type condaTransactionSummary struct {
	Finished    time.Time         `json:"finished_at"`
	Origin      string            `json:"origin"`
	Status      string            `json:"status"`
	ErrorCode   string            `json:"error_code,omitempty"`
	Diagnostics []CondaDiagnostic `json:"diagnostics"`
}

// Keep routine success output short. JSON retains all stage timings.
func printCondaDiagnostics(lang string, diagnostics []CondaDiagnostic) {
	writeCondaDiagnostics(os.Stdout, lang, diagnostics)
}

func writeCondaDiagnostics(out io.Writer, lang string, diagnostics []CondaDiagnostic) {
	tr := func(en, zh string) string { return Text(lang, en, zh) }
	var peer string
	for _, d := range diagnostics {
		if d.PeerPolicy != "" {
			peer = d.PeerPolicy
		}
		if d.Reason == "ok" || d.Reason == "skipped_manual" {
			continue
		}
		stage, reason := d.Stage, d.Reason
		if IsChinese(lang) {
			label := map[string]string{
				"version": "读取版本", "peer_version": "读取关联工具版本", "plugins": "检查插件",
				"upstream": "查询上游", "preview": "首次预演", "recheck": "确认后复验",
				"apply": "应用变更", "verify": "核验版本", "verify_plugins": "核验插件",
				"verify_peer_version": "核验关联工具版本",
				"http":                "HTTP 异常", "network": "网络异常", "start": "无法启动", "signal": "收到信号",
				"exit": "非零退出", "command": "命令异常", "timeout": "超时", "invalid_json": "无效 JSON",
				"missing_success": "缺少成功标记", "other": "其他异常", "constraints": "依赖冲突",
				"no_candidate": "没有候选", "base_change": "涉及受保护的变更", "invalid_plan": "无效计划",
				"plan_changed": "计划变化", "prefix_mismatch": "安装目录不符", "metadata_mismatch": "元数据不符",
				"metadata_changed": "元数据变化", "metadata_unreadable": "元数据不可读", "no_metadata": "缺少元数据",
				"version_mismatch": "版本不符", "plugin": "插件异常", "format": "版本格式异常",
				"metadata": "包记录异常", "invalid_version": "无效版本",
			}
			if label[stage] != "" {
				stage = label[stage]
			}
			if label[reason] != "" {
				reason = label[reason]
			}
		}
		fmt.Fprintf(out, "    %s: %s (%d ms", stage, reason, d.DurationMS)
		if d.TimeoutMS > 0 {
			fmt.Fprintf(out, ", %s %d ms", tr("limit", "时限"), d.TimeoutMS)
		}
		if d.ExitCode != nil {
			fmt.Fprintf(out, ", %s %d", tr("exit", "退出码"), *d.ExitCode)
		}
		if d.Signal != 0 {
			fmt.Fprintf(out, ", %s %d", tr("signal", "信号"), d.Signal)
		}
		if d.PeakRSSKiB > 0 {
			fmt.Fprintf(out, ", %s %d KiB", tr("peak RSS", "峰值 RSS"), d.PeakRSSKiB)
		}
		if peer != "" {
			if IsChinese(lang) {
				if label := (map[string]string{"absent": "未安装", "manual": "手动", "disabled": "未纳入维护", "check_only": "仅检查", "outside_window": "窗口外", "not_due": "未到期", "due": "已到期", "unavailable": "状态不可用"})[peer]; label != "" {
					fmt.Fprintf(out, ", 关联工具: %s", label)
				}
			} else {
				fmt.Fprintf(out, ", peer: %s", peer)
			}
		}
		fmt.Fprintln(out, ")")
	}
}
