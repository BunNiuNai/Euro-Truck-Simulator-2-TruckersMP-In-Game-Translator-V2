package main

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestPipedbgHelperSleep 仅在子测试进程中睡眠；父测试会强制结束并 Wait 它。
func TestPipedbgHelperSleep(t *testing.T) {
	if os.Getenv("PIPEDBG_TEST_HELPER") != "1" {
		return
	}
	time.Sleep(30 * time.Second)
}

func TestSpawnedNativeStopIsBoundedAndIdempotent(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestPipedbgHelperSleep$")
	cmd.Env = append(os.Environ(), "PIPEDBG_TEST_HELPER=1")
	f, err := os.CreateTemp(t.TempDir(), "pipedbg-test-*.log")
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = f
	cmd.Stderr = f
	if err := cmd.Start(); err != nil {
		f.Close()
		t.Fatal(err)
	}
	n := &spawnedNative{cmd: cmd, logPath: f.Name(), logFile: f}
	start := time.Now()
	if err := n.stop(3 * time.Second); err != nil {
		t.Fatalf("应能在宽限内清理子进程: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("清理耗时 %v 超过宽限", elapsed)
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("子进程没有被 Wait 回收: %#v", cmd.ProcessState)
	}
	// 第二次调用不能重复 Cmd.Wait；应快速返回同一个已成功结果。
	if err := n.stop(3 * time.Second); err != nil {
		t.Fatalf("重复调用 stop 不一致: %v", err)
	}
}
