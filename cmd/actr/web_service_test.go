package main

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runWebService(verb string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = dispatchWithContext(context.Background(), []string{"web", verb}, &o, &e)
	return code, o.String(), e.String()
}

func TestWebServiceCommands(t *testing.T) {
	const notInstalled = `The dashboard is not installed. Run "actr web install" first.`
	for _, tc := range []struct {
		verb, status string
		statusErr    error
		code         int
		out          string
		errText      string
		calls        []string
	}{
		{verb: "start", status: "not installed", code: 1, errText: notInstalled},
		{verb: "start", statusErr: service.ErrUnsupportedOS, code: 1, errText: notInstalled},
		{verb: "start", statusErr: errors.New("no bus"), code: 1, errText: "no bus"},
		{verb: "start", status: "running", out: "Dashboard: running\n"},
		{verb: "start", status: "starting", out: "Dashboard: starting\n"},
		{verb: "start", status: "stopping", out: "Dashboard: stopping\n"},
		{verb: "start", status: "installed/stopped", out: "Dashboard started\n", calls: []string{"web start"}},
		{verb: "stop", status: "running", out: "Dashboard stopped\n", calls: []string{"web stop"}},
		{verb: "stop", status: "installed/stopped", out: "Dashboard: stopped\n"},
		{verb: "stop", status: "not installed", out: "Dashboard: not installed\n"},
		{verb: "stop", statusErr: errors.New("no bus"), code: 1, errText: "no bus"},
		{verb: "status", status: "running", out: "Dashboard: running\nAddress: http://127.0.0.1:19000\n"},
		{verb: "status", status: "installed/stopped", out: "Dashboard: stopped\n"},
		{verb: "status", status: "not installed", out: "Dashboard: not installed\n"},
		{verb: "status", statusErr: service.ErrUnsupportedOS, out: "Dashboard: not installed\n"},
		{verb: "status", statusErr: errors.New("no bus"), code: 1, errText: "no bus"},
	} {
		f := newWebInstallFake(t)
		t.Setenv("ACTR_CONFIG_DIR", f.dir)
		port := 19000
		require.NoError(t, config.SaveWebConfig(f.dir, config.WebYAMLConfig{Port: &port}))
		webStatusFunc = func() (string, error) { return tc.status, tc.statusErr }

		code, out, errOut := runWebService(tc.verb)
		name := tc.verb + " " + tc.status
		assert.Equal(t, tc.code, code, "%s: %s", name, errOut)
		assert.Equal(t, tc.calls, f.calls, name)
		if tc.code == 0 {
			assert.Equal(t, tc.out, out, name)
		}
		assert.Contains(t, errOut, tc.errText, name)
	}
}

func TestWebStatusTipGoesToStderrOfATerminal(t *testing.T) {
	f := newWebInstallFake(t)
	t.Setenv("ACTR_CONFIG_DIR", f.dir)
	origHeadless := isHeadlessFunc
	t.Cleanup(func() { isHeadlessFunc = origHeadless })
	isHeadlessFunc = func() bool { return true }

	for _, terminal := range []bool{false, true} {
		isTerminalFunc = func(uintptr) bool { return terminal }
		code, out, errOut := runWebService("status")
		require.Equal(t, 0, code, errOut)
		assert.NotContains(t, out, "Headless host detected")
		assert.Equal(t, terminal, bytes.Contains([]byte(errOut), []byte("Headless host detected")))
	}
}
