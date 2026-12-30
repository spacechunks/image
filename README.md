# Image

This is a library for writing and verifying chunks.cloud compliant server images. Server images are OCI artifacts conforming
to the following spec:

- An image is an OCI artifact with
    - `artifactType: application/vnd.chunks.cloud.image.v1`
- Has a layer that contains the software platforms root directory.
    - layer has `mediaType: application/vnd.chunks.cloud.root.v1.tar+zstd`
- Has a layer that contains the image config. Having the config as a layer makes it possible to mount the config as a file 
  into a container. This is useful for kubernetes workloads that do not have access to the oci image manifest.
    - `mediaType: application/vnd.chunks.cloud.image.config.v1+json`
    - attributes of config:
        - `platform: string` _(REQUIRED)_
          - Specifies the type of software platform found in the root. values put here should be in snake_case.
            If the platform is unknown use `unspecified`.
              - example: `velocity|paper|my_custom_server|unspecified...`
        - `cmd: string[]` _(REQUIRED)_
          - Instructions on how to run the software platform found in the root
        - `version: string` _(OPTIONAL)_
          - The version of the software platform found in the root
        - `created: string` _(OPTIONAL)_
          - RFC 3339 formatted date when the image has been created
        - `createdBy: string` _(OPTIONAL)_
          - The tool that created the image
        - `labels: object` _(OPTIONAL)_
          - Arbitrary metadata
- Manifest config is the same as the layer config.

# Usage

```go
package main

import (
	"os"

	imagev1 "github.com/spacechunks/image/v1"
)

func main() {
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

	f, err := os.OpenFile("test.tar.zst", os.O_CREATE|os.O_TRUNC, os.ModePerm)
	if err != nil {
		panic(err)
	}

	// Create a server image from a given directory, writing the result into a file
	if err := imagev1.FromDirectory("/path/to/server_root", f, cfg, imagev1.WithTag("latest")); err != nil {
		panic(err)
	}
	
	// Verify the image
	if err := imagev1.Verify(f); err != nil {
		panic(err)
    }
}
```

# Development

Have the following tools installed
- `oras`
- `tar`
- `zstd`
- `jq`
- `make`

## Run tests

Run `make test`. Note on the tests: The `expected.tar.gz` file is hand-crafted. There is currently no automated approach 
on generating a correct OCI artifact. It's a bit shitty, but well it is how it is.