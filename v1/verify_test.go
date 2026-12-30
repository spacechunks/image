// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Yannic Bastian Rieger

package v1_test

import (
	"archive/tar"
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"path"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	imagev1 "github.com/spacechunks/image/v1"
)

type layoutOpts struct {
	omitOCILayout    bool
	layoutVersion    string
	omitIndex        bool
	manifestCount    int
	omitManifestBlob bool
	artifactType     string
	configMediaType  string
	includeRootLayer bool
	omitConfigLayer  bool
	omitConfigBlob   bool
	cfg              imagev1.Config
}

func TestVerify(t *testing.T) {
	tests := []struct {
		name string
		opts func(o *layoutOpts)
		err  error
	}{
		{
			name: "valid layout",
		},
		{
			name: "missing oci-layout",
			opts: func(o *layoutOpts) {
				o.omitOCILayout = true
			},
			err: imagev1.ErrMissingOCILayoutFile,
		},
		{
			name: "invalid layout version",
			opts: func(o *layoutOpts) {
				o.layoutVersion = "0.9.9"
			},
			err: imagev1.ErrInvalidLayoutVersion,
		},
		{
			name: "missing index.json",
			opts: func(o *layoutOpts) {
				o.omitIndex = true
			},
			err: imagev1.ErrMissingIndex,
		},
		{
			name: "no manifest in index",
			opts: func(o *layoutOpts) {
				o.manifestCount = 0
			},
			err: imagev1.ErrNoManifest,
		},
		{
			name: "missing manifest blob",
			opts: func(o *layoutOpts) {
				o.omitManifestBlob = true
			},
			err: imagev1.ErrMissingBlob,
		},
		{
			name: "invalid artifact type",
			opts: func(o *layoutOpts) {
				o.artifactType = "application/vnd.bogus"
			},
			err: imagev1.ErrInvalidArtifactType,
		},
		{
			name: "invalid config media type",
			opts: func(o *layoutOpts) {
				o.configMediaType = "application/vnd.bogus"
			},
			err: imagev1.ErrInvalidConfigMediaType,
		},
		{
			name: "missing root layer",
			opts: func(o *layoutOpts) {
				o.includeRootLayer = false
			},
			err: imagev1.ErrMissingRootLayer,
		},
		{
			name: "missing config layer",
			opts: func(o *layoutOpts) {
				o.omitConfigLayer = true
			},
			err: imagev1.ErrMissingConfigLayer,
		},
		{
			name: "missing config blob",
			opts: func(o *layoutOpts) {
				o.omitConfigBlob = true
			},
			err: imagev1.ErrMissingBlob,
		},
		{
			name: "config missing platform",
			opts: func(o *layoutOpts) {
				o.cfg.Platform = ""
			},
			err: imagev1.ErrPlatformMissing,
		},
		{
			name: "config missing cmd",
			opts: func(o *layoutOpts) {
				o.cfg.CMD = nil
			},
			err: imagev1.ErrCMDMissing,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := validLayoutOpts()
			if tt.opts != nil {
				tt.opts(&opts)
			}

			r := buildLayout(t, opts)

			err := imagev1.Verify(r)
			if tt.err == nil {
				if err != nil {
					t.Fatalf("verify: %v", err)
				}
				return
			}

			if !errors.Is(err, tt.err) {
				t.Fatalf("verify error = %v, want %v", err, tt.err)
			}
		})
	}
}

func validLayoutOpts() layoutOpts {
	return layoutOpts{
		layoutVersion:    ocispec.ImageLayoutVersion,
		manifestCount:    1,
		artifactType:     imagev1.ArtifactType,
		configMediaType:  imagev1.ManifestConfigMediaType,
		includeRootLayer: true,
		cfg: imagev1.Config{
			Platform: "paper",
			CMD:      []string{"java", "-jar", "paper.jar"},
		},
	}
}

func buildLayout(t *testing.T, opts layoutOpts) io.ReadSeeker {
	cfgContent, err := json.Marshal(opts.cfg)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}

	var (
		cfgDigest = digest.FromBytes(cfgContent)
		cfgPath   = blobPath(cfgDigest)
	)

	var layers []ocispec.Descriptor
	if opts.includeRootLayer {
		layers = append(layers, ocispec.Descriptor{
			MediaType: imagev1.RootLayerMediaTypeZstd,
			Digest:    digest.FromBytes([]byte("root layer placeholder")),
			Size:      1,
		})
	}
	if !opts.omitConfigLayer {
		layers = append(layers, ocispec.Descriptor{
			MediaType: imagev1.ConfigLayerMediaType,
			Digest:    cfgDigest,
			Size:      int64(len(cfgContent)),
		})
	}

	manifest := ocispec.Manifest{
		ArtifactType: opts.artifactType,
		Config: ocispec.Descriptor{
			MediaType: opts.configMediaType,
			Digest:    cfgDigest,
			Size:      int64(len(cfgContent)),
		},
		Layers: layers,
	}

	manifestContent, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}

	var (
		manifestDigest = digest.FromBytes(manifestContent)
		manifestPath   = blobPath(manifestDigest)
	)

	var manifests []ocispec.Descriptor
	for range opts.manifestCount {
		manifests = append(manifests, ocispec.Descriptor{
			Digest: manifestDigest,
			Annotations: map[string]string{
				ocispec.AnnotationRefName: "latest",
			},
		})
	}

	indexContent, err := json.Marshal(ocispec.Index{Manifests: manifests})
	if err != nil {
		t.Fatalf("marshal index: %v", err)
	}

	layoutContent, err := json.Marshal(ocispec.ImageLayout{Version: opts.layoutVersion})
	if err != nil {
		t.Fatalf("marshal oci-layout: %v", err)
	}

	files := map[string][]byte{}

	if !opts.omitOCILayout {
		files["oci-layout"] = layoutContent
	}

	if !opts.omitIndex {
		files["index.json"] = indexContent
	}

	if !opts.omitManifestBlob {
		files[manifestPath] = manifestContent
	}

	if !opts.omitConfigBlob {
		files[cfgPath] = cfgContent
	}

	return tarZst(t, files)
}

func blobPath(dgst digest.Digest) string {
	return path.Join("blobs", dgst.Algorithm().String(), dgst.Encoded())
}

func tarZst(t *testing.T, files map[string][]byte) io.ReadSeeker {
	var buf bytes.Buffer

	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatalf("zstd writer: %v", err)
	}

	tw := tar.NewWriter(zw)

	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o666,
			Size: int64(len(content)),
		}

		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write header %s: %v", name, err)
		}

		if _, err := tw.Write(content); err != nil {
			t.Fatalf("write content %s: %v", name, err)
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}

	if err := zw.Close(); err != nil {
		t.Fatalf("close zstd writer: %v", err)
	}

	return bytes.NewReader(buf.Bytes())
}
