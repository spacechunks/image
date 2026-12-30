// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Yannic Bastian Rieger

package v1_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"testing"

	imagev1 "github.com/spacechunks/image/v1"
	"github.com/spacechunks/image/v1/testdata"
)

func TestFromDirectory(t *testing.T) {
	// these are the same options as in embed.go
	cfg := imagev1.Config{
		Platform:  "paper",
		CMD:       []string{"java", "-jar", "paper-26.3-278.jar", "--nogui"},
		Version:   "26.3-278",
		Created:   "2026-12-30T14:11:20Z",
		CreatedBy: "test",
		Labels: map[string]any{
			"env": "dev",
		},
	}

	var actual bytes.Buffer
	if err := imagev1.FromDirectory("./testdata/dir", &actual, cfg, imagev1.WithTag("blabla")); err != nil {
		t.Fatalf("from directory: %v", err)
	}

	var (
		expectedHash = fmt.Sprintf("%x", sha256.Sum256(testdata.ExpectedZstTar))
		actualHash   = fmt.Sprintf("%x", sha256.Sum256(actual.Bytes()))
	)

	if actualHash != expectedHash {
		t.Fatalf("\ngot  %s\nwant %s", actualHash, expectedHash)
	}
}

func TestFromDirectoryFails(t *testing.T) {

}
