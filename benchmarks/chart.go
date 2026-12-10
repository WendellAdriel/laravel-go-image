package main

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/gen2brain/webp"
)

const (
	goColor   = "#00add8"
	phpColor  = "#777bb4"
	textColor = "#1f2937"
	gridColor = "#e5e7eb"

	chartWidth = 900
	labelWidth = 130
	plotWidth  = 640
	rowHeight  = 34
	topMargin  = 88
)

// chart reads the medians run printed for each runtime, from every file
// its pattern matches, and writes timings.svg, with both runtimes' times,
// and speedup.svg, with how many times faster Go is, into dir.
func chart(goPattern, phpPattern, dir string) error {
	goTimes, err := readTimes(goPattern)
	if err != nil {
		return err
	}
	phpTimes, err := readTimes(phpPattern)
	if err != nil {
		return err
	}

	var names []string
	for _, op := range operations {
		_, inGo := goTimes[op.name]
		_, inPHP := phpTimes[op.name]
		if inGo && inPHP {
			names = append(names, op.name)
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("%s and %s share no operations: run both benchmarks first", goPattern, phpPattern)
	}

	if err := os.MkdirAll(dir, 0o750); err != nil { // #nosec G703 -- the caller names the charts directory.
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "timings.svg"), []byte(timings(names, goTimes, phpTimes)), 0o600); err != nil { // #nosec G703 -- as above.
		return err
	}

	return os.WriteFile(filepath.Join(dir, "speedup.svg"), []byte(speedup(names, goTimes, phpTimes)), 0o600) // #nosec G703 -- as above.
}

// readTimes reads the results files pattern matches and returns each
// operation's median across them, so one noisy run doesn't skew a chart.
func readTimes(pattern string) (map[string]float64, error) {
	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no results file matches %s: run the benchmark first", pattern)
	}
	runs := map[string][]float64{}
	for _, file := range files {
		data, err := os.ReadFile(file) // #nosec G304 G703 -- the caller names the results files.
		if err != nil {
			return nil, err
		}
		times := map[string]float64{}
		if err := json.Unmarshal(data, &times); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for name, ms := range times {
			runs[name] = append(runs[name], ms)
		}
	}

	medians := map[string]float64{}
	for name, times := range runs {
		slices.Sort(times)
		medians[name] = times[len(times)/2]
		if len(times)%2 == 0 {
			medians[name] = (times[len(times)/2-1] + times[len(times)/2]) / 2
		}
	}

	return medians, nil
}

// timings draws a Go bar and a PHP bar per operation on one linear scale.
func timings(names []string, goTimes, phpTimes map[string]float64) string {
	most := 0.0
	for _, name := range names {
		most = math.Max(most, math.Max(goTimes[name], phpTimes[name]))
	}

	var bars strings.Builder
	for i, name := range names {
		y := topMargin + i*rowHeight
		label(&bars, y+rowHeight/2, name)
		bar(&bars, y+5, 11, goTimes[name]/most, goColor, milliseconds(goTimes[name]))
		bar(&bars, y+17, 11, phpTimes[name]/most, phpColor, milliseconds(phpTimes[name]))
	}

	legend := fmt.Sprintf(`<rect x="%d" y="58" width="12" height="12" rx="2" fill="%s"/><text x="%d" y="68">Image for Laravel Go</text>`+
		`<rect x="%d" y="58" width="12" height="12" rx="2" fill="%s"/><text x="%d" y="68">Intervention Image (PHP, GD)</text>`,
		labelWidth, goColor, labelWidth+18, labelWidth+160, phpColor, labelWidth+178)

	return svg(len(names), "Median time per operation, lower is better", legend, bars.String())
}

// speedup draws PHP's time divided by Go's on a log scale, so 2× faster and
// 2× slower are bars of the same length on either side of the 1× line.
func speedup(names []string, goTimes, phpTimes map[string]float64) string {
	ratios := make([]float64, len(names))
	most := 2.0
	for i, name := range names {
		ratios[i] = phpTimes[name] / goTimes[name]
		most = math.Max(most, math.Max(ratios[i], 1/ratios[i]))
	}
	half := float64(plotWidth) / 2
	scale := half / math.Log(most)
	middle := labelWidth + int(half)

	var bars strings.Builder
	fmt.Fprintf(&bars, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="2"/>`,
		middle, topMargin-6, middle, topMargin+len(names)*rowHeight, textColor)
	for i, name := range names {
		y := topMargin + i*rowHeight
		label(&bars, y+rowHeight/2, name)
		length := math.Abs(math.Log(ratios[i])) * scale
		text := fmt.Sprintf("%.1f×", ratios[i])
		if ratios[i] >= 1 {
			fmt.Fprintf(&bars, `<rect x="%d" y="%d" width="%.1f" height="20" rx="3" fill="%s"/><text x="%.1f" y="%d">%s faster</text>`,
				middle, y+7, length, goColor, float64(middle)+length+6, y+22, text)
		} else {
			fmt.Fprintf(&bars, `<rect x="%.1f" y="%d" width="%.1f" height="20" rx="3" fill="%s"/><text x="%d" y="%d">%.1f× slower</text>`,
				float64(middle)-length, y+7, length, phpColor, middle+6, y+22, 1/ratios[i])
		}
	}
	legend := fmt.Sprintf(`<text x="%d" y="68">← PHP faster</text><text x="%d" y="68" text-anchor="end">Go faster →</text>`,
		labelWidth, labelWidth+plotWidth)

	return svg(len(names), "How many times faster Go is than PHP, log scale", legend, bars.String())
}

func label(b *strings.Builder, y int, name string) {
	fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="end" dominant-baseline="middle">%s</text>`, labelWidth-12, y, html.EscapeString(name))
}

func bar(b *strings.Builder, y, height int, share float64, fill, value string) {
	width := math.Max(share*plotWidth, 2)
	fmt.Fprintf(b, `<rect x="%d" y="%d" width="%.1f" height="%d" rx="2" fill="%s"/><text x="%.1f" y="%d" font-size="11">%s</text>`,
		labelWidth, y, width, height, fill, float64(labelWidth)+width+6, y+height-1, value)
}

func milliseconds(ms float64) string {
	if ms < 10 {
		return fmt.Sprintf("%.1f ms", ms)
	}

	return fmt.Sprintf("%.0f ms", ms)
}

// machine describes where the charts are drawn, which is where run.sh
// measured both runtimes.
func machine() string {
	encoder := "system libwebp"
	if webp.Dynamic() != nil {
		encoder = "libwebp in WebAssembly"
	}

	return fmt.Sprintf("%d CPUs, %s/%s, %s. Go uses every CPU, GD one. WebP through %s.",
		runtime.NumCPU(), runtime.GOOS, runtime.GOARCH, runtime.Version(), encoder)
}

func svg(rows int, title, legend, body string) string {
	height := topMargin + rows*rowHeight + 20

	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif" font-size="13" fill="%s">`+
		`<rect width="100%%" height="100%%" rx="12" fill="#ffffff" stroke="%s"/>`+
		`<text x="%d" y="28" font-size="16" font-weight="600">%s</text>`+
		`<text x="%d" y="46" font-size="12" fill="#6b7280">%s</text>%s%s</svg>
`, chartWidth, height, chartWidth, height, textColor, gridColor, labelWidth, html.EscapeString(title), labelWidth, html.EscapeString(machine()), legend, body)
}
