// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Yannic Bastian Rieger

package v1

const (
	ArtifactType            = "application/vnd.chunks.cloud.image.v1"
	RootLayerMediaTypeZstd  = "application/vnd.chunks.cloud.root.v1.tar+zstd"
	ManifestConfigMediaType = "application/vnd.chunks.cloud.image.config.v1+json"
	ConfigLayerMediaType    = "application/vnd.chunks.cloud.image.config.v1+json"
)

type Config struct {
	Platform  string         `json:"platform"`
	CMD       []string       `json:"cmd"`
	Version   string         `json:"version"`
	Created   string         `json:"created"`
	CreatedBy string         `json:"createdBy"`
	Labels    map[string]any `json:"labels"`
}
