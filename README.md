<div align="center">

# Go Orthographic Turnaround (`split2view`)

**Split a single 4-view orthographic turnaround sheet into four clean, aligned PNG views in a fraction of a second—even when the source views are off-center, vertically shifted, or slightly mismatched in height.**

[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Dependencies](https://img.shields.io/badge/Dependencies-Zero%20(stdlib%20only)-2ea44f)](#engineering-highlights)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

</div>

### Key Features

- **Instant 4-way split (default)** — Slices evenly spaced turnaround sheets into 4 crisp PNG views on any background.
- **Auto-aligns messy & misaligned sheets (`-equal=false`)** — Automatically detects each view's silhouette, fixes vertical shifts and slight height differences, and centers all four angles on matching square canvases ready for 3D reconstruction tools.
- **Never overwrites previous runs** — Saves each split into its own `<out>/<name>/<name>_1_front.png` … folder automatically.

---

## From Turnaround Sheet to 3D Asset

If you work with AI-generated character sheets or game props, you often end up with **one wide turnaround sheet** showing the **front, left, back, and right** views side by side. Multi-view 3D generators like Tripo, Meshy, Rodin, or Hunyuan3D expect **four separate images** instead.

`split2view` turns one turnaround sheet into four numbered PNG files automatically—no manual cropping in Photoshop or GIMP required.

### 1. Input: One 4-View Sheet (`example/target-equal.jpeg`)

<p align="center">
  <img src="example/target-equal.jpeg" alt="4-view orthographic turnaround sheet of a steel shooting target showing front, left, back, and right views" width="100%" />
</p>

### 2. Output: Four Clean PNG Views (`views/target-equal/`)

| Front (`target-equal_1_front.png`) | Left (`target-equal_2_left.png`) | Back (`target-equal_3_back.png`) | Right (`target-equal_4_right.png`) |
| :---: | :---: | :---: | :---: |
| <img src="views/target-equal/target-equal_1_front.png" alt="Front view" width="200" /> | <img src="views/target-equal/target-equal_2_left.png" alt="Left view" width="200" /> | <img src="views/target-equal/target-equal_3_back.png" alt="Back view" width="200" /> | <img src="views/target-equal/target-equal_4_right.png" alt="Right view" width="200" /> |

### 3. Result: Ready for 3D Reconstruction

<p align="center">
  <img src="views/Target-360-preview.gif" alt="360-degree rotating 3D model preview generated from the four split orthographic views" width="340" />
  <br />
  <em>360° 3D model generated using the four split views above.</em>
</p>

---

## Auto-Aligning Misaligned Sheets (`-equal=false`)

AI generators and hand-assembled concept sheets rarely line every angle up perfectly—one view drifts higher, another drops lower, horizontal gaps vary, or one angle comes out slightly shorter. Passing misaligned images into a 3D generator leads to warped geometry.

With `-equal=false`, `split2view` detects each view independently, normalizes height differences while preserving aspect ratio, locks every angle to the exact same top and bottom baseline, and centers each view on identical square canvases.

```bash
split2view -in example/target-offset.png -equal=false
```

### Before: Shifted & Unevenly Spaced Input (`example/target-offset.png`)

*Notice the uneven spacing, the back view shifted upward, and the right view shifted downward:*

<p align="center">
  <img src="example/target-offset.png" alt="Misaligned 4-view turnaround sheet with back view shifted up and right view shifted down" width="100%" />
</p>

### After: Auto-Aligned Square Outputs (`views/target-offset/`)

*Every angle now sits centered on an identical `808×808` square canvas with matching top and bottom alignment:*

| Front (`target-offset_1_front.png`) | Left (`target-offset_2_left.png`) | Back (`target-offset_3_back.png`) | Right (`target-offset_4_right.png`) |
| :---: | :---: | :---: | :---: |
| <img src="views/target-offset/target-offset_1_front.png" alt="Auto-aligned front view" width="200" /> | <img src="views/target-offset/target-offset_2_left.png" alt="Auto-aligned left view" width="200" /> | <img src="views/target-offset/target-offset_3_back.png" alt="Auto-aligned back view" width="200" /> | <img src="views/target-offset/target-offset_4_right.png" alt="Auto-aligned right view" width="200" /> |

---

## Quick Start (Beginner-Friendly)

Never run a command-line tool like this before? You can install and run `split2view` in two steps—no need to download or build files manually.

### Before you start

You need **Go** installed on your computer.
- Download and install it from **[go.dev/dl](https://go.dev/dl/)**.
- To check that it's ready, open your terminal (Terminal on macOS/Linux, or PowerShell on Windows) and run:
  ```bash
  go version
  ```

### Step 1: Install `split2view`

Run one command from any terminal window:

```bash
go install github.com/mbow/go-orthographic-turnaround/cmd/split2view@latest
```

This downloads, compiles, and places the `split2view` command into your Go `bin` folder (`$(go env GOPATH)/bin`), making it available from any folder on your computer.

> **Installing from a local clone instead?** Inside the repository folder, run `go install ./cmd/split2view` (or `go install ./...`).

<details>
<summary>Getting <code>command not found: split2view</code>? Click here to add Go's <code>bin</code> folder to your <code>PATH</code>.</summary>

- **macOS / Linux (zsh or bash):** Add this line to your `~/.zshrc` or `~/.bashrc`, then open a new terminal:
  ```bash
  export PATH="$PATH:$(go env GOPATH)/bin"
  ```
- **Windows:** The official Go installer adds `%USERPROFILE%\go\bin` to your `PATH` automatically—just open a fresh PowerShell window.

</details>

### Step 2: Split an image

Point `-in` at any 4-view JPEG or PNG turnaround sheet:

```bash
split2view -in turnaround.jpg
```

You'll see:

```text
Saved 4 equal-width views to views/turnaround/
```

Open the `views/turnaround/` folder and you'll find your four split images:
- `views/turnaround/turnaround_1_front.png`
- `views/turnaround/turnaround_2_left.png`
- `views/turnaround/turnaround_3_back.png`
- `views/turnaround/turnaround_4_right.png`

Each input image gets its own subfolder and filename prefix, so running `split2view` again on a new image never overwrites your previous outputs.

> **Want to try both sample sheets?** Clone the repo and run `split2view -in example/target-equal.jpeg` (equal split) or `split2view -in example/target-offset.png -equal=false` (auto-align).
> **Need a quick reminder of the options?** Run `split2view` with no arguments at any time to print the built-in help menu.

---

## Choosing a Split Mode

`split2view` supports two ways to cut your turnaround sheet.

### Mode 1: Equal Quarters *(Default)*

Cuts the image into **4 exact vertical quarters** across the width. This is the default because it works on any background—even textured, gradient, or cluttered studio backdrops—as long as the four views are evenly spaced.

```bash
split2view -in my_character.png -out my_views
```

### Mode 2: Smart Auto-Detect & Align (`-equal=false`)

Best when your 4 views are **unevenly spaced**, **shifted vertically**, **slightly different heights**, or when you want **matching square canvases with locked top & floor alignment** for 3D tools.

Auto-detect samples the background color from the four corners, locates each of the 4 silhouettes independently, normalizes slight height differences while keeping aspect ratio intact, aligns every angle to the exact same top and bottom baseline, centers each view horizontally, and adds clean background padding around it.

**Auto-detect & align with square canvases (recommended for 3D tools):**
```bash
split2view -in example/target-offset.png -equal=false
```

**Auto-detect with tight rectangular crops (no extra side padding):**
```bash
split2view -in example/target-equal.jpeg -equal=false -square=false
```

**Auto-detect with custom padding and color tolerance:**
```bash
split2view -in example/target-offset.png -equal=false -pad 64 -tol 25 -out custom_views
```

---

## All Options at a Glance

Options (also called *flags*) go after the command name to customize how your image is split:

| Option | Default | What it does |
| :--- | :--- | :--- |
| `-in` | *(required)* | Path to your input 4-view image (`.jpg`, `.jpeg`, or `.png`). |
| `-out` | `views` | Base output folder (writes to `<out>/<name>/<name>_1_front.png` …, created automatically if needed). |
| `-equal` | `true` | Split into 4 exact equal-width vertical strips. Set `-equal=false` to turn on smart auto-detection & vertical alignment. |
| `-square` | `true` | *(With `-equal=false`)* Place all 4 views onto identical square canvases. Set `-square=false` to keep a tight rectangle. |
| `-pad` | `48` | *(With `-equal=false`)* Extra background margin in pixels around the largest detected view. |
| `-tol` | `18` | *(With `-equal=false`)* Background color tolerance (`0`–`255`). Raise this if your background has JPEG compression artifacts or subtle shading. |

Running `split2view` on its own prints this full reference:

```text
Usage: split2view -in <image> [options]

Options:
  -equal
    	Split into 4 exact equal vertical quarters (set -equal=false to auto-detect views) (default true)
  -in string
    	Path to input 4-view image (PNG or JPEG)
  -out string
    	Base output directory (writes to <out>/<name>/<name>_1_front.png ...) (default "views")
  -pad int
    	Padding in pixels around the largest view (used with -equal=false) (default 48)
  -square
    	Output identical square canvases (used with -equal=false) (default true)
  -tol int
    	Background color tolerance (0-255, used with -equal=false) (default 18)
```

---

## Troubleshooting & Tips

- **Auto-detect says `detected 3 views instead of 4` (or `5 views`)**
  - Your background likely has slight shading, shadows, or JPEG compression noise. Try raising `-tol` (for example `-tol 30` or `-tol 40`), or stick with the default equal-quarter mode (`-equal=true`).
- **My output folder doesn't exist yet**
  - No need to create it first—`split2view` creates `<out>/<name>/` automatically.
- **How do I know which image is which?**
  - Views are named left-to-right using the input filename as both the subfolder and prefix: `<name>/<name>_1_front.png`, `<name>/<name>_2_left.png`, `<name>/<name>_3_back.png`, and `<name>/<name>_4_right.png`. Running the tool on a second image won't overwrite earlier splits.
- **Supported file formats**
  - Reads **JPEG** and **PNG** inputs and always writes lossless **PNG** outputs.

---

## Engineering Highlights

Beyond being a practical day-to-day asset pipeline utility, this repository was built with clean, idiomatic Go and measured performance in mind:

- **Zero external dependencies** — Built exclusively on the Go standard library (`image`, `image/draw`, `image/jpeg`, `image/png`, `math`, `slices`, `sync`).
- **Per-view orthographic alignment** — Detects each angle's tight `(minX..maxX, minY..maxY)` bounding box independently and uses pure-stdlib bilinear resampling (`drawScaled`) to normalize height mismatches (> 1 px) while preserving aspect ratio and taking a lossless 1:1 fast path when heights already match.
- **Allocation-conscious image scanning** — A streaming 1-row `rowReader` avoids both full-image RGBA copies and per-pixel `color.Color` interface boxing, cutting detection allocations from **~3.09M to ~50** on the `3061×1312` sample JPEG.
- **Data-parallel pipeline** — Horizontal span detection partitions rows across up to 8 workers with bounds-check-free inner loops, per-view vertical bounds exit early from both edges, and all 4 output PNGs are rendered and encoded concurrently (~113 ms end-to-end on a `3061×1312` JPEG).
- **Verified correctness** — Includes race-checked unit tests covering multiple Go image formats (`RGBA`, `NRGBA`, `Paletted`, `YCbCr`, non-zero origins), vertical alignment on misaligned & scaled sheets, exhaustive threshold equivalence checks, and golden-output verification.

### Running Tests & Benchmarks

```bash
# Run all tests with the race detector
go test -race -v ./...

# Run benchmarks with memory allocation stats
go test -run='^$' -bench=. -benchmem ./...
```

---

## Project Structure

```text
.
├── cmd/split2view/
│   ├── main.go                   # CLI entry point, equal & auto-align splitters
│   └── main_test.go              # Unit tests, alignment checks, and benchmarks
├── example/
│   ├── target-equal.jpeg         # Evenly spaced 4-view turnaround sheet
│   ├── target-offset.png         # Misaligned 4-view sheet (shifted up/down)
│   └── target-square.jpeg        # Sample sheet for square auto-detect output
├── views/
│   ├── target-equal/             # Sample equal-quarter outputs
│   ├── target-offset/            # Sample auto-aligned outputs from target-offset.png
│   ├── target-square/            # Sample square auto-detect outputs
│   └── Target-360-preview.gif    # 360° 3D turntable built from the split views
├── testdata/detected/            # Golden reference outputs for auto-detect tests
├── go.mod
└── LICENSE
```

## License

Released under the [MIT License](LICENSE).
