// Copyright 2026 The kpt Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build windows

package runtime

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	fnresultv1 "github.com/kptdev/kpt/api/fnresult/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestRunCmdTimeoutStopsFunction(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	cmd := exec.Command("cmd.exe", "/c", "ping -n 30 127.0.0.1 > NUL")
	started := time.Now()
	err := runCmd(ctx, cmd)

	require.Error(t, err)
	assert.Less(t, time.Since(started), 5*time.Second)
}

func TestRunCmdReturnsCommandError(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "exit 7")
	err := runCmd(context.Background(), cmd)

	assert.Error(t, err)
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 7, exitErr.ExitCode())
}

// Use the test executable as the function and its child so these tests do not
// depend on a shell or external utilities. The child inherits both output pipes.
func TestWindowsExecHelper(t *testing.T) {
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return
	}
	mode, pidFile := args[1], args[2]
	if mode == "normal" {
		time.Sleep(200 * time.Millisecond)
		os.Exit(0)
	}
	if mode == "child" {
		if err := os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
			os.Exit(1)
		}
		// Bound the lifetime even if a regression lets this process escape the job.
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}
	child := exec.Command(argsExecutable(), "-test.run=^TestWindowsExecHelper$", "--", "child", pidFile)
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if child.Start() != nil {
		os.Exit(2)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(pidFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			os.Exit(3)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if mode == "wait" {
		_ = child.Wait()
	}
	os.Exit(0)
}

func argsExecutable() string {
	path, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return path
}

func TestRunCmdCompletesNormally(t *testing.T) {
	cmd := exec.Command(argsExecutable(), "-test.run=^TestWindowsExecHelper$", "--", "normal", "unused")
	require.NoError(t, runCmd(context.Background(), cmd))
}

func TestExecFnWindowsStopsChildren(t *testing.T) {
	for _, mode := range []string{"wait", "leave"} {
		t.Run(mode, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pidFile")
			fn := ExecFn{
				Path:     argsExecutable(),
				Args:     []string{"-test.run=^TestWindowsExecHelper$", "--", mode, pidFile},
				Timeout:  2 * time.Second,
				FnResult: &fnresultv1.Result{},
			}
			done := make(chan error, 1)
			go func() { done <- fn.Run(&bytes.Buffer{}, &bytes.Buffer{}) }()
			var err error
			select {
			case err = <-done:
			case <-time.After(6 * time.Second):
				t.Fatal("function hung while a child retained its output pipes")
			}
			if mode == "wait" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			data, err := os.ReadFile(pidFile)
			require.NoError(t, err, "child must have started before cleanup")
			pid, err := strconv.ParseUint(string(data), 10, 32)
			require.NoError(t, err)
			process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
			if err == windows.ERROR_INVALID_PARAMETER {
				return
			} // Already reaped.
			require.NoError(t, err)
			defer windows.CloseHandle(process)
			status, err := windows.WaitForSingleObject(process, 1000)
			require.NoError(t, err)
			assert.Equal(t, uint32(windows.WAIT_OBJECT_0), status, "child survived function cleanup")
		})
	}
}

func TestRunCmdStartError(t *testing.T) {
	cmd := exec.Command(filepath.Join(t.TempDir(), "missing.exe"))
	require.Error(t, runCmd(context.Background(), cmd))
}
