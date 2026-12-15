// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_llm

import (
	"net/http"
	"time"
)

var httpTimeoutS = 600

// Create default HTTP client under the hood.
func createHttpClient() *http.Client {
	tr := &http.Transport{}
	return &http.Client{
		Transport: tr,
		Timeout:   time.Duration(httpTimeoutS) * time.Second,
	}
}

func SetHttpTimeoutSeconds(seconds int) {
	httpTimeoutS = seconds
}

func HttpTimeoutSeconds() int {
	return httpTimeoutS
}
