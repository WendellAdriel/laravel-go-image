# Performance

- [Results](#results)
- [What the benchmark measures](#what-the-benchmark-measures)
- [Where PHP is faster](#where-php-is-faster)
- [Running the benchmarks](#running-the-benchmarks)

## Results

Laravel Go Image runs 23 of the 27 benchmarked operations faster than Intervention Image 4.4.2 with the GD driver. It encodes GIFs 20 times faster, blurs 10 times faster, and reduces colors 15 times faster.

![How many times faster Go is than PHP](../../art/speedup.svg)

![Median time per operation](../../art/timings.svg)

These results come from a Linux machine with 2 CPUs, Go 1.27.4, PHP 8.4.28, and GD 2.3.3. Go spreads most operations over every CPU, while GD uses one, so results depend on the number of CPUs.

| Operation | Go (ms) | PHP (ms) | Go is |
| --- | ---: | ---: | --- |
| decode JPEG | 41 | 19 | 2.2× slower |
| decode PNG | 86 | 52 | 1.7× slower |
| encode JPEG | 48 | 35 | 1.4× slower |
| encode PNG | 299 | 849 | 2.8× faster |
| encode WebP | 55 | 264 | 4.8× faster |
| encode GIF | 32 | 637 | 19.8× faster |
| thumbnail | 59 | 37 | 1.6× slower |
| scale | 28 | 73 | 2.6× faster |
| cover | 16 | 48 | 3.1× faster |
| contain | 40 | 75 | 1.9× faster |
| crop | 7.7 | 75 | 9.8× faster |
| rotate 90° | 24 | 99 | 4.1× faster |
| rotate 45° | 111 | 324 | 2.9× faster |
| flip | 21 | 27 | 1.3× faster |
| grayscale | 14 | 50 | 3.7× faster |
| brightness | 6.2 | 48 | 7.8× faster |
| contrast | 7.4 | 62 | 8.4× faster |
| gamma | 5.4 | 162 | 30.0× faster |
| colorize | 19 | 50 | 2.7× faster |
| invert | 6.8 | 47 | 6.9× faster |
| blur | 89 | 871 | 9.8× faster |
| sharpen | 55 | 180 | 3.3× faster |
| pixelate | 36 | 45 | 1.3× faster |
| reduce colors | 29 | 431 | 15.0× faster |
| insert | 3.5 | 26 | 7.4× faster |
| draw shapes | 14 | 28 | 2.1× faster |
| text | 2.6 | 26 | 10.0× faster |

## What the benchmark measures

Both sides read the same inputs: a generated 1920x1080 test image with smooth gradients and noise, saved as JPEG and PNG, a 200x100 translucent logo, and the Go Regular font. Each operation runs once to warm up, then repeats for at least 5 runs and up to 50 runs or one second. The tables show the median time of each operation.

Every operation except the decode and thumbnail ones starts from a copy of an already decoded photo, so it doesn't measure decoding. The PHP side copies the decoded image with `clone`, and the Go side with `Clone`.

WebP encoding on both sides is lossy at quality 75. The Go numbers use the system libwebp. Without it, the package falls back to libwebp in WebAssembly, which took 265 ms, about as long as GD's 264 ms. See [WebP encoding](../getting-started/installation.md#webp-encoding).

## Where PHP is faster

GD decodes and encodes JPEG with libjpeg-turbo, which uses SIMD instructions. Go's JPEG code has no SIMD, so JPEG decoding takes about twice as long even though the package runs the inverse DCT on every CPU. Thumbnails start with a JPEG decode, so they are slower for the same reason. PNG decoding spends about three quarters of its time inflating zlib data, where C's zlib is faster than Go's `compress/flate`.

## Running the benchmarks

The benchmarks live in the repository's `benchmarks` directory. `run.sh` prepares the inputs, runs both sides, and redraws the charts in `art/`. It needs Go, PHP with GD, and Composer:

```shell
./benchmarks/run.sh
```
