package main

import (
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/webauth"
)

// browserURL is the address to open, not to print: it logs the browser in once.
func browserURL(cfgDir, serverURL string, remote bool) string {
	if remote {
		return serverURL
	}
	code, err := webauth.Open(cfgDir, "").NewLocalCode()
	if err != nil {
		logger.Debug("[web] no login code for the browser", "error", err)
		return serverURL
	}
	return serverURL + "/#login=" + code
}
