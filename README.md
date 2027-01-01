# mfthumb

A fast, zero-dependency, static Linux `.3mf` thumbnail extractor written in Go.

Works on Ubuntu, Rocky Linux 9, and other Linux distros with no `glibc` or CGO dependencies.

## Build

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o mfthumb .
```

## Packaging (.deb & .rpm)

The package version is read from [`VERSION`](VERSION). Packaging uses [nfpm](https://nfpm.goreleaser.com/).

Install `nfpm` (if not already installed):

```bash
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.3
export PATH="$PATH:$(go env GOPATH)/bin"
```

Then build packages with `make`:

```bash
make deb        # build .deb in dist/
make rpm        # build .rpm in dist/
make packages   # build both .deb and .rpm
```

For ARM64:

```bash
make packages GOARCH=arm64
```

## Releases

Push a version tag (e.g. `git tag v0.1.0 && git push origin v0.1.0`) to trigger [`.github/workflows/release.yml`](.github/workflows/release.yml), which builds `linux/amd64` and `linux/arm64` static binaries, `.deb`, `.rpm`, `.tar.gz`, and `SHA256SUMS` and publishes a GitHub Release.

## Usage

```bash
mfthumb [-s size] <input.3mf> <output.png>
mfthumb [-s size] -i <input.3mf> -o <output.png>
```

Example:

```bash
mfthumb -s 256 model.3mf preview.png
```

## Linux File Manager Integration (Ubuntu / Rocky 9)

Install the binary and `.thumbnailer` entry:

```bash
sudo install -m 755 mfthumb /usr/local/bin/mfthumb
sudo install -m 644 mfthumb.thumbnailer /usr/share/thumbnailers/mfthumb.thumbnailer
```

Then clear your thumbnail cache (optional) and restart your file manager (e.g. Nautilus):

```bash
rm -rf ~/.cache/thumbnails/*
nautilus -q
```
