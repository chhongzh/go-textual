package textual

// oracle_test.go compares the Go foundation ports against the Python textual
// implementation under ref/textual/src, which is used as a live oracle.
//
// Covered areas:
//   - geometry.go   vs textual/geometry.py (Offset, Size, Region, Spacing, Shape)
//   - color.go      vs textual/color.py (parsing, blending, gradients, Lab, ANSI)
//   - keys.go       vs textual/keys.py (format_key, character conversion, tables)
//   - ansi_sequences.go vs textual/_ansi_sequences.py
//   - css_*.go      vs textual/css/{tokenizer,tokenize,parse,model}.py
//
// Each test sends JSON input to a small Python script running with
// PYTHONPATH=ref/textual/src, and compares the Python results with the values
// computed by Go. To avoid divergence between the two sides of a comparison,
// inputs are defined once (in Go) and shipped to Python.
//
// When no Python interpreter (or no textual source tree) is available the
// tests are skipped, so they never break `go test` on machines without Python.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	txansi "github.com/chhongzh/go-textualize/ansi"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txbinaryencode "github.com/chhongzh/go-textualize/internal/binaryencode"
	txkeys "github.com/chhongzh/go-textualize/keys"
)

// ---------------------------------------------------------------------------
// Oracle harness
// ---------------------------------------------------------------------------

// oracleSourceDir returns the absolute path of ref/textual/src, searching
// upwards from the current working directory. It skips the test when the
// Python textual sources are not checked out.
func oracleSourceDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		candidate := filepath.Join(dir, "ref", "textual", "src")
		if info, err := os.Stat(filepath.Join(candidate, "textual", "geometry.py")); err == nil && !info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Skip("ref/textual/src not found; skipping Python oracle comparison")
	return ""
}

// oracleEnv returns the current environment with any PYTHONPATH removed, so
// the oracle only imports from the textual source directory.
func oracleEnv() []string {
	environ := os.Environ()
	filtered := make([]string, 0, len(environ)+3)
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "PYTHONPATH") || strings.EqualFold(name, "PYTHONHOME") {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

// oracleRun executes a Python script with JSON encoded input on stdin and
// returns the JSON output written to stdout. The test is skipped when Python
// or the textual dependencies are unavailable; any other failure fails the
// test.
func oracleRun(t *testing.T, script string, input any) json.RawMessage {
	t.Helper()
	interpreter := os.Getenv("TEXTUAL_ORACLE_PYTHON")
	if interpreter == "" {
		for _, candidate := range []string{"python", "python3", "py"} {
			if path, err := exec.LookPath(candidate); err == nil {
				interpreter = path
				break
			}
		}
	}
	if interpreter == "" {
		t.Skip("Python interpreter not found; skipping Python oracle comparison")
	}
	sourceDir := oracleSourceDir(t)

	scriptPath := filepath.Join(t.TempDir(), "oracle.py")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write oracle script: %v", err)
	}
	inputJSON, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal oracle input: %v", err)
	}

	cmd := exec.Command(interpreter, scriptPath)
	cmd.Stdin = bytes.NewReader(inputJSON)
	cmd.Env = append(oracleEnv(), "PYTHONPATH="+sourceDir, "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := stderr.String()
		var execError *exec.Error
		if errors.As(err, &execError) {
			t.Skipf("could not run Python interpreter %q (%v); skipping Python oracle comparison", interpreter, err)
		}
		if strings.Contains(message, "ModuleNotFoundError") || strings.Contains(message, "ImportError") {
			t.Skipf("Python oracle dependencies are unavailable (%v):\n%s", err, message)
		}
		t.Fatalf("python oracle failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), message)
	}
	return json.RawMessage(stdout.Bytes())
}

// oracleCall runs the oracle script and decodes its JSON output into T.
func oracleCall[T any](t *testing.T, script string, input any) T {
	t.Helper()
	raw := oracleRun(t, script, input)
	var result T
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode oracle output: %v\nraw output:\n%s", err, string(raw))
	}
	return result
}

// oracleCompareLines compares Go results with Python oracle results element
// by element, reporting every differing case.
func oracleCompareLines[T comparable](t *testing.T, label string, got, want []T) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: Go produced %d results, Python oracle produced %d", label, len(got), len(want))
	}
	limit := len(got)
	if len(want) < limit {
		limit = len(want)
	}
	for i := 0; i < limit; i++ {
		if got[i] != want[i] {
			t.Errorf("%s[%d] mismatch:\n  Go: %v\n  Py: %v", label, i, got[i], want[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Geometry oracle
// ---------------------------------------------------------------------------

const oracleGeometryScript = `
import json
import sys

from textual.geometry import Offset, Size, Region, Spacing, Shape

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def flag(value):
    return "true" if value else "false"

def pt(offset):
    x, y = offset
    return f"{x},{y}"

def reg(region):
    x, y, width, height = region
    return f"{x},{y},{width},{height}"

def sp(spacing):
    top, right, bottom, left = spacing
    return f"{top},{right},{bottom},{left}"

def fl(value):
    return f"{value:.6f}"

out = {}

out["offset_str"] = [str(Offset(x, y)) for x, y in data["offsets"]]
out["offset_props"] = []
for x, y in data["offsets"]:
    o = Offset(x, y)
    out["offset_props"].append("|".join([
        flag(bool(o)),
        pt(o.clamped),
        pt(o.transpose),
        pt(-o),
        pt(o * 3),
        pt(o * 1.5),
        pt(o * (2, -3)),
        pt(o.clamp(5, 4)),
    ]))

out["offset_pairs"] = []
for x1, y1, x2, y2 in data["offset_pairs"]:
    a, b = Offset(x1, y1), Offset(x2, y2)
    out["offset_pairs"].append("|".join([
        pt(a + b), pt(a - b), pt(a.blend(b, 0.25)), pt(a.blend(b, 0.75)),
        fl(a.get_distance_to(b)),
    ]))

out["size_str"] = [str(Size(w, h)) for w, h in data["sizes"]]
out["size_props"] = []
for w, h in data["sizes"]:
    s = Size(w, h)
    out["size_props"].append("|".join([
        flag(bool(s)),
        str(s.area),
        reg(s.region),
        ",".join(str(v) for v in s.line_range),
        pt(s.with_width(7)),
        pt(s.with_height(3)),
        pt(s.clamp_offset(Offset(10, 10))),
        pt(s.clamp_offset(Offset(-1, 2))),
        flag(s.contains(0, 0)),
        flag(s.contains(w - 1, h - 1)),
        flag(s.contains_point(Offset(2, 1))),
    ]))

out["size_pairs"] = []
for w1, h1, w2, h2 in data["size_pairs"]:
    a, b = Size(w1, h1), Size(w2, h2)
    out["size_pairs"].append("|".join([
        pt(a + b), pt(a - b),
        flag(Offset(1, 1) in a),
        flag((0, 0) in a),
        flag((-1, 0) in a),
        flag(Offset(-1, -1) in a),
    ]))

out["region_str"] = [str(Region(*r)) for r in data["regions"]]
out["region_props"] = []
for x, y, w, h in data["regions"]:
    r = Region(x, y, w, h)
    cx, cy = r.center
    out["region_props"].append("|".join([
        flag(bool(r)),
        f"{r.column_span[0]}..{r.column_span[1]}",
        f"{r.line_span[0]}..{r.line_span[1]}",
        str(r.right),
        str(r.bottom),
        str(r.area),
        pt(r.offset),
        f"{fl(cx)},{fl(cy)}",
        pt(r.bottom_left),
        pt(r.top_right),
        pt(r.bottom_right),
        pt(r.bottom_right_inclusive),
        pt(r.size),
        ",".join(str(v) for v in r.corners),
        ",".join(str(v) for v in r.column_range),
        ",".join(str(v) for v in r.line_range),
        reg(r.reset_offset),
        flag(r.contains(1, 2)),
        flag(r.contains_point(Offset(1, 2))),
    ]))

out["region_pairs"] = []
for vals in data["region_pairs"]:
    a = Region(vals[0], vals[1], vals[2], vals[3])
    b = Region(vals[4], vals[5], vals[6], vals[7])
    out["region_pairs"].append("|".join([
        reg(a.intersection(b)),
        reg(a.union(b)),
        flag(a.overlaps(b)),
        flag(a.contains_region(b)),
        sp(a.get_spacing_between(b)),
        reg(a.translate_inside(b, True, True)),
        reg(a.translate_inside(b, True, False)),
        reg(a.translate_inside(b, False, True)),
        reg(a.translate_inside(b, False, False)),
    ]))

out["region_point_ops"] = []
for vals in data["region_point_ops"]:
    x, y, w, h, px, py, ox, oy, sw, sh, cw, ch, mt, mr, mb, ml = vals
    r = Region(x, y, w, h)
    margin = Spacing(mt, mr, mb, ml)
    offset = Offset(ox, oy)
    out["region_point_ops"].append("|".join([
        flag(r.contains(px, py)),
        flag(r.contains_point(Offset(px, py))),
        flag(Region(px, py, 1, 1) in r),
        reg(r + offset),
        reg(r - offset),
        reg(r.at_offset(offset)),
        reg(r.crop_size(Size(sw, sh))),
        reg(r.expand(Size(sw, sh))),
        reg(r.translate(offset)),
        reg(r.clip(cw, ch)),
        reg(r.grow(margin)),
        reg(r.shrink(margin)),
        reg(r.inflect(1, 1, margin)),
        reg(r.inflect(-1, 1, margin)),
        reg(r.inflect(0, -1, margin)),
        reg(r.inflect()),
        reg(r.inflect(margin=margin)),
    ]))

out["region_splits"] = []
for x, y, w, h, cut_x, cut_y in data["region_splits"]:
    r = Region(x, y, w, h)
    a, b, c, d = r.split(cut_x, cut_y)
    v1, v2 = r.split_vertical(cut_x)
    h1, h2 = r.split_horizontal(cut_y)
    out["region_splits"].append("|".join([
        reg(a), reg(b), reg(c), reg(d),
        reg(v1), reg(v2), reg(h1), reg(h2),
    ]))

CONSTRAIN = ("none", "inside", "inflect")
out["region_constrains"] = []
for vals in data["region_constrains"]:
    x, y, w, h, cx, cy, cw, ch, kind_x, kind_y, mt, mr, mb, ml = vals
    r = Region(x, y, w, h)
    container = Region(cx, cy, cw, ch)
    margin = Spacing(mt, mr, mb, ml)
    out["region_constrains"].append(reg(r.constrain(CONSTRAIN[kind_x], CONSTRAIN[kind_y], margin, container)))

out["region_scrolls"] = []
for vals in data["region_scrolls"]:
    wx, wy, ww, wh, rx, ry, rw, rh, top = vals
    window = Region(wx, wy, ww, wh)
    region = Region(rx, ry, rw, rh)
    out["region_scrolls"].append(pt(Region.get_scroll_to_visible(window, region, top=bool(top))))

out["spacing_str"] = [str(Spacing(*s)) for s in data["spacings"]]
out["spacing_props"] = []
for t, r, b, l in data["spacings"]:
    s = Spacing(t, r, b, l)
    out["spacing_props"].append("|".join([
        flag(bool(s)),
        str(s.width),
        str(s.height),
        str(s.max_width),
        str(s.max_height),
        pt(s.top_left),
        pt(s.bottom_right),
        pt(s.totals),
        s.css,
    ]))

out["spacing_unpack_ints"] = [sp(Spacing.unpack(value)) for value in data["spacing_ints"]]

out["spacing_unpack_lists"] = []
for values in data["spacing_lists"]:
    try:
        result = Spacing.unpack(tuple(values))
    except ValueError as error:
        out["spacing_unpack_lists"].append("ERR:" + str(error))
    else:
        out["spacing_unpack_lists"].append(sp(result))

out["spacing_constructors"] = []
for amount in data["spacing_ints"]:
    out["spacing_constructors"].append("|".join([
        sp(Spacing.vertical(amount)),
        sp(Spacing.horizontal(amount)),
        sp(Spacing.all(amount)),
    ]))

out["spacing_pairs"] = []
for vals in data["spacing_pairs"]:
    a = Spacing(*vals[:4])
    b = Spacing(*vals[4:])
    out["spacing_pairs"].append("|".join([
        sp(a + b), sp(a - b), sp(a.grow_maximum(b)),
    ]))

out["shapes"] = []
for spec in data["shapes"]:
    shape = Shape(Region(*r) for r in spec["regions"])
    size = Size(*spec["size"])
    out["shapes"].append("|".join([
        flag(bool(shape)),
        reg(shape.bounds),
        str(shape.area),
        ";".join(reg(r) for r in shape.regions),
        shape.draw(size),
        ";".join(flag(shape.contains_point(Offset(x, y))) for x, y in spec["points"]),
        ";".join(flag(shape.overlaps(Region(*r))) for r in spec["overlaps"]),
    ]))

out["selections"] = []
for spec in data["selections"]:
    shape = Shape.selection_bounds(
        Region(*spec["container"]), Offset(*spec["start"]), Offset(*spec["end"])
    )
    size = Size(*spec["size"])
    out["selections"].append("|".join([
        flag(bool(shape)),
        reg(shape.bounds),
        str(shape.area),
        ";".join(reg(r) for r in shape.regions),
        shape.draw(size),
    ]))

sys.stdout.buffer.write(json.dumps(out).encode("utf-8"))
`

type oracleGeometryShape struct {
	Regions  [][4]int `json:"regions"`
	Size     [2]int   `json:"size"`
	Points   [][2]int `json:"points"`
	Overlaps [][4]int `json:"overlaps"`
}

type oracleGeometrySelection struct {
	Container [4]int `json:"container"`
	Start     [2]int `json:"start"`
	End       [2]int `json:"end"`
	Size      [2]int `json:"size"`
}

type oracleGeometryInput struct {
	Offsets          [][2]int                  `json:"offsets"`
	OffsetPairs      [][4]int                  `json:"offset_pairs"`
	Sizes            [][2]int                  `json:"sizes"`
	SizePairs        [][4]int                  `json:"size_pairs"`
	Regions          [][4]int                  `json:"regions"`
	RegionPairs      [][8]int                  `json:"region_pairs"`
	RegionPointOps   [][16]int                 `json:"region_point_ops"`
	RegionSplits     [][6]int                  `json:"region_splits"`
	RegionConstrains [][14]int                 `json:"region_constrains"`
	RegionScrolls    [][9]int                  `json:"region_scrolls"`
	Spacings         [][4]int                  `json:"spacings"`
	SpacingPairs     [][8]int                  `json:"spacing_pairs"`
	SpacingInts      []int                     `json:"spacing_ints"`
	SpacingLists     [][]int                   `json:"spacing_lists"`
	Shapes           []oracleGeometryShape     `json:"shapes"`
	Selections       []oracleGeometrySelection `json:"selections"`
}

type oracleGeometryOutput struct {
	OffsetStr           []string `json:"offset_str"`
	OffsetProps         []string `json:"offset_props"`
	OffsetPairs         []string `json:"offset_pairs"`
	SizeStr             []string `json:"size_str"`
	SizeProps           []string `json:"size_props"`
	SizePairs           []string `json:"size_pairs"`
	RegionStr           []string `json:"region_str"`
	RegionProps         []string `json:"region_props"`
	RegionPairs         []string `json:"region_pairs"`
	RegionPointOps      []string `json:"region_point_ops"`
	RegionSplits        []string `json:"region_splits"`
	RegionConstrains    []string `json:"region_constrains"`
	RegionScrolls       []string `json:"region_scrolls"`
	SpacingStr          []string `json:"spacing_str"`
	SpacingProps        []string `json:"spacing_props"`
	SpacingUnpackInts   []string `json:"spacing_unpack_ints"`
	SpacingUnpackLists  []string `json:"spacing_unpack_lists"`
	SpacingConstructors []string `json:"spacing_constructors"`
	SpacingPairs        []string `json:"spacing_pairs"`
	Shapes              []string `json:"shapes"`
	Selections          []string `json:"selections"`
}

func oracleGeometryInputs() oracleGeometryInput {
	return oracleGeometryInput{
		Offsets:     [][2]int{{0, 0}, {1, 2}, {-3, 5}, {4, -2}, {-1, -1}, {0, 7}, {100, -100}, {5, 4}},
		OffsetPairs: [][4]int{{0, 0, 10, -5}, {1, 2, -3, 4}, {-5, -5, 5, 5}, {3, 7, 3, 7}, {4, -2, 1, 9}, {0, 0, 0, 0}},
		Sizes:       [][2]int{{0, 0}, {1, 1}, {4, 5}, {-2, 3}, {10, 0}, {0, 7}, {3, -4}, {80, 24}},
		SizePairs:   [][4]int{{4, 5, 2, 2}, {0, 0, 3, 4}, {10, 10, 20, 20}, {3, 3, 5, 5}, {-1, -2, 3, 4}},
		Regions: [][4]int{
			{0, 0, 0, 0}, {0, 0, 10, 5}, {2, 3, 20, 10}, {-5, 4, 8, 8},
			{3, -3, 0, 5}, {1, 1, 1, 1}, {10, 10, 5, 5}, {100, 100, 50, 50},
		},
		RegionPairs: [][8]int{
			{0, 0, 10, 5, 2, 1, 5, 5},
			{2, 3, 20, 10, 5, 5, 3, 3},
			{0, 0, 10, 5, 10, 5, 2, 2},
			{0, 0, 10, 5, -5, -5, 3, 3},
			{100, 100, 50, 50, 10, 10, 20, 20},
			{1, 1, 1, 1, 1, 1, 1, 1},
			{5, 5, 5, 5, 0, 0, 5, 5},
		},
		RegionPointOps: [][16]int{
			// x, y, w, h, px, py, ox, oy, sw, sh, cw, ch, mt, mr, mb, ml
			{2, 3, 20, 10, 5, 6, 1, -2, 4, 4, 12, 8, 1, 2, 1, 0},
			{0, 0, 10, 5, 0, 0, 5, 5, 20, 20, 4, 4, 0, 0, 0, 0},
			{10, 10, 5, 5, 12, 12, -3, 4, 2, 8, 100, 100, 2, 1, 3, 4},
			{-5, -5, 6, 6, -4, -4, 2, 2, 1, 1, 3, 3, 1, 1, 1, 1},
			{1, 1, 1, 1, 2, 2, 0, 0, 5, 5, 1, 1, 4, 4, 4, 4},
		},
		RegionSplits: [][6]int{
			{0, 0, 10, 6, 4, 2},
			{2, 3, 8, 8, -3, -2},
			{0, 0, 5, 5, 0, 0},
			{1, 1, 5, 5, 10, 10},
			{0, 0, 1, 1, -1, -1},
		},
		RegionConstrains: [][14]int{
			// x, y, w, h, cx, cy, cw, ch, kindx, kindy, mt, mr, mb, ml
			{0, 0, 10, 5, 0, 0, 20, 20, 1, 1, 0, 0, 0, 0},
			{15, 15, 10, 5, 0, 0, 20, 20, 1, 1, 0, 0, 0, 0},
			{-5, -5, 10, 5, 0, 0, 20, 20, 2, 2, 0, 0, 0, 0},
			{15, 0, 10, 5, 0, 0, 20, 20, 2, 1, 1, 2, 3, 4},
			{0, 15, 10, 5, 0, 0, 20, 20, 1, 2, 1, 2, 3, 4},
			{15, 15, 10, 5, 0, 0, 20, 20, 2, 2, 1, 2, 3, 4},
			{5, 5, 10, 5, 0, 0, 20, 20, 0, 0, 0, 0, 0, 0},
			{25, 25, 10, 5, 0, 0, 20, 20, 0, 1, 1, 1, 1, 1},
			{3, 3, 4, 4, 10, 10, 30, 30, 2, 0, 2, 0, 2, 0},
			{30, 3, 4, 4, 10, 10, 30, 30, 1, 2, 0, 2, 0, 2},
		},
		RegionScrolls: [][9]int{
			// wx, wy, ww, wh, rx, ry, rw, rh, top
			{0, 0, 20, 10, 5, 2, 4, 3, 0},
			{0, 0, 20, 10, 5, 2, 4, 3, 1},
			{0, 0, 20, 10, -5, -2, 4, 3, 0},
			{0, 0, 20, 10, 30, 25, 4, 3, 0},
			{0, 0, 20, 10, 30, 25, 4, 3, 1},
			{0, 0, 20, 10, 18, 8, 4, 3, 0},
			{10, 10, 20, 10, 12, 12, 50, 50, 0},
			{0, 0, 20, 10, -100, -100, 4, 3, 1},
			{0, 0, 20, 10, 20, 10, 4, 3, 0},
		},
		Spacings: [][4]int{
			{0, 0, 0, 0}, {1, 2, 3, 4}, {1, 1, 1, 1}, {2, 2, 2, 2},
			{0, 5, 0, 5}, {3, 0, 7, 0}, {-1, 2, -3, 4},
		},
		SpacingPairs: [][8]int{
			{1, 2, 3, 4, 5, 6, 7, 8},
			{0, 0, 0, 0, 1, 1, 1, 1},
			{2, 3, 4, 5, 5, 4, 3, 2},
			{-1, 2, 0, 3, 1, -2, 4, 0},
		},
		SpacingInts:  []int{5, 0, -2},
		SpacingLists: [][]int{{}, {3}, {1, 2}, {1, 2, 3}, {1, 2, 3, 4}, {1, 2, 3, 4, 5}},
		Shapes: []oracleGeometryShape{
			{
				Regions:  [][4]int{},
				Size:     [2]int{5, 3},
				Points:   [][2]int{{0, 0}, {2, 1}},
				Overlaps: [][4]int{{0, 0, 1, 1}},
			},
			{
				Regions:  [][4]int{{1, 1, 4, 2}},
				Size:     [2]int{8, 5},
				Points:   [][2]int{{0, 0}, {1, 1}, {4, 2}, {5, 3}, {3, 1}, {6, 4}},
				Overlaps: [][4]int{{0, 0, 1, 1}, {4, 2, 1, 1}, {5, 5, 3, 3}, {100, 100, 1, 1}},
			},
			{
				Regions:  [][4]int{{0, 0, 5, 1}, {0, 1, 10, 1}, {0, 2, 3, 1}},
				Size:     [2]int{12, 4},
				Points:   [][2]int{{0, 0}, {4, 0}, {5, 0}, {9, 1}, {2, 2}, {3, 2}, {10, 2}},
				Overlaps: [][4]int{{4, 0, 2, 1}, {6, 1, 1, 1}, {9, 2, 1, 1}, {0, 3, 12, 1}},
			},
			{
				Regions:  [][4]int{{2, 2, 6, 3}, {4, 3, 6, 3}},
				Size:     [2]int{12, 8},
				Points:   [][2]int{{1, 1}, {2, 2}, {5, 4}, {7, 5}, {9, 5}, {10, 5}, {7, 6}, {4, 2}},
				Overlaps: [][4]int{{0, 0, 2, 2}, {2, 2, 1, 1}, {6, 4, 4, 2}, {10, 5, 2, 1}},
			},
		},
		Selections: []oracleGeometrySelection{
			{Container: [4]int{0, 0, 20, 10}, Start: [2]int{2, 2}, End: [2]int{8, 2}, Size: [2]int{20, 10}},
			{Container: [4]int{0, 0, 20, 10}, Start: [2]int{2, 2}, End: [2]int{8, 5}, Size: [2]int{20, 10}},
			{Container: [4]int{0, 0, 20, 10}, Start: [2]int{0, 3}, End: [2]int{20, 5}, Size: [2]int{20, 10}},
			{Container: [4]int{0, 0, 20, 10}, Start: [2]int{8, 5}, End: [2]int{2, 2}, Size: [2]int{20, 10}},
			{Container: [4]int{0, 0, 20, 10}, Start: [2]int{3, 3}, End: [2]int{3, 3}, Size: [2]int{20, 10}},
			{Container: [4]int{0, 0, 20, 10}, Start: [2]int{4, 4}, End: [2]int{10, 9}, Size: [2]int{20, 10}},
			{Container: [4]int{0, 0, 20, 10}, Start: [2]int{0, 0}, End: [2]int{20, 9}, Size: [2]int{20, 10}},
			{Container: [4]int{5, 5, 20, 10}, Start: [2]int{5, 5}, End: [2]int{25, 8}, Size: [2]int{20, 10}},
			{Container: [4]int{5, 5, 20, 10}, Start: [2]int{6, 6}, End: [2]int{26, 9}, Size: [2]int{20, 10}},
			{Container: [4]int{2, 2, 12, 6}, Start: [2]int{4, 3}, End: [2]int{10, 7}, Size: [2]int{12, 6}},
		},
	}
}

// oracleGeometryGo computes the Go side of the geometry oracle comparison.
func oracleGeometryGo(input oracleGeometryInput) oracleGeometryOutput {
	var got oracleGeometryOutput

	for _, c := range input.Offsets {
		o := txgeom.Offset{X: c[0], Y: c[1]}
		got.OffsetStr = append(got.OffsetStr, o.String())
		tx, ty := o.Transpose()
		clamped := o.Clamped()
		negated := o.Negate()
		scaled := o.Scale(2, -3)
		clamp := o.Clamp(5, 4)
		got.OffsetProps = append(got.OffsetProps, oracleJoin(
			oracleFlag(!o.IsZero()),
			oraclePoint(clamped),
			oraclePoint(txgeom.Offset{X: tx, Y: ty}),
			oraclePoint(negated),
			oraclePoint(o.Mul(3)),
			oraclePoint(o.MulFloat(1.5)),
			oraclePoint(scaled),
			oraclePoint(clamp),
		))
	}
	for _, c := range input.OffsetPairs {
		a, b := txgeom.Offset{X: c[0], Y: c[1]}, txgeom.Offset{X: c[2], Y: c[3]}
		got.OffsetPairs = append(got.OffsetPairs, oracleJoin(
			oraclePoint(a.Add(b)),
			oraclePoint(a.Sub(b)),
			oraclePoint(a.Blend(b, 0.25)),
			oraclePoint(a.Blend(b, 0.75)),
			oracleFloat(a.GetDistanceTo(b)),
		))
	}

	for _, c := range input.Sizes {
		s := txgeom.Size{Width: c[0], Height: c[1]}
		got.SizeStr = append(got.SizeStr, s.String())
		withWidth := s.WithWidth(7)
		withHeight := s.WithHeight(3)
		got.SizeProps = append(got.SizeProps, oracleJoin(
			oracleFlag(!s.IsZero()),
			strconv.Itoa(s.Area()),
			oracleRegion(s.Region()),
			oracleIterString(s.LineRange()),
			oracleSize(withWidth),
			oracleSize(withHeight),
			oraclePoint(s.ClampOffset(txgeom.Offset{X: 10, Y: 10})),
			oraclePoint(s.ClampOffset(txgeom.Offset{X: -1, Y: 2})),
			oracleFlag(s.Contains(0, 0)),
			oracleFlag(s.Contains(c[0]-1, c[1]-1)),
			oracleFlag(s.ContainsPoint(txgeom.Offset{X: 2, Y: 1})),
		))
	}
	for _, c := range input.SizePairs {
		a, b := txgeom.Size{Width: c[0], Height: c[1]}, txgeom.Size{Width: c[2], Height: c[3]}
		got.SizePairs = append(got.SizePairs, oracleJoin(
			oracleSize(a.Add(b)),
			oracleSize(a.Sub(b)),
			oracleFlag(a.ContainsPoint(txgeom.Offset{X: 1, Y: 1})),
			oracleFlag(a.Contains(0, 0)),
			oracleFlag(a.Contains(-1, 0)),
			oracleFlag(a.ContainsPoint(txgeom.Offset{X: -1, Y: -1})),
		))
	}

	for _, c := range input.Regions {
		r := txgeom.Region{X: c[0], Y: c[1], Width: c[2], Height: c[3]}
		got.RegionStr = append(got.RegionStr, r.String())
		c0, c1 := r.ColumnSpan()
		l0, l1 := r.LineSpan()
		cx, cy := r.Center()
		x0, y0, x1, y1 := r.Corners()
		size := r.Size()
		got.RegionProps = append(got.RegionProps, oracleJoin(
			oracleFlag(!r.IsZero()),
			fmt.Sprintf("%d..%d", c0, c1),
			fmt.Sprintf("%d..%d", l0, l1),
			strconv.Itoa(r.Right()),
			strconv.Itoa(r.Bottom()),
			strconv.Itoa(r.Area()),
			oraclePoint(r.Offset()),
			oracleFloat(cx)+","+oracleFloat(cy),
			oraclePoint(r.BottomLeft()),
			oraclePoint(r.TopRight()),
			oraclePoint(r.BottomRight()),
			oraclePoint(r.BottomRightInclusive()),
			oraclePoint(txgeom.Offset{X: size.Width, Y: size.Height}),
			fmt.Sprintf("%d,%d,%d,%d", x0, y0, x1, y1),
			oracleIterString(r.ColumnRange()),
			oracleIterString(r.LineRange()),
			oracleRegion(r.ResetOffset()),
			oracleFlag(r.Contains(1, 2)),
			oracleFlag(r.ContainsPoint(txgeom.Offset{X: 1, Y: 2})),
		))
	}
	for _, c := range input.RegionPairs {
		a := txgeom.Region{X: c[0], Y: c[1], Width: c[2], Height: c[3]}
		b := txgeom.Region{X: c[4], Y: c[5], Width: c[6], Height: c[7]}
		got.RegionPairs = append(got.RegionPairs, oracleJoin(
			oracleRegion(a.Intersection(b)),
			oracleRegion(a.Union(b)),
			oracleFlag(a.Overlaps(b)),
			oracleFlag(a.ContainsRegion(b)),
			oracleSpacing(a.GetSpacingBetween(b)),
			oracleRegion(a.TranslateInside(b, true, true)),
			oracleRegion(a.TranslateInside(b, true, false)),
			oracleRegion(a.TranslateInside(b, false, true)),
			oracleRegion(a.TranslateInside(b, false, false)),
		))
	}
	for _, c := range input.RegionPointOps {
		r := txgeom.Region{X: c[0], Y: c[1], Width: c[2], Height: c[3]}
		point := txgeom.Offset{X: c[4], Y: c[5]}
		offset := txgeom.Offset{X: c[6], Y: c[7]}
		size := txgeom.Size{Width: c[8], Height: c[9]}
		margin := txgeom.Spacing{Top: c[12], Right: c[13], Bottom: c[14], Left: c[15]}
		probe := txgeom.Region{X: point.X, Y: point.Y, Width: 1, Height: 1}
		got.RegionPointOps = append(got.RegionPointOps, oracleJoin(
			oracleFlag(r.Contains(point.X, point.Y)),
			oracleFlag(r.ContainsPoint(point)),
			oracleFlag(r.ContainsRegion(probe)),
			oracleRegion(r.Add(offset)),
			oracleRegion(r.Sub(offset)),
			oracleRegion(r.AtOffset(offset)),
			oracleRegion(r.CropSize(size)),
			oracleRegion(r.Expand(size)),
			oracleRegion(r.Translate(offset)),
			oracleRegion(r.Clip(c[10], c[11])),
			oracleRegion(r.Grow(margin)),
			oracleRegion(r.Shrink(margin)),
			oracleRegion(r.Inflect(1, 1, margin)),
			oracleRegion(r.Inflect(-1, 1, margin)),
			oracleRegion(r.Inflect(0, -1, margin)),
			oracleRegion(r.InflectDefault(txgeom.Spacing{})),
			oracleRegion(r.InflectDefault(margin)),
		))
	}
	for _, c := range input.RegionSplits {
		r := txgeom.Region{X: c[0], Y: c[1], Width: c[2], Height: c[3]}
		a, b, cc, d := r.Split(c[4], c[5])
		v1, v2 := r.SplitVertical(c[4])
		h1, h2 := r.SplitHorizontal(c[5])
		got.RegionSplits = append(got.RegionSplits, oracleJoin(
			oracleRegion(a), oracleRegion(b), oracleRegion(cc), oracleRegion(d),
			oracleRegion(v1), oracleRegion(v2), oracleRegion(h1), oracleRegion(h2),
		))
	}
	constrainAxes := []txgeom.ConstrainAxis{txgeom.ConstrainNone, txgeom.ConstrainInside, txgeom.ConstrainInflect}
	for _, c := range input.RegionConstrains {
		r := txgeom.Region{X: c[0], Y: c[1], Width: c[2], Height: c[3]}
		container := txgeom.Region{X: c[4], Y: c[5], Width: c[6], Height: c[7]}
		margin := txgeom.Spacing{Top: c[10], Right: c[11], Bottom: c[12], Left: c[13]}
		got.RegionConstrains = append(got.RegionConstrains, oracleRegion(
			r.Constrain(constrainAxes[c[8]], constrainAxes[c[9]], margin, container),
		))
	}
	for _, c := range input.RegionScrolls {
		window := txgeom.Region{X: c[0], Y: c[1], Width: c[2], Height: c[3]}
		region := txgeom.Region{X: c[4], Y: c[5], Width: c[6], Height: c[7]}
		got.RegionScrolls = append(got.RegionScrolls, oraclePoint(window.GetScrollToVisible(region, c[8] != 0)))
	}

	for _, c := range input.Spacings {
		s := txgeom.Spacing{Top: c[0], Right: c[1], Bottom: c[2], Left: c[3]}
		got.SpacingStr = append(got.SpacingStr, s.String())
		tlx, tly := s.TopLeft()
		brx, bry := s.BottomRight()
		th, tv := s.Totals()
		got.SpacingProps = append(got.SpacingProps, oracleJoin(
			oracleFlag(!s.IsZero()),
			strconv.Itoa(s.Width()),
			strconv.Itoa(s.Height()),
			strconv.Itoa(s.MaxWidth()),
			strconv.Itoa(s.MaxHeight()),
			oraclePoint(txgeom.Offset{X: tlx, Y: tly}),
			oraclePoint(txgeom.Offset{X: brx, Y: bry}),
			oraclePoint(txgeom.Offset{X: th, Y: tv}),
			s.CSS(),
		))
	}
	for _, value := range input.SpacingInts {
		spacing, err := txgeom.SpacingUnpack(value)
		if err != nil {
			got.SpacingUnpackInts = append(got.SpacingUnpackInts, "ERR:"+err.Error())
		} else {
			got.SpacingUnpackInts = append(got.SpacingUnpackInts, oracleSpacing(spacing))
		}
	}
	for _, values := range input.SpacingLists {
		spacing, err := txgeom.SpacingUnpack(values...)
		if err != nil {
			got.SpacingUnpackLists = append(got.SpacingUnpackLists, "ERR:"+err.Error())
		} else {
			got.SpacingUnpackLists = append(got.SpacingUnpackLists, oracleSpacing(spacing))
		}
	}
	for _, amount := range input.SpacingInts {
		got.SpacingConstructors = append(got.SpacingConstructors, oracleJoin(
			oracleSpacing(txgeom.SpacingVertical(amount)),
			oracleSpacing(txgeom.SpacingHorizontal(amount)),
			oracleSpacing(txgeom.SpacingAll(amount)),
		))
	}
	for _, c := range input.SpacingPairs {
		a := txgeom.Spacing{Top: c[0], Right: c[1], Bottom: c[2], Left: c[3]}
		b := txgeom.Spacing{Top: c[4], Right: c[5], Bottom: c[6], Left: c[7]}
		got.SpacingPairs = append(got.SpacingPairs, oracleJoin(
			oracleSpacing(a.Add(b)),
			oracleSpacing(a.Sub(b)),
			oracleSpacing(a.GrowMaximum(b)),
		))
	}

	for _, spec := range input.Shapes {
		regions := make([]txgeom.Region, len(spec.Regions))
		for index, r := range spec.Regions {
			regions[index] = txgeom.Region{X: r[0], Y: r[1], Width: r[2], Height: r[3]}
		}
		shape := txgeom.NewShape(regions)
		size := txgeom.Size{Width: spec.Size[0], Height: spec.Size[1]}
		regionStrings := make([]string, len(regions))
		for index, r := range regions {
			regionStrings[index] = oracleRegion(r)
		}
		points := make([]string, len(spec.Points))
		for index, p := range spec.Points {
			points[index] = oracleFlag(shape.ContainsPoint(txgeom.Offset{X: p[0], Y: p[1]}))
		}
		overlaps := make([]string, len(spec.Overlaps))
		for index, r := range spec.Overlaps {
			overlaps[index] = oracleFlag(shape.Overlaps(txgeom.Region{X: r[0], Y: r[1], Width: r[2], Height: r[3]}))
		}
		got.Shapes = append(got.Shapes, oracleJoin(
			oracleFlag(!shape.IsZero()),
			oracleRegion(shape.Bounds()),
			strconv.Itoa(shape.Area()),
			strings.Join(regionStrings, ";"),
			shape.Draw(size),
			strings.Join(points, ";"),
			strings.Join(overlaps, ";"),
		))
	}
	for _, spec := range input.Selections {
		container := txgeom.Region{X: spec.Container[0], Y: spec.Container[1], Width: spec.Container[2], Height: spec.Container[3]}
		start := txgeom.Offset{X: spec.Start[0], Y: spec.Start[1]}
		end := txgeom.Offset{X: spec.End[0], Y: spec.End[1]}
		shape := txgeom.ShapeSelectionBounds(container, start, end)
		size := txgeom.Size{Width: spec.Size[0], Height: spec.Size[1]}
		regions := shape.Regions()
		regionStrings := make([]string, len(regions))
		for index, r := range regions {
			regionStrings[index] = oracleRegion(r)
		}
		got.Selections = append(got.Selections, oracleJoin(
			oracleFlag(!shape.IsZero()),
			oracleRegion(shape.Bounds()),
			strconv.Itoa(shape.Area()),
			strings.Join(regionStrings, ";"),
			shape.Draw(size),
		))
	}
	return got
}

func TestOracleGeometry(t *testing.T) {
	input := oracleGeometryInputs()
	want := oracleCall[oracleGeometryOutput](t, oracleGeometryScript, input)
	got := oracleGeometryGo(input)

	compare := func(name string, got, want []string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			oracleCompareLines(t, name, got, want)
		})
	}
	compare("offset_str", got.OffsetStr, want.OffsetStr)
	compare("offset_props", got.OffsetProps, want.OffsetProps)
	compare("offset_pairs", got.OffsetPairs, want.OffsetPairs)
	compare("size_str", got.SizeStr, want.SizeStr)
	compare("size_props", got.SizeProps, want.SizeProps)
	compare("size_pairs", got.SizePairs, want.SizePairs)
	compare("region_str", got.RegionStr, want.RegionStr)
	compare("region_props", got.RegionProps, want.RegionProps)
	compare("region_pairs", got.RegionPairs, want.RegionPairs)
	compare("region_point_ops", got.RegionPointOps, want.RegionPointOps)
	compare("region_splits", got.RegionSplits, want.RegionSplits)
	compare("region_constrains", got.RegionConstrains, want.RegionConstrains)
	compare("region_scrolls", got.RegionScrolls, want.RegionScrolls)
	compare("spacing_str", got.SpacingStr, want.SpacingStr)
	compare("spacing_props", got.SpacingProps, want.SpacingProps)
	compare("spacing_unpack_ints", got.SpacingUnpackInts, want.SpacingUnpackInts)
	compare("spacing_unpack_lists", got.SpacingUnpackLists, want.SpacingUnpackLists)
	compare("spacing_constructors", got.SpacingConstructors, want.SpacingConstructors)
	compare("spacing_pairs", got.SpacingPairs, want.SpacingPairs)
	compare("shapes", got.Shapes, want.Shapes)
	compare("selections", got.Selections, want.Selections)
}

// ---------------------------------------------------------------------------
// Color oracle
// ---------------------------------------------------------------------------

const oracleColorScript = `
import json
import sys

from textual.color import Color, Gradient, Lab, lab_to_rgb, rgb_to_lab

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def flag(value):
    return "true" if value else "false"

def col(color):
    ansi = "None" if color.ansi is None else str(color.ansi)
    return f"{color.r},{color.g},{color.b},{color.a:.6f},{ansi},{flag(color.auto)}"

def make_color(spec):
    # Go stores alpha as float64, so coerce the JSON number (which decodes
    # integral floats such as 0.0 as int) to float to mirror the Go contract.
    return Color(spec["r"], spec["g"], spec["b"], float(spec["a"]), spec["ansi"], spec["auto"])

def triplet_string(triplet):
    if triplet is None:
        return "None"
    return f"{triplet.red},{triplet.green},{triplet.blue}"

def rich_color_fields(color):
    rc = color.rich_color
    number = "None" if rc.number is None else str(rc.number)
    return ",".join([
        rc.name,
        str(int(rc.type)),
        str(int(rc.system)),
        number,
        triplet_string(rc.triplet),
        flag(rc.is_system_defined),
        flag(rc.is_default),
        triplet_string(rc.get_truecolor(foreground=True)),
        triplet_string(rc.get_truecolor(foreground=False)),
    ])

def color_summary(color):
    h = color.hsl
    v = color.hsv
    r, g, b = color.rgb
    nr, ng, nb = color.normalized
    return "|".join([
        col(color),
        color.css,
        color.hex,
        color.hex6,
        f"{r},{g},{b}",
        f"{nr:.6f},{ng:.6f},{nb:.6f}",
        f"{h.h:.6f},{h.s:.6f},{h.l:.6f}",
        f"{v.h:.6f},{v.s:.6f},{v.v:.6f}",
        h.css,
        f"{color.brightness:.6f}",
        col(color.monochrome),
        col(color.clamped),
        col(color.inverse),
        flag(color.is_transparent),
        col(color.multiply_alpha(0.5)),
        col(color.with_alpha(0.25)),
        col(color.get_contrast_text()),
        col(color.get_contrast_text(0.5)),
        col(color.darken(0.2)),
        col(color.darken(0.2, 0.5)),
        col(color.lighten(0.2)),
        col(color.lighten(0.3, 0.75)),
        rich_color_fields(color),
    ])

def build_gradient(spec):
    kwargs = {} if spec["quality"] is None else {"quality": spec["quality"]}
    if spec["from_colors"]:
        return Gradient.from_colors(*spec["colors"], **kwargs)
    return Gradient(
        *list(zip(spec["positions"], spec["colors"])), **kwargs
    )

out = {}

out["parse"] = []
for text in data["parse"]:
    try:
        color = Color.parse(text)
    except Exception as error:
        suggestion = getattr(error, "suggested_color", None)
        out["parse"].append("ERR|" + type(error).__name__ + "|" + str(error) + "|" + ("None" if suggestion is None else suggestion))
    else:
        # Python's "transparent" lookup stores alpha as int 0; Go's Color.A is
        # float64, so normalize alpha to float before formatting the CSS.
        color = Color(color.r, color.g, color.b, float(color.a), color.ansi, color.auto)
        out["parse"].append(col(color) + "|" + color.css)

out["colors"] = [color_summary(make_color(spec)) for spec in data["colors"]]
out["rich_colors"] = [rich_color_fields(make_color(spec)) for spec in data["rich_colors"]]

out["pairs"] = []
for pair in data["pairs"]:
    a = make_color(pair["a"])
    b = make_color(pair["b"])
    out["pairs"].append("|".join([
        col(a.blend(b, 0.25)),
        col(a.blend(b, 0.75)),
        col(a.blend(b, 0.5, 0.3)),
        col(a.blend(b, 0.0)),
        col(a.blend(b, 1.0)),
        col(a.tint(b)),
        col(a + b),
    ]))

out["hsl"] = []
for h, s, l in data["hsl"]:
    color = Color.from_hsl(float(h), float(s), float(l))
    out["hsl"].append(col(color) + "|" + color.css + "|" + f"{color.hsl.h:.6f},{color.hsl.s:.6f},{color.hsl.l:.6f}")

out["hsv"] = []
for h, s, v in data["hsv"]:
    color = Color.from_hsv(float(h), float(s), float(v))
    out["hsv"].append(col(color) + "|" + color.css + "|" + f"{color.hsv.h:.6f},{color.hsv.s:.6f},{color.hsv.v:.6f}")

out["auto"] = []
for percentage in data["auto_alphas"]:
    color = Color.automatic(float(percentage))
    out["auto"].append(col(color) + "|" + color.css)

out["auto_default"] = col(Color.automatic()) + "|" + Color.automatic().css

out["lab"] = []
for r, g, b in data["lab_rgb"]:
    lab = rgb_to_lab(Color(r, g, b))
    out["lab"].append(f"{lab.L:.6f},{lab.a:.6f},{lab.b:.6f}")

out["lab_rgb"] = []
for l, a, b, alpha in data["labs"]:
    color = lab_to_rgb(Lab(l, a, b), alpha)
    out["lab_rgb"].append(col(color) + "|" + color.css)

out["gradients"] = []
for spec in data["gradients"]:
    gradient = build_gradient(spec)
    parts = [col(gradient.get_color(position)) for position in spec["queries"]]
    parts.extend(col(color) for color in gradient.colors)
    out["gradients"].append("|".join(parts))

out["gradient_errors"] = []
for spec in data["gradient_errors"]:
    try:
        build_gradient(spec)
    except Exception as error:
        out["gradient_errors"].append(type(error).__name__ + "|" + str(error))
    else:
        out["gradient_errors"].append("OK")

sys.stdout.buffer.write(json.dumps(out).encode("utf-8"))
`

type oracleColorSpec struct {
	R    int     `json:"r"`
	G    int     `json:"g"`
	B    int     `json:"b"`
	A    float64 `json:"a"`
	ANSI *int    `json:"ansi"`
	Auto bool    `json:"auto"`
}

func (spec oracleColorSpec) color() txcolor.Color {
	color := txcolor.Color{R: spec.R, G: spec.G, B: spec.B, A: spec.A, Auto: spec.Auto}
	if spec.ANSI != nil {
		color.ANSI = txcolor.ANSIIndex{Set: true, Index: *spec.ANSI}
	}
	return color
}

type oracleColorPair struct {
	A oracleColorSpec `json:"a"`
	B oracleColorSpec `json:"b"`
}

type oracleGradientSpec struct {
	FromColors bool      `json:"from_colors"`
	Positions  []float64 `json:"positions"`
	Colors     []string  `json:"colors"`
	Quality    *int      `json:"quality"`
	Queries    []float64 `json:"queries"`
}

type oracleColorInput struct {
	Parse          []string             `json:"parse"`
	Colors         []oracleColorSpec    `json:"colors"`
	RichColors     []oracleColorSpec    `json:"rich_colors"`
	Pairs          []oracleColorPair    `json:"pairs"`
	HSL            [][3]float64         `json:"hsl"`
	HSV            [][3]float64         `json:"hsv"`
	AutoAlphas     []float64            `json:"auto_alphas"`
	LabRGB         [][3]int             `json:"lab_rgb"`
	Labs           [][4]float64         `json:"labs"`
	Gradients      []oracleGradientSpec `json:"gradients"`
	GradientErrors []oracleGradientSpec `json:"gradient_errors"`
}

type oracleColorOutput struct {
	Parse          []string `json:"parse"`
	Colors         []string `json:"colors"`
	RichColors     []string `json:"rich_colors"`
	Pairs          []string `json:"pairs"`
	HSL            []string `json:"hsl"`
	HSV            []string `json:"hsv"`
	Auto           []string `json:"auto"`
	AutoDefault    string   `json:"auto_default"`
	Lab            []string `json:"lab"`
	LabRGB         []string `json:"lab_rgb"`
	Gradients      []string `json:"gradients"`
	GradientErrors []string `json:"gradient_errors"`
}

func oracleIntPtr(value int) *int {
	return &value
}

func oracleColorInputs() oracleColorInput {
	alphaYes := oracleIntPtr(1)
	alphaNo := oracleIntPtr(-1)
	base := oracleColorSpec{R: 10, G: 20, B: 30, A: 1.0}
	red := oracleColorSpec{R: 255, G: 0, B: 0, A: 1.0}
	ansiRed := oracleColorSpec{R: 128, G: 0, B: 0, A: 1.0, ANSI: alphaYes}
	ansiDefault := oracleColorSpec{R: 0, G: 0, B: 0, A: 1.0, ANSI: alphaNo}
	autoOpaque := oracleColorSpec{R: 0, G: 0, B: 0, A: 1.0, Auto: true}
	autoHalf := oracleColorSpec{R: 0, G: 0, B: 0, A: 0.5, Auto: true}
	return oracleColorInput{
		Parse: []string{
			"red", "blue", "rebeccapurple", "transparent", "white", "black", "orange", "grey", "gray", "dodgerblue",
			"#f00", "#f00f", "#ff0000", "#ff000080", "#FF0000", "#abCDef", "#0f08",
			"rgb(1,2,3)", "rgb(1, 2, 3)", "rgb(300, -5, 10)", "rgb(1.7, 2.9, 3.1)",
			"rgba(1,2,3,0.5)", "rgba(1,2,3,2)", "rgba(1,2,3,-1)", "rgb(1,2,3,0.5)",
			"hsl(120, 50%, 50%)", "hsl(-60, 100%, 25%)", "hsla(120,50%,50%,0.5)", "hsl(0, 0%, 0%)", "hsl(360, 100%, 100%)",
			"ansi_default", "ansi_red", "ansi_bright_white", "ansi_black", "ansi_bright_black",
			"notacolor", "redd", "blu", "#ggg", "#12345", "rgb(1,2)", "rgb(1,2,3", "hsl(1,2,3)", "rgbx(1,2,3)",
			"ansi_redd", "ansi_", "ansi_red ", " red", "Red", "auto", "rgb(1, 2, 3) ",
			"rgb(nan, 1, 2)", "hsl(120, 50, 50)", "", "rgb(1,2,3)\n", "#ff0000\n",
		},
		Colors: []oracleColorSpec{
			{R: 0, G: 0, B: 0, A: 1.0},
			{R: 255, G: 255, B: 255, A: 1.0},
			red,
			base,
			{R: 10, G: 20, B: 30, A: 0.5},
			{R: 10, G: 20, B: 30, A: 0.0},
			{R: 300, G: -5, B: 10, A: 2.0},
			{R: 1, G: 2, B: 3, A: -1.0},
			ansiRed,
			ansiDefault,
			{R: 128, G: 128, B: 0, A: 1.0, ANSI: oracleIntPtr(3)},
			{R: 192, G: 192, B: 192, A: 1.0, ANSI: oracleIntPtr(7)},
			{R: 255, G: 255, B: 255, A: 1.0, ANSI: oracleIntPtr(15)},
			autoOpaque,
			autoHalf,
			{R: 10, G: 20, B: 30, A: 0.333, Auto: true},
			{R: 255, G: 0, B: 0, A: 0.5, ANSI: alphaYes},
			{R: 100, G: 50, B: 25, A: 0.5},
			{R: 64, G: 128, B: 192, A: 0.25},
			{R: 7, G: 99, B: 250, A: 0.999},
		},
		RichColors: []oracleColorSpec{
			{R: 0, G: 0, B: 0, A: 1.0, ANSI: oracleIntPtr(16)},
			{R: 0, G: 0, B: 0, A: 1.0, ANSI: oracleIntPtr(200)},
			{R: 0, G: 0, B: 0, A: 1.0, ANSI: oracleIntPtr(255)},
			{R: 0, G: 0, B: 0, A: 1.0, ANSI: oracleIntPtr(100)},
			{R: 0, G: 0, B: 0, A: 1.0, ANSI: oracleIntPtr(8)},
			{R: 0, G: 0, B: 0, A: 1.0, ANSI: alphaNo},
			{R: 12, G: 34, B: 56, A: 1.0},
		},
		Pairs: []oracleColorPair{
			{A: red, B: base},
			{A: base, B: red},
			{A: base, B: oracleColorSpec{R: 10, G: 20, B: 30, A: 0.5}},
			{A: oracleColorSpec{R: 10, G: 20, B: 30, A: 0.5}, B: oracleColorSpec{R: 200, G: 100, B: 50, A: 0.75}},
			{A: red, B: autoHalf},
			{A: base, B: autoOpaque},
			{A: red, B: ansiRed},
			{A: ansiRed, B: red},
			{A: ansiRed, B: ansiDefault},
			{A: ansiDefault, B: red},
			{A: base, B: oracleColorSpec{R: 300, G: -5, B: 10, A: 2.0}},
			{A: autoHalf, B: oracleColorSpec{R: 1, G: 2, B: 3, A: 0.25}},
			{A: oracleColorSpec{R: 100, G: 50, B: 25, A: 0.5}, B: oracleColorSpec{R: 100, G: 50, B: 25, A: 0.5}},
		},
		HSL: [][3]float64{
			{0, 1, 0.5}, {120.0 / 360, 0.5, 0.5}, {0.2, 0.8, 0.3}, {0.9, 0.25, 0.75},
			{1.0, 1.0, 1.0}, {-0.1, 0.5, 0.5}, {0.5, 1.5, 0.5}, {0.33, 0.0, 0.5}, {0.75, 1, 0}, {0.75, 1, 1},
		},
		HSV: [][3]float64{
			{0, 1, 1}, {120.0 / 360, 0.5, 0.5}, {0.2, 0.8, 0.3}, {0.9, 0.25, 0.75},
			{1.0, 1.0, 1.0}, {-0.1, 0.5, 0.5}, {0.5, 1.5, 0.5}, {0.33, 0.0, 0.5}, {0.75, 1, 0},
		},
		AutoAlphas: []float64{100, 50, 12.5, 33.333, -5, 150, 0},
		LabRGB: [][3]int{
			{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {10, 20, 30}, {128, 128, 128},
			{0, 0, 0}, {255, 255, 255}, {1, 2, 3}, {200, 150, 100},
		},
		Labs: [][4]float64{
			{50, 20, 30, 1.0}, {0, 0, 0, 1.0}, {100, 0, 0, 0.5},
			{73.5, -20.25, 40.75, 1.0}, {50, 127, -127, 0.25},
		},
		Gradients: []oracleGradientSpec{
			{
				Positions: []float64{0.0, 1.0}, Colors: []string{"red", "blue"},
				Quality: oracleIntPtr(8), Queries: []float64{0, 0.1, 0.5, 0.99, -0.2, 1.5},
			},
			{
				Positions: []float64{0.0, 0.3, 0.6, 1.0}, Colors: []string{"red", "green", "blue", "white"},
				Quality: oracleIntPtr(13), Queries: []float64{0, 0.15, 0.3, 0.45, 0.6, 0.8, 1},
			},
			{
				FromColors: true, Colors: []string{"red", "green", "blue"},
				Quality: oracleIntPtr(5), Queries: []float64{0, 0.25, 0.5, 0.75, 1},
			},
			{
				Positions: []float64{1.0, 0.0}, Colors: []string{"blue", "red"},
				Quality: oracleIntPtr(11), Queries: []float64{0, 0.5, 1},
			},
			{
				FromColors: true, Colors: []string{"#ff0000", "#0000ff"},
				Queries: []float64{0, 0.33, 0.5, 0.66, 1},
			},
			{
				Positions: []float64{0.0, 0.5, 0.5, 1.0}, Colors: []string{"red", "green", "green", "blue"},
				Quality: oracleIntPtr(9), Queries: []float64{0, 0.25, 0.5, 0.75, 1},
			},
			{
				Positions: []float64{0.0, 1.0}, Colors: []string{"black", "white"},
				Quality: oracleIntPtr(2), Queries: []float64{0, 0.5, 1},
			},
			{
				Positions: []float64{0.0, 0.5, 1.0}, Colors: []string{"#112233", "#445566", "#778899"},
				Quality: oracleIntPtr(17), Queries: []float64{0, 0.2, 0.5, 0.7, 1},
			},
			{
				Positions: []float64{0.0, 1.0}, Colors: []string{"rgba(255,0,0,0.5)", "rgb(0,0,255)"},
				Quality: oracleIntPtr(7), Queries: []float64{0, 0.5, 1},
			},
			{
				FromColors: true, Colors: []string{"ansi_red", "ansi_blue"},
				Quality: oracleIntPtr(5), Queries: []float64{0, 0.5, 1},
			},
			{
				FromColors: true, Colors: []string{"transparent", "red", "blue"},
				Quality: oracleIntPtr(5), Queries: []float64{0, 0.5, 1},
			},
		},
		GradientErrors: []oracleGradientSpec{
			{FromColors: true, Colors: []string{"red"}},
			{FromColors: true, Colors: []string{}},
			{Positions: []float64{0.0}, Colors: []string{"red"}},
			{Positions: []float64{0.5, 1.0}, Colors: []string{"red", "blue"}},
			{Positions: []float64{0.0, 0.5}, Colors: []string{"red", "blue"}},
			{FromColors: true, Colors: []string{"red", "notacolor"}},
			{Positions: []float64{0.0, 1.0}, Colors: []string{"notacolor", "blue"}},
			{Positions: []float64{1.0, 0.5}, Colors: []string{"red", "blue"}},
			{Positions: []float64{0.0, 1.0}, Colors: []string{"red"}},
			{Positions: []float64{}, Colors: []string{}},
		},
	}
}

func oracleColorString(color txcolor.Color) string {
	ansi := "None"
	if color.ANSI.Set {
		ansi = strconv.Itoa(color.ANSI.Index)
	}
	return fmt.Sprintf("%d,%d,%d,%.6f,%s,%s", color.R, color.G, color.B, color.A, ansi, oracleFlag(color.Auto))
}

func oracleTripletString(triplet txcolor.RichColorTriplet) string {
	return fmt.Sprintf("%d,%d,%d", triplet.Red, triplet.Green, triplet.Blue)
}

func oracleRichColorString(color txcolor.Color) string {
	rc := color.RichColor()
	number := "None"
	if rc.Number != nil {
		number = strconv.Itoa(*rc.Number)
	}
	triplet := "None"
	if rc.Triplet != nil {
		triplet = oracleTripletString(*rc.Triplet)
	}
	foreground := oracleTripletString(rc.GetTruecolor(nil, true))
	background := oracleTripletString(rc.GetTruecolor(nil, false))
	return strings.Join([]string{
		rc.Name,
		strconv.Itoa(int(rc.Type)),
		strconv.Itoa(int(rc.System())),
		number,
		triplet,
		oracleFlag(rc.IsSystemDefined()),
		oracleFlag(rc.IsDefault()),
		foreground,
		background,
	}, ",")
}

func oracleColorSummary(color txcolor.Color) string {
	hsl := color.HSL()
	hsv := color.HSV()
	r, g, b := color.RGB()
	nr, ng, nb := color.Normalized()
	return oracleJoin(
		oracleColorString(color),
		color.CSS(),
		color.Hex(),
		color.Hex6(),
		fmt.Sprintf("%d,%d,%d", r, g, b),
		oracleFloat(nr)+","+oracleFloat(ng)+","+oracleFloat(nb),
		oracleFloat(hsl.H)+","+oracleFloat(hsl.S)+","+oracleFloat(hsl.L),
		oracleFloat(hsv.H)+","+oracleFloat(hsv.S)+","+oracleFloat(hsv.V),
		hsl.CSS(),
		oracleFloat(color.Brightness()),
		oracleColorString(color.Monochrome()),
		oracleColorString(color.Clamped()),
		oracleColorString(color.Inverse()),
		oracleFlag(color.IsTransparent()),
		oracleColorString(color.MultiplyAlpha(0.5)),
		oracleColorString(color.WithAlpha(0.25)),
		oracleColorString(color.GetContrastText()),
		oracleColorString(color.GetContrastText(0.5)),
		oracleColorString(color.Darken(0.2)),
		oracleColorString(color.Darken(0.2, 0.5)),
		oracleColorString(color.Lighten(0.2)),
		oracleColorString(color.Lighten(0.3, 0.75)),
		oracleRichColorString(color),
	)
}

func oracleBuildGradient(spec oracleGradientSpec) (*txcolor.Gradient, error) {
	options := []txcolor.GradientOption{}
	if spec.Quality != nil {
		options = append(options, txcolor.WithGradientQuality(*spec.Quality))
	}
	if spec.FromColors {
		colors := make([]txcolor.Color, len(spec.Colors))
		for index, text := range spec.Colors {
			color, err := txcolor.ParseColor(text)
			if err != nil {
				return nil, err
			}
			colors[index] = color
		}
		return txcolor.GradientFromColors(colors, options...)
	}
	count := len(spec.Positions)
	if len(spec.Colors) < count {
		count = len(spec.Colors)
	}
	stops := make([]txcolor.GradientStop, 0, count)
	for index := 0; index < count; index++ {
		stop, err := txcolor.ParseGradientStop(spec.Positions[index], spec.Colors[index])
		if err != nil {
			return nil, err
		}
		stops = append(stops, stop)
	}
	return txcolor.NewGradient(stops, options...)
}

func oracleGradientError(err error) string {
	var parseError *txcolor.ColorParseError
	if errors.As(err, &parseError) {
		return "ColorParseError|" + parseError.Error()
	}
	return "ValueError|" + err.Error()
}

// oracleColorGo computes the Go side of the color oracle comparison.
func oracleColorGo(t *testing.T, input oracleColorInput) oracleColorOutput {
	t.Helper()
	var got oracleColorOutput

	for _, text := range input.Parse {
		color, err := txcolor.ParseColor(text)
		if err != nil {
			var parseError *txcolor.ColorParseError
			if errors.As(err, &parseError) {
				suggestion := "None"
				if parseError.SuggestedColor != "" {
					suggestion = parseError.SuggestedColor
				}
				got.Parse = append(got.Parse, "ERR|ColorParseError|"+parseError.Error()+"|"+suggestion)
				continue
			}
			got.Parse = append(got.Parse, "ERR|"+fmt.Sprintf("%T", err)+"|"+err.Error()+"|None")
			continue
		}
		got.Parse = append(got.Parse, oracleColorString(color)+"|"+color.CSS())
	}

	for _, spec := range input.Colors {
		got.Colors = append(got.Colors, oracleColorSummary(spec.color()))
	}
	for _, spec := range input.RichColors {
		got.RichColors = append(got.RichColors, oracleRichColorString(spec.color()))
	}

	for _, pair := range input.Pairs {
		a, b := pair.A.color(), pair.B.color()
		got.Pairs = append(got.Pairs, oracleJoin(
			oracleColorString(a.Blend(b, 0.25)),
			oracleColorString(a.Blend(b, 0.75)),
			oracleColorString(a.Blend(b, 0.5, 0.3)),
			oracleColorString(a.Blend(b, 0.0)),
			oracleColorString(a.Blend(b, 1.0)),
			oracleColorString(a.Tint(b)),
			oracleColorString(a.Add(b)),
		))
	}

	for _, c := range input.HSL {
		color := txcolor.FromHSL(c[0], c[1], c[2])
		hsl := color.HSL()
		got.HSL = append(got.HSL, oracleJoin(
			oracleColorString(color),
			color.CSS(),
			oracleFloat(hsl.H)+","+oracleFloat(hsl.S)+","+oracleFloat(hsl.L),
		))
	}
	for _, c := range input.HSV {
		color := txcolor.FromHSV(c[0], c[1], c[2])
		hsv := color.HSV()
		got.HSV = append(got.HSV, oracleJoin(
			oracleColorString(color),
			color.CSS(),
			oracleFloat(hsv.H)+","+oracleFloat(hsv.S)+","+oracleFloat(hsv.V),
		))
	}
	for _, percentage := range input.AutoAlphas {
		color := txcolor.Automatic(percentage)
		got.Auto = append(got.Auto, oracleJoin(oracleColorString(color), color.CSS()))
	}
	defaultAuto := txcolor.Automatic()
	got.AutoDefault = oracleJoin(oracleColorString(defaultAuto), defaultAuto.CSS())

	for _, c := range input.LabRGB {
		lab := txcolor.RGBToLab(txcolor.Color{R: c[0], G: c[1], B: c[2], A: 1.0})
		got.Lab = append(got.Lab, oracleFloat(lab.L)+","+oracleFloat(lab.A)+","+oracleFloat(lab.B))
	}
	for _, c := range input.Labs {
		color := txcolor.LabToRGB(txcolor.Lab{L: c[0], A: c[1], B: c[2]}, c[3])
		got.LabRGB = append(got.LabRGB, oracleJoin(oracleColorString(color), color.CSS()))
	}

	for _, spec := range input.Gradients {
		gradient, err := oracleBuildGradient(spec)
		if err != nil {
			t.Fatalf("gradient %+v unexpectedly failed: %v", spec, err)
		}
		parts := make([]string, 0, len(spec.Queries)+len(gradient.Colors()))
		for _, position := range spec.Queries {
			parts = append(parts, oracleColorString(gradient.GetColor(position)))
		}
		for _, color := range gradient.Colors() {
			parts = append(parts, oracleColorString(color))
		}
		got.Gradients = append(got.Gradients, strings.Join(parts, "|"))
	}
	for _, spec := range input.GradientErrors {
		_, err := oracleBuildGradient(spec)
		if err != nil {
			got.GradientErrors = append(got.GradientErrors, oracleGradientError(err))
		} else {
			got.GradientErrors = append(got.GradientErrors, "OK")
		}
	}
	return got
}

func TestOracleColor(t *testing.T) {
	input := oracleColorInputs()
	want := oracleCall[oracleColorOutput](t, oracleColorScript, input)
	got := oracleColorGo(t, input)

	compare := func(name string, got, want []string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			oracleCompareLines(t, name, got, want)
		})
	}
	compare("parse", got.Parse, want.Parse)
	compare("colors", got.Colors, want.Colors)
	compare("rich_colors", got.RichColors, want.RichColors)
	compare("pairs", got.Pairs, want.Pairs)
	compare("hsl", got.HSL, want.HSL)
	compare("hsv", got.HSV, want.HSV)
	compare("auto", got.Auto, want.Auto)
	if got.AutoDefault != want.AutoDefault {
		t.Errorf("auto_default mismatch:\n  Go: %s\n  Py: %s", got.AutoDefault, want.AutoDefault)
	}
	compare("lab", got.Lab, want.Lab)
	compare("lab_rgb", got.LabRGB, want.LabRGB)
	compare("gradients", got.Gradients, want.Gradients)
	compare("gradient_errors", got.GradientErrors, want.GradientErrors)
}

// ---------------------------------------------------------------------------
// Keys oracle
// ---------------------------------------------------------------------------

const oracleKeysScript = `
import json
import sys

from textual.keys import (
    ASCII_KEY_NAMES,
    KEY_ALIASES,
    KEY_DISPLAY_ALIASES,
    KEY_NAME_REPLACEMENTS,
    KEY_TO_UNICODE_NAME,
    REPLACED_KEYS,
    Keys,
    _character_to_key,
    _get_key_aliases,
    _get_unicode_name_from_key,
    _normalize_key_list,
    format_key,
    key_to_character,
)

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def char_optional(value):
    return "None" if value is None else "C:" + value

def key_to_char_summary(key):
    return char_optional(key_to_character(key))

codepoints = (
    list(range(0, 128))
    + list(range(160, 256))
    + [
        0x0131, 0x0152, 0x0153, 0x0178, 0x0192, 0x0391, 0x03B1, 0x03C9,
        0x0410, 0x0430, 0x05D0, 0x0627, 0x0905, 0x0E01, 0x1E9E, 0x2003,
        0x200B, 0x2013, 0x2014, 0x2018, 0x2019, 0x201C, 0x201D, 0x2026,
        0x20AC, 0x2122, 0x2190, 0x2192, 0x2212, 0x2260, 0x2603, 0x2713,
        0x3042, 0x4E2D, 0xAC00, 0xFB01, 0xFE0F, 0xFFFD, 0x1F600, 0x1F680,
        0x1F4A9,
    ]
)
characters = [chr(codepoint) for codepoint in codepoints]

out = {}
out["enum_values"] = [key.value for key in Keys]
out["enum_format"] = [format_key(key.value) for key in Keys]
out["enum_to_char"] = [key_to_char_summary(key.value) for key in Keys]
out["enum_unicode_names"] = [_get_unicode_name_from_key(key.value) for key in Keys]
out["enum_aliases"] = [",".join(_get_key_aliases(key.value)) for key in Keys]

out["char_values"] = characters
out["char_keys"] = [_character_to_key(character) for character in characters]
out["char_format_keys"] = [format_key(key) for key in out["char_keys"]]
out["char_reverse"] = [key_to_char_summary(key) for key in out["char_keys"]]
out["char_unicode_names"] = [_get_unicode_name_from_key(key) for key in out["char_keys"]]

out["format_keys"] = [format_key(key) for key in data["format_keys"]]
out["key_to_char"] = [key_to_char_summary(key) for key in data["key_to_char"]]
out["characters"] = [_character_to_key(character) for character in data["characters"]]
out["normalize"] = [_normalize_key_list(keys) for keys in data["normalize"]]
out["aliases"] = [",".join(_get_key_aliases(key)) for key in data["aliases"]]
out["unicode_names"] = [_get_unicode_name_from_key(key) for key in data["unicode_names"]]

out["name_replacements"] = KEY_NAME_REPLACEMENTS
out["replaced_keys"] = REPLACED_KEYS
out["key_to_unicode_name"] = KEY_TO_UNICODE_NAME
out["key_aliases"] = KEY_ALIASES
out["key_display_aliases"] = KEY_DISPLAY_ALIASES
out["ascii_key_names"] = ASCII_KEY_NAMES

sys.stdout.buffer.write(json.dumps(out).encode("utf-8"))
`

type oracleKeysInput struct {
	FormatKeys   []string `json:"format_keys"`
	KeyToChar    []string `json:"key_to_char"`
	Characters   []string `json:"characters"`
	Normalize    []string `json:"normalize"`
	Aliases      []string `json:"aliases"`
	UnicodeNames []string `json:"unicode_names"`
}

type oracleKeysOutput struct {
	EnumValues        []string            `json:"enum_values"`
	EnumFormat        []string            `json:"enum_format"`
	EnumToChar        []string            `json:"enum_to_char"`
	EnumUnicodeNames  []string            `json:"enum_unicode_names"`
	EnumAliases       []string            `json:"enum_aliases"`
	CharValues        []string            `json:"char_values"`
	CharKeys          []string            `json:"char_keys"`
	CharFormatKeys    []string            `json:"char_format_keys"`
	CharReverse       []string            `json:"char_reverse"`
	CharUnicodeNames  []string            `json:"char_unicode_names"`
	FormatKeys        []string            `json:"format_keys"`
	KeyToChar         []string            `json:"key_to_char"`
	Characters        []string            `json:"characters"`
	Normalize         []string            `json:"normalize"`
	Aliases           []string            `json:"aliases"`
	UnicodeNames      []string            `json:"unicode_names"`
	NameReplacements  map[string]string   `json:"name_replacements"`
	ReplacedKeys      map[string]string   `json:"replaced_keys"`
	KeyToUnicodeName  map[string]string   `json:"key_to_unicode_name"`
	KeyAliases        map[string][]string `json:"key_aliases"`
	KeyDisplayAliases map[string]string   `json:"key_display_aliases"`
	ASCIIKeyNames     map[string]string   `json:"ascii_key_names"`
}

func oracleKeysInputs() oracleKeysInput {
	return oracleKeysInput{
		FormatKeys: []string{
			"ctrl+a", "shift+tab", "enter", "escape", "up", "down", "left", "right",
			"backspace", "tab", "space", "pageup", "pagedown", "delete", "minus",
			"exclamation_mark", "commercial_at", "plus_sign", "solidus",
			"reverse_solidus", "hyphen_minus", "low_line", "question_mark",
			"a", "A", "1", "é", "中文", "😀", "f1", "ctrl+shift+left", "home",
			"insert", "return", "ctrl+m", "newline", "ctrl+space", "ctrl+i",
			"ctrl+left_square_brace", "plus", "slash", "backslash", "at",
			"underscore", "totally_unknown", "", "\t", "\n", "\x1b", " ",
			"ctrl+@", "ctrl+right_square_bracket", "ctrl+circumflex_accent",
			"ctrl+underscore", "ctrl+backslash", "shift+escape",
		},
		KeyToChar: []string{
			"a", "A", "1", " ", "!", "@", "#", "$", "%", "^", "&", "*", "(", ")",
			"+", "=", "[", "]", "{", "}", "\\", "|", ";", ":", "'", "\"", ",", ".",
			"<", ">", "/", "?", "`", "~", "\t", "\n", "\r", "\x00", "\x1b", "\x7f",
			"é", "中", "€", "😀", "ß", "Ω", "µ", "¡", "§", "±", "×", "÷", "→",
			"•", "™", "–", "≠", "«", "°", "·", "…",
			"space", "tab", "enter", "escape", "up", "exclamation_mark",
			"commercial_at", "left_square_bracket", "question_mark",
			"copyright_sign", "greek_small_letter_alpha", "latin_small_letter_a",
			"sigmas", "zero_width_space", "replacement_character",
			"ctrl+a", "shift+a", "a+b", "+", "", "nosuchname",
		},
		Characters: []string{
			"a", "A", "z", "0", "9", "_", "-", " ", "!", "@", "#", "$", "%", "^",
			"&", "*", "(", ")", "+", "=", "[", "]", "{", "}", "\\", "|", ";", ":",
			"'", "\"", ",", ".", "<", ">", "/", "?", "`", "~", "\t", "\n", "\r",
			"\x00", "\x1b", "\x7f", "é", "中", "€", "😀", "ß", "Ω", "µ", "¡",
			"§", "±", "×", "÷", "→", "•", "™", "–", "≠", "«", "°", "·", "…",
			"\u00a0", "\u200b", "ab", "hello", " ", " ",
		},
		Normalize: []string{
			"a,b,c", "a, b , c", "ctrl+a,a", "A", ",", "", "x, enter, y", "a,,b",
			" , ", "escape,a", "space,tab", "1,2,3", "!,@,#",
		},
		Aliases: []string{
			"tab", "enter", "escape", "ctrl+at", "ctrl+j", "ctrl+a", "foo", "",
			"ctrl+i", "ctrl+m", "ctrl+space", "newline", "ctrl+left_square_brace",
		},
		UnicodeNames: []string{
			"exclamation_mark", "plus_sign", "hyphen_minus", "commercial_at",
			"solidus", "reverse_solidus", "low_line", "enter", "up", "a", "$",
			"copyright_sign", "latin_small_letter_a", "greek_small_letter_alpha",
			"unknown_key", "", "zero_width_space", "replacement_character",
		},
	}
}

// oracleOptionalChar formats the Go (character, ok) pair like the Python
// oracle: "None" when there is no character, otherwise "C:" + character.
func oracleOptionalChar(character string, ok bool) string {
	if !ok {
		return "None"
	}
	return "C:" + character
}

func TestOracleKeys(t *testing.T) {
	input := oracleKeysInputs()
	py := oracleCall[oracleKeysOutput](t, oracleKeysScript, input)

	if len(py.EnumValues) == 0 {
		t.Fatal("python oracle returned no Keys enum values")
	}
	// Every Python Keys enum member must behave identically in Go.
	enumFormat := make([]string, len(py.EnumValues))
	enumToChar := make([]string, len(py.EnumValues))
	enumUnicodeNames := make([]string, len(py.EnumValues))
	enumAliases := make([]string, len(py.EnumValues))
	for index, key := range py.EnumValues {
		enumFormat[index] = txkeys.FormatKey(key)
		character, ok := txkeys.KeyToCharacter(key)
		enumToChar[index] = oracleOptionalChar(character, ok)
		enumUnicodeNames[index] = txkeys.GetUnicodeNameFromKey(key)
		enumAliases[index] = strings.Join(txkeys.GetKeyAliases(key), ",")
	}
	t.Run("enum_format", func(t *testing.T) { oracleCompareLines(t, "enum_format", enumFormat, py.EnumFormat) })
	t.Run("enum_to_char", func(t *testing.T) { oracleCompareLines(t, "enum_to_char", enumToChar, py.EnumToChar) })
	t.Run("enum_unicode_names", func(t *testing.T) {
		oracleCompareLines(t, "enum_unicode_names", enumUnicodeNames, py.EnumUnicodeNames)
	})
	t.Run("enum_aliases", func(t *testing.T) { oracleCompareLines(t, "enum_aliases", enumAliases, py.EnumAliases) })

	// Exercise CharacterToKey, FormatKey, KeyToCharacter and
	// GetUnicodeNameFromKey over a broad range of Unicode code points.
	charKeys := make([]string, len(py.CharValues))
	charFormatKeys := make([]string, len(py.CharValues))
	charReverse := make([]string, len(py.CharValues))
	charUnicodeNames := make([]string, len(py.CharValues))
	for index, character := range py.CharValues {
		key := txkeys.CharacterToKey(character)
		charKeys[index] = key
		charFormatKeys[index] = txkeys.FormatKey(key)
		reverse, ok := txkeys.KeyToCharacter(key)
		charReverse[index] = oracleOptionalChar(reverse, ok)
		charUnicodeNames[index] = txkeys.GetUnicodeNameFromKey(key)
	}
	t.Run("char_keys", func(t *testing.T) { oracleCompareLines(t, "char_keys", charKeys, py.CharKeys) })
	t.Run("char_format_keys", func(t *testing.T) {
		oracleCompareLines(t, "char_format_keys", charFormatKeys, py.CharFormatKeys)
	})
	t.Run("char_reverse", func(t *testing.T) { oracleCompareLines(t, "char_reverse", charReverse, py.CharReverse) })
	t.Run("char_unicode_names", func(t *testing.T) {
		oracleCompareLines(t, "char_unicode_names", charUnicodeNames, py.CharUnicodeNames)
	})

	// Explicit inputs defined in Go.
	formatKeys := make([]string, len(input.FormatKeys))
	for index, key := range input.FormatKeys {
		formatKeys[index] = txkeys.FormatKey(key)
	}
	t.Run("format_keys", func(t *testing.T) { oracleCompareLines(t, "format_keys", formatKeys, py.FormatKeys) })

	keyToChar := make([]string, len(input.KeyToChar))
	for index, key := range input.KeyToChar {
		character, ok := txkeys.KeyToCharacter(key)
		keyToChar[index] = oracleOptionalChar(character, ok)
	}
	t.Run("key_to_char", func(t *testing.T) { oracleCompareLines(t, "key_to_char", keyToChar, py.KeyToChar) })

	characters := make([]string, len(input.Characters))
	for index, character := range input.Characters {
		characters[index] = txkeys.CharacterToKey(character)
	}
	t.Run("characters", func(t *testing.T) { oracleCompareLines(t, "characters", characters, py.Characters) })

	normalize := make([]string, len(input.Normalize))
	for index, keys := range input.Normalize {
		normalize[index] = txkeys.NormalizeKeyList(keys)
	}
	t.Run("normalize", func(t *testing.T) { oracleCompareLines(t, "normalize", normalize, py.Normalize) })

	aliases := make([]string, len(input.Aliases))
	for index, key := range input.Aliases {
		aliases[index] = strings.Join(txkeys.GetKeyAliases(key), ",")
	}
	t.Run("aliases", func(t *testing.T) { oracleCompareLines(t, "aliases", aliases, py.Aliases) })

	unicodeNames := make([]string, len(input.UnicodeNames))
	for index, key := range input.UnicodeNames {
		unicodeNames[index] = txkeys.GetUnicodeNameFromKey(key)
	}
	t.Run("unicode_names", func(t *testing.T) { oracleCompareLines(t, "unicode_names", unicodeNames, py.UnicodeNames) })

	t.Run("name_replacements", func(t *testing.T) {
		oracleCompareStringMaps(t, "name_replacements", txkeys.KeyNameReplacements, py.NameReplacements)
	})
	t.Run("replaced_keys", func(t *testing.T) {
		oracleCompareStringMaps(t, "replaced_keys", txkeys.ReplacedKeys, py.ReplacedKeys)
	})
	t.Run("key_to_unicode_name", func(t *testing.T) {
		oracleCompareStringMaps(t, "key_to_unicode_name", txkeys.KeyToUnicodeName, py.KeyToUnicodeName)
	})
	t.Run("key_aliases", func(t *testing.T) {
		oracleCompareStringSliceMaps(t, "key_aliases", txkeys.KeyAliases, py.KeyAliases)
	})
	t.Run("key_display_aliases", func(t *testing.T) {
		oracleCompareStringMaps(t, "key_display_aliases", txkeys.KeyDisplayAliases, py.KeyDisplayAliases)
	})
	t.Run("ascii_key_names", func(t *testing.T) {
		oracleCompareStringMaps(t, "ascii_key_names", txkeys.ASCIIKeyNames, py.ASCIIKeyNames)
	})
}

// ---------------------------------------------------------------------------
// ANSI sequences oracle
// ---------------------------------------------------------------------------

const oracleANSIScript = `
import json
import sys

from textual._ansi_sequences import (
    ANSI_SEQUENCES_KEYS,
    IGNORE_SEQUENCE,
    SYNC_END,
    SYNC_START,
    set_pointer_shape,
)

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def summary(value):
    if isinstance(value, str):
        return "text:" + value
    if value is IGNORE_SEQUENCE:
        return "ignore"
    return "keys:" + ",".join(key.value for key in value)

out = {}
out["sequences"] = {sequence: summary(value) for sequence, value in ANSI_SEQUENCES_KEYS.items()}
out["sync_start"] = SYNC_START
out["sync_end"] = SYNC_END
out["pointer_shapes"] = [set_pointer_shape(shape) for shape in data["pointer_shapes"]]
sys.stdout.buffer.write(json.dumps(out).encode("utf-8"))
`

type oracleANSIInput struct {
	PointerShapes []string `json:"pointer_shapes"`
}

type oracleANSIOutput struct {
	Sequences     map[string]string `json:"sequences"`
	SyncStart     string            `json:"sync_start"`
	SyncEnd       string            `json:"sync_end"`
	PointerShapes []string          `json:"pointer_shapes"`
}

func oracleANSISummary(sequence txansi.ANSISequence) string {
	switch sequence.Kind {
	case txansi.ANSISequenceKindKeys:
		parts := make([]string, len(sequence.Keys))
		for index, key := range sequence.Keys {
			parts[index] = string(key)
		}
		return "keys:" + strings.Join(parts, ",")
	case txansi.ANSISequenceKindText:
		return "text:" + sequence.Text
	default:
		return "ignore"
	}
}

func TestOracleANSISequences(t *testing.T) {
	input := oracleANSIInput{PointerShapes: []string{
		"default", "pointer", "text", "crosshair", "hand", "move", "wait",
		"progress", "not-allowed", "vertical-text", "zoom-in", "help", "",
	}}
	py := oracleCall[oracleANSIOutput](t, oracleANSIScript, input)

	sequences := make(map[string]string, len(txansi.ANSISequencesKeys))
	for sequence, value := range txansi.ANSISequencesKeys {
		sequences[sequence] = oracleANSISummary(value)
	}
	t.Run("sequences", func(t *testing.T) {
		oracleCompareStringMaps(t, "sequences", sequences, py.Sequences)
	})
	if txansi.SyncStart != py.SyncStart {
		t.Errorf("SyncStart = %q, Python has %q", txansi.SyncStart, py.SyncStart)
	}
	if txansi.SyncEnd != py.SyncEnd {
		t.Errorf("SyncEnd = %q, Python has %q", txansi.SyncEnd, py.SyncEnd)
	}
	pointerShapes := make([]string, len(input.PointerShapes))
	for index, shape := range input.PointerShapes {
		pointerShapes[index] = txansi.SetPointerShape(shape)
	}
	t.Run("pointer_shapes", func(t *testing.T) {
		oracleCompareLines(t, "pointer_shapes", pointerShapes, py.PointerShapes)
	})
}

// oracleCompareStringMaps compares two string maps, reporting every mismatch.
func oracleCompareStringMaps(t *testing.T, label string, got, want map[string]string) {
	t.Helper()
	keys := make([]string, 0, len(got)+len(want))
	for key := range got {
		keys = append(keys, key)
	}
	for key := range want {
		if _, ok := got[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	reported := 0
	total := 0
	for _, key := range keys {
		gotValue, gotOK := got[key]
		wantValue, wantOK := want[key]
		if gotOK == wantOK && gotValue == wantValue {
			continue
		}
		total++
		if reported < 25 {
			switch {
			case !gotOK:
				t.Errorf("%s[%q]: missing in Go, Python has %q", label, key, wantValue)
			case !wantOK:
				t.Errorf("%s[%q]: extra in Go (%q), not in Python", label, key, gotValue)
			default:
				t.Errorf("%s[%q]: Go=%q Python=%q", label, key, gotValue, wantValue)
			}
			reported++
		}
	}
	if total > reported {
		t.Errorf("%s: %d mismatches in total (first %d shown)", label, total, reported)
	}
}

// oracleCompareStringSliceMaps compares two string-slice maps, reporting every
// mismatch.
func oracleCompareStringSliceMaps(t *testing.T, label string, got, want map[string][]string) {
	t.Helper()
	keys := make([]string, 0, len(got)+len(want))
	for key := range got {
		keys = append(keys, key)
	}
	for key := range want {
		if _, ok := got[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	reported := 0
	total := 0
	for _, key := range keys {
		gotValue, gotOK := got[key]
		wantValue, wantOK := want[key]
		if gotOK == wantOK && slices.Equal(gotValue, wantValue) {
			continue
		}
		total++
		if reported < 25 {
			switch {
			case !gotOK:
				t.Errorf("%s[%q]: missing in Go, Python has %q", label, key, wantValue)
			case !wantOK:
				t.Errorf("%s[%q]: extra in Go (%q), not in Python", label, key, gotValue)
			default:
				t.Errorf("%s[%q]: Go=%q Python=%q", label, key, gotValue, wantValue)
			}
			reported++
		}
	}
	if total > reported {
		t.Errorf("%s: %d mismatches in total (first %d shown)", label, total, reported)
	}
}

// ---------------------------------------------------------------------------
// CSS oracle (tokenizer, tokenize, parse, model)
// ---------------------------------------------------------------------------

const oracleCSSScript = `
import json
import sys

from textual.css.parse import parse, parse_selectors, substitute_references
from textual.css.tokenize import (
    tokenize,
    tokenize_declarations,
    tokenize_style,
    tokenize_value,
    tokenize_values,
)

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def flag(value):
    return "true" if value else "false"

def token_summary(token):
    summary = (
        f"{token.name}|{token.value}|{token.location[0]},{token.location[1]}"
        f"|{token.read_from[0]}|{token.read_from[1]}"
    )
    ref = token.referenced_by
    if ref is not None:
        summary += (
            f"|ref:{ref.name}@{ref.location[0]},{ref.location[1]}/{ref.length}/{ref.code}"
        )
    return summary

def error_summary(error, css=None):
    start = getattr(error, "start", (0, 0))
    end = getattr(error, "end", (0, 0))
    read_from = getattr(error, "read_from", ("", ""))
    code = getattr(error, "code", "")
    if css is None:
        code_flag = "unknown"
    else:
        code_flag = flag(code == css)
    return "|".join([
        "ERR",
        type(error).__name__,
        str(error),
        f"{start[0]},{start[1]}",
        f"{end[0]},{end[1]}",
        read_from[0],
        read_from[1],
        code_flag,
    ])

def token_stream_summary(tokens, css):
    tokens = list(tokens)
    code_same = all(token.code == css for token in tokens)
    return "OK|" + flag(code_same) + "|" + ";".join(token_summary(token) for token in tokens)

def selector_set_summary(selector_set):
    parts = []
    for selector in selector_set.selectors:
        pseudo = "+".join(sorted(selector.pseudo_classes))
        specificity = selector.specificity
        parts.append(
            f"{selector.name},{selector.combinator.value},{selector.type.value},"
            f"{specificity[0]}/{specificity[1]}/{specificity[2]},{selector.advance},{pseudo}"
        )
    specificity = selector_set.specificity
    return (
        f"{'|'.join(parts)} || spec={specificity[0]}/{specificity[1]}/{specificity[2]}"
        f" css={selector_set.css} simple={selector_set.is_simple}"
    )

def rule_set_summary(rule_set):
    names = "+".join(sorted(rule_set.selector_names))
    pseudo = "+".join(sorted(rule_set.pseudo_classes))
    return (
        f"{rule_set.selectors} || names={names} pseudo={pseudo}"
        f" tie={rule_set.tie_breaker} default={rule_set.is_default_rules}"
    )

def tokenize_section(section, cases, tokenizer):
    out = []
    for case in cases:
        read_from = (case["path"], case["variable"])
        try:
            summary = token_stream_summary(tokenizer(case["css"], read_from), case["css"])
        except Exception as error:
            summary = error_summary(error, case["css"])
        out.append(summary)
    return out

out = {}
out["tokenize"] = tokenize_section("tokenize", data["tokenize"], tokenize)
out["tokenize_declarations"] = tokenize_section("declarations", data["declarations"], tokenize_declarations)
out["tokenize_value"] = tokenize_section("value", data["value"], tokenize_value)
out["tokenize_style"] = tokenize_section("style", data["style"], tokenize_style)

out["tokenize_values"] = []
for values in data["tokenize_values"]:
    try:
        result = tokenize_values(values)
    except Exception as error:
        single = next(iter(values.values())) if len(values) == 1 else None
        out["tokenize_values"].append(error_summary(error, single))
    else:
        names = sorted(result)
        out["tokenize_values"].append("OK|" + ";".join(
            name + ":" + token_stream_summary(result[name], values[name]) for name in names
        ))

out["selectors"] = []
for css_selectors in data["selectors"]:
    try:
        selector_sets = list(parse_selectors(css_selectors))
    except Exception as error:
        out["selectors"].append(error_summary(error, css_selectors))
    else:
        out["selectors"].append("OK|" + ";".join(selector_set_summary(s) for s in selector_sets))

out["parse"] = []
for case in data["parse"]:
    read_from = (case["path"], case["variable"])
    variable_tokens = None
    error_css = case["css"]
    try:
        if case["variable_tokens"] is not None:
            try:
                variable_tokens = tokenize_values(case["variable_tokens"])
            except Exception:
                # Tokenizing the caller supplied variable tokens fails before
                # parse() is entered; mirror the Go side which compares the
                # failing variable value when there is exactly one.
                if len(case["variable_tokens"]) == 1:
                    error_css = next(iter(case["variable_tokens"].values()))
                else:
                    error_css = None
                raise
        rules = list(parse(
            case["scope"],
            case["css"],
            read_from,
            variables=case["variables"],
            variable_tokens=variable_tokens,
            is_default_rules=case["is_default_rules"],
            tie_breaker=case["tie_breaker"],
        ))
    except Exception as error:
        out["parse"].append(error_summary(error, error_css))
    else:
        out["parse"].append("OK|" + "\n".join(rule_set_summary(rule) for rule in rules))

out["substitute"] = []
for case in data["substitute"]:
    try:
        tokens = list(tokenize(case["css"], ("f.tcss", "")))
        css_variables = None
        if case["variables"] is not None:
            css_variables = tokenize_values(case["variables"])
        substituted = list(substitute_references(tokens, css_variables))
    except Exception as error:
        out["substitute"].append(error_summary(error, case["css"]))
    else:
        out["substitute"].append(token_stream_summary(substituted, case["css"]))

sys.stdout.buffer.write(json.dumps(out).encode("utf-8"))
`

type oracleCSSTokenizeCase struct {
	CSS      string `json:"css"`
	Path     string `json:"path"`
	Variable string `json:"variable"`
}

type oracleCSSParseCase struct {
	Scope          string            `json:"scope"`
	CSS            string            `json:"css"`
	Path           string            `json:"path"`
	Variable       string            `json:"variable"`
	Variables      map[string]string `json:"variables"`
	VariableTokens map[string]string `json:"variable_tokens"`
	IsDefaultRules bool              `json:"is_default_rules"`
	TieBreaker     int               `json:"tie_breaker"`
}

type oracleCSSSubstituteCase struct {
	CSS       string            `json:"css"`
	Variables map[string]string `json:"variables"`
}

type oracleCSSInput struct {
	Tokenize       []oracleCSSTokenizeCase   `json:"tokenize"`
	Declarations   []oracleCSSTokenizeCase   `json:"declarations"`
	Value          []oracleCSSTokenizeCase   `json:"value"`
	Style          []oracleCSSTokenizeCase   `json:"style"`
	TokenizeValues []map[string]string       `json:"tokenize_values"`
	Selectors      []string                  `json:"selectors"`
	Parse          []oracleCSSParseCase      `json:"parse"`
	Substitute     []oracleCSSSubstituteCase `json:"substitute"`
}

type oracleCSSOutput struct {
	Tokenize             []string `json:"tokenize"`
	TokenizeDeclarations []string `json:"tokenize_declarations"`
	TokenizeValue        []string `json:"tokenize_value"`
	TokenizeStyle        []string `json:"tokenize_style"`
	TokenizeValues       []string `json:"tokenize_values"`
	Selectors            []string `json:"selectors"`
	Parse                []string `json:"parse"`
	Substitute           []string `json:"substitute"`
}

func oracleCSSInputs() oracleCSSInput {
	const path = "f.tcss"
	var input oracleCSSInput
	tokenizeCase := func(css string) oracleCSSTokenizeCase {
		return oracleCSSTokenizeCase{CSS: css, Path: path}
	}

	// Valid inputs reused from the golden tables plus error cases.
	for _, golden := range cssTokenizeGolden {
		input.Tokenize = append(input.Tokenize, tokenizeCase(golden.css))
	}
	for _, golden := range cssUnicodeGolden {
		input.Tokenize = append(input.Tokenize, tokenizeCase(golden.css))
	}
	input.Tokenize = append(input.Tokenize,
		oracleCSSTokenizeCase{CSS: ".a { color: red; }", Path: "styles.tcss", Variable: "Widget"},
		tokenizeCase("$x:(@$12x)"),
		tokenizeCase("Button:blu { color: red; }"),
		tokenizeCase("a { color: red; }"),
		tokenizeCase(".a { COLOR: red; }"),
		tokenizeCase(".a { color red; }"),
		tokenizeCase(".a { /* comment"),
		tokenizeCase(".a { color: red; } /*"),
		tokenizeCase("A { # nested-id { color: red; } }"),
		tokenizeCase("  A  {  color : red ;  }  "),
		tokenizeCase("A:not-valid { color: red; }"),
		tokenizeCase("A {"),
		tokenizeCase("A {} }"),
		tokenizeCase("}"),
		tokenizeCase("&"),
		tokenizeCase("&.foo"),
		tokenizeCase("A { :hover { color: red; } }"),
	)

	for _, golden := range cssDeclGolden {
		input.Declarations = append(input.Declarations, tokenizeCase(golden.css))
	}
	input.Declarations = append(input.Declarations,
		tokenizeCase("color: ;"),
		tokenizeCase("color"),
		tokenizeCase("color:"),
		tokenizeCase("color: red"),
		tokenizeCase("color red;"),
		tokenizeCase("Color: red;"),
		tokenizeCase("color: ; text: blue;"),
		tokenizeCase("width: 50% ;;"),
		tokenizeCase("variableref: $x;"),
	)

	for _, golden := range cssValueGolden {
		input.Value = append(input.Value, tokenizeCase(golden.css))
	}
	input.Value = append(input.Value,
		tokenizeCase("1 2 3"),
		tokenizeCase("  leading"),
		tokenizeCase("trailing  "),
		tokenizeCase("\"unterminated"),
		tokenizeCase("#"),
		tokenizeCase("red; blue"),
		tokenizeCase("color: red;"),
	)

	for _, golden := range cssStyleGolden {
		input.Style = append(input.Style, tokenizeCase(golden.css))
	}
	input.Style = append(input.Style,
		tokenizeCase("bold red"),
		tokenizeCase("@click="),
		tokenizeCase("\"unterminated"),
		tokenizeCase("50% 100% 5s"),
		tokenizeCase("color: red"),
	)

	input.TokenizeValues = []map[string]string{
		{},
		{"x": "1"},
		{"primary": "red", "secondary": "blue"},
		{"warning-text": "black on red"},
		{"a": "1 2 3", "b": "$a", "c": "50% 2fr"},
		{"bad": "(@$12x)"},
		{"notacolor": "#"},
	}

	for _, golden := range cssSelectorsGolden {
		input.Selectors = append(input.Selectors, golden.css)
	}
	input.Selectors = append(input.Selectors,
		"Button:unko", ":hover", ",A", "A:B", "A::B", "A, :hover",
		"\t\n", "\u00a0", "A.b#c:hover", "*", ".foo /* x", "A { color: red; }",
		"A,,B", "A, , B", "A,", ", ",
	)

	for _, golden := range cssParseGolden {
		input.Parse = append(input.Parse, oracleCSSParseCase{Scope: golden.scope, CSS: golden.css, Path: path})
	}
	input.Parse = append(input.Parse,
		oracleCSSParseCase{Scope: "Button", CSS: ".a { color: red; } Button { color: blue; }", Path: path, IsDefaultRules: true, TieBreaker: 7},
		oracleCSSParseCase{CSS: ".a { color: $x; }", Path: path, Variables: map[string]string{"x": "red"}},
		oracleCSSParseCase{CSS: "$x: red; .a { color: $x; }", Path: path, Variables: map[string]string{"x": "blue"}},
		oracleCSSParseCase{CSS: ".a { color: red; }", Path: path, Variables: map[string]string{}},
		oracleCSSParseCase{CSS: ".a { color: red; }", Path: path, Variables: map[string]string{"bad": "(@$12x)"}},
		oracleCSSParseCase{CSS: ".a { color: $x; }", Path: path, VariableTokens: map[string]string{"x": "red"}},
		oracleCSSParseCase{CSS: "$y: 2; .a { margin: $x $y; }", Path: path, VariableTokens: map[string]string{"x": "5"}},
		oracleCSSParseCase{CSS: "$x: 1; .a { color: $x; }", Path: path, VariableTokens: map[string]string{"x": "blue"}},
		oracleCSSParseCase{CSS: ".a { color: $missing; }", Path: path, VariableTokens: map[string]string{"x": "red"}},
		oracleCSSParseCase{CSS: ".a { color: $redd; }", Path: path, VariableTokens: map[string]string{"red": "red"}},
		oracleCSSParseCase{CSS: "$x: red; .a { color: $x; }", Path: path, VariableTokens: map[string]string{}},
		oracleCSSParseCase{CSS: "$x: red; .a { color: $x; }", Path: path, Variables: map[string]string{"x": "blue"}, VariableTokens: map[string]string{"y": "1"}},
		oracleCSSParseCase{Scope: "Widget", CSS: ".x { color: red; }", Path: "a.tcss", Variable: "Widget.DEFAULT_CSS", TieBreaker: 3},
		// Error cases (mirroring upstream errors).
		oracleCSSParseCase{CSS: "Button", Path: path},
		oracleCSSParseCase{CSS: "Button {", Path: path},
		oracleCSSParseCase{CSS: "> {}", Path: path},
		oracleCSSParseCase{CSS: "&&", Path: path},
		oracleCSSParseCase{CSS: "*{", Path: path},
		oracleCSSParseCase{CSS: ".thing { border: $not-defined; }", Path: path},
		oracleCSSParseCase{CSS: ".a { color: red; } }", Path: path},
		oracleCSSParseCase{CSS: ".a {", Path: path},
		oracleCSSParseCase{CSS: ".a { color red; }", Path: path},
		oracleCSSParseCase{CSS: "A { color: $x; } $x: red;", Path: path},
		oracleCSSParseCase{CSS: "A:blu { color: red; }", Path: path},
		oracleCSSParseCase{CSS: "A { B:blu { color: red; } }", Path: path},
		oracleCSSParseCase{CSS: "A, :hover { color: red; }", Path: path},
		oracleCSSParseCase{CSS: "A { ; ; }", Path: path},
		oracleCSSParseCase{CSS: "Selector {", Path: path},
		oracleCSSParseCase{CSS: "Selector{ Foo {", Path: path},
		oracleCSSParseCase{CSS: "Selector{ Foo {}", Path: path},
		oracleCSSParseCase{CSS: "& .foo", Path: path},
		oracleCSSParseCase{CSS: "{", Path: path},
		oracleCSSParseCase{CSS: ".a { color: red; }", Path: "x.tcss", Variable: "Widget.DEFAULT_CSS"},
		oracleCSSParseCase{CSS: "$x: 1; .a { color: $x; }", Path: path, VariableTokens: map[string]string{"x": "@@@"}},
		oracleCSSParseCase{CSS: "$x: $y; .a { color: $x; }", Path: path, VariableTokens: map[string]string{"y": ""}},
		oracleCSSParseCase{CSS: "$x: $y; .a { color: $x; }", Path: path, VariableTokens: map[string]string{"y": "", "z": "1"}},
		oracleCSSParseCase{CSS: "A,,B { &.c { color: red; } }", Path: path},
		oracleCSSParseCase{CSS: "A,,B { color: red; }", Path: path},
		oracleCSSParseCase{CSS: "$x: @@;", Path: path},
		oracleCSSParseCase{CSS: "$x: 1 @@;", Path: path},
		oracleCSSParseCase{CSS: "$x: @@@;", Path: path},
		oracleCSSParseCase{CSS: "$x: red", Path: path},
		oracleCSSParseCase{CSS: "$x:", Path: path},
	)

	input.Substitute = []oracleCSSSubstituteCase{
		{CSS: "$x: 1; #some-widget{border: $x;}"},
		{CSS: "$x:1;#some-widget{border:$x;}"},
		{CSS: "$x:\n* { background:$x; }"},
		{CSS: "$x: 1\n$y: $x\n.thing { border: $y }"},
		{CSS: "$x: 1 2 3; A { margin: $x; }"},
		{CSS: "$x: 1"},
		{CSS: "$x:"},
		{CSS: "$x: ;"},
		{CSS: "$x: 1; $x: 2; A { w: $x; }"},
		{CSS: "$x:    red;  .a { color: $x; }"},
		{CSS: "$x: red; $y: $x 10; .a { c: $y; }"},
		{CSS: "$a: 1; $b: $a; $c: $b; .d { x: $c; }"},
		{CSS: "$x: 1; $y: 2; .a { w: $x $y; }"},
		{CSS: ".a { color: $x; }"},
		{CSS: ".a { color: $x; }", Variables: map[string]string{}},
		{CSS: ".a { color: $x; }", Variables: map[string]string{"x": "red"}},
		{CSS: ".a { color: $redd; }", Variables: map[string]string{"red": "red"}},
		{CSS: ".a { color: $x $y; }", Variables: map[string]string{"x": "1", "y": "$x"}},
		{CSS: "$x: 1; .a { color: $x; }", Variables: map[string]string{"x": "blue"}},
		{CSS: ".a { color: red; }", Variables: map[string]string{"bad": "(@$12x)"}},
		{CSS: ".a { color: $x; }", Variables: map[string]string{"x": ""}},
		{CSS: "$x: $y; .a { color: $x; }", Variables: map[string]string{"y": ""}},
		{CSS: ".a { margin: $x $y; }", Variables: map[string]string{"x": "1", "y": ""}},
		{CSS: "$x: $x; .a { color: $x; }", Variables: map[string]string{"x": "red"}},
		{CSS: "$x: $y; $y: $x; .a { color: $x; }", Variables: map[string]string{"y": "1"}},
		{CSS: ".a { color: $x; }", Variables: map[string]string{"x": "1", "y": "2"}},
	}
	return input
}

func oracleCSSTokenSummary(token txcsstokenizer.Token) string {
	summary := fmt.Sprintf("%s|%s|%d,%d|%s|%s",
		token.Name, token.Value, token.Location[0], token.Location[1],
		token.ReadFrom.Path, token.ReadFrom.Variable)
	if token.ReferencedBy != nil {
		ref := token.ReferencedBy
		summary += fmt.Sprintf("|ref:%s@%d,%d/%d/%s", ref.Name, ref.Location[0], ref.Location[1], ref.Length, ref.Code)
	}
	return summary
}

func oracleCSSTokenStreamString(css string, tokens []txcsstokenizer.Token) string {
	codeSame := true
	summaries := make([]string, len(tokens))
	for index, token := range tokens {
		if token.Code != css {
			codeSame = false
		}
		summaries[index] = oracleCSSTokenSummary(token)
	}
	return "OK|" + oracleFlag(codeSame) + "|" + strings.Join(summaries, ";")
}

// oracleCSSErrorString formats an error from the CSS tokenizer/parser in the
// same shape as the Python oracle error_summary().
func oracleCSSErrorString(err error, css ...string) string {
	kind, message, start, end := cssTestErrorInfo(err)
	readFrom := txcsstypes.CSSLocation{}
	code := ""
	var unexpected *txcsstokenizer.UnexpectedEnd
	var tokenErr *txcsstokenizer.TokenError
	var unresolved *txcsserrors.UnresolvedVariableError
	switch {
	case errors.As(err, &unexpected):
		readFrom, code = unexpected.ReadFrom, unexpected.Code
	case errors.As(err, &tokenErr):
		readFrom, code = tokenErr.ReadFrom, tokenErr.Code
	case errors.As(err, &unresolved):
		readFrom, code = unresolved.ReadFrom, unresolved.Code
	}
	codeFlag := "unknown"
	if len(css) > 0 {
		codeFlag = oracleFlag(code == css[0])
	}
	return oracleJoin(
		"ERR", kind, message,
		fmt.Sprintf("%d,%d", start[0], start[1]),
		fmt.Sprintf("%d,%d", end[0], end[1]),
		readFrom.Path, readFrom.Variable, codeFlag,
	)
}

func oracleCSSTokenizeSection(cases []oracleCSSTokenizeCase, tokenize func(string, txcsstypes.CSSLocation) ([]txcsstokenizer.Token, error)) []string {
	results := make([]string, 0, len(cases))
	for _, c := range cases {
		tokens, err := tokenize(c.CSS, txcsstypes.CSSLocation{Path: c.Path, Variable: c.Variable})
		if err != nil {
			results = append(results, oracleCSSErrorString(err, c.CSS))
			continue
		}
		results = append(results, oracleCSSTokenStreamString(c.CSS, tokens))
	}
	return results
}

func oracleCSSTokenizeValues(values []map[string]string) []string {
	results := make([]string, 0, len(values))
	for _, entry := range values {
		tokens, err := txcsstokenizer.TokenizeValues(entry)
		if err != nil {
			if len(entry) == 1 {
				for _, value := range entry {
					results = append(results, oracleCSSErrorString(err, value))
				}
			} else {
				results = append(results, oracleCSSErrorString(err))
			}
			continue
		}
		names := make([]string, 0, len(tokens))
		for name := range tokens {
			names = append(names, name)
		}
		sort.Strings(names)
		parts := make([]string, len(names))
		for index, name := range names {
			parts[index] = name + ":" + oracleCSSTokenStreamString(entry[name], tokens[name])
		}
		results = append(results, "OK|"+strings.Join(parts, ";"))
	}
	return results
}

func oracleCSSParseGo(cases []oracleCSSParseCase) []string {
	results := make([]string, 0, len(cases))
	for _, c := range cases {
		options := []txcss.ParseOption{}
		if c.Variables != nil {
			options = append(options, txcss.WithVariables(c.Variables))
		}
		if c.VariableTokens != nil {
			variableTokens, err := txcsstokenizer.TokenizeValues(c.VariableTokens)
			if err != nil {
				// The caller tokenizes variable tokens before calling Parse, as
				// Python does before calling parse().
				if len(c.VariableTokens) == 1 {
					for _, value := range c.VariableTokens {
						results = append(results, oracleCSSErrorString(err, value))
					}
				} else {
					results = append(results, oracleCSSErrorString(err))
				}
				continue
			}
			options = append(options, txcss.WithVariableTokens(variableTokens))
		}
		if c.IsDefaultRules {
			options = append(options, txcss.WithIsDefaultRules(true))
		}
		if c.TieBreaker != 0 {
			options = append(options, txcss.WithTieBreaker(c.TieBreaker))
		}
		rules, err := txcss.Parse(c.Scope, c.CSS, txcsstypes.CSSLocation{Path: c.Path, Variable: c.Variable}, options...)
		if err != nil {
			results = append(results, oracleCSSErrorString(err, c.CSS))
			continue
		}
		summaries := make([]string, len(rules))
		for index := range rules {
			summaries[index] = cssTestRuleSetSummary(rules[index])
		}
		results = append(results, "OK|"+strings.Join(summaries, "\n"))
	}
	return results
}

func oracleCSSSubstituteGo(cases []oracleCSSSubstituteCase) []string {
	results := make([]string, 0, len(cases))
	for _, c := range cases {
		tokens, err := txcsstokenizer.Tokenize(c.CSS, txcsstypes.CSSLocation{Path: "f.tcss"})
		if err != nil {
			results = append(results, oracleCSSErrorString(err, c.CSS))
			continue
		}
		var variables map[string][]txcsstokenizer.Token
		if c.Variables != nil {
			variables, err = txcsstokenizer.TokenizeValues(c.Variables)
			if err != nil {
				results = append(results, oracleCSSErrorString(err, c.CSS))
				continue
			}
		}
		substituted, err := txcss.SubstituteReferences(tokens, variables)
		if err != nil {
			results = append(results, oracleCSSErrorString(err, c.CSS))
			continue
		}
		results = append(results, oracleCSSTokenStreamString(c.CSS, substituted))
	}
	return results
}

func TestOracleCSS(t *testing.T) {
	input := oracleCSSInputs()
	want := oracleCall[oracleCSSOutput](t, oracleCSSScript, input)

	compare := func(name string, got, want []string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			oracleCompareLines(t, name, got, want)
		})
	}
	compare("tokenize", oracleCSSTokenizeSection(input.Tokenize, txcsstokenizer.Tokenize), want.Tokenize)
	compare("tokenize_declarations", oracleCSSTokenizeSection(input.Declarations, txcsstokenizer.TokenizeDeclarations), want.TokenizeDeclarations)
	compare("tokenize_value", oracleCSSTokenizeSection(input.Value, txcsstokenizer.TokenizeValue), want.TokenizeValue)
	compare("tokenize_style", oracleCSSTokenizeSection(input.Style, txcsstokenizer.TokenizeStyle), want.TokenizeStyle)
	compare("tokenize_values", oracleCSSTokenizeValues(input.TokenizeValues), want.TokenizeValues)

	selectors := make([]string, len(input.Selectors))
	for index, selector := range input.Selectors {
		sets, err := txcss.ParseSelectors(selector)
		if err != nil {
			selectors[index] = oracleCSSErrorString(err, selector)
			continue
		}
		summaries := make([]string, len(sets))
		for setIndex, set := range sets {
			summaries[setIndex] = cssTestSelectorSetSummary(set)
		}
		selectors[index] = "OK|" + strings.Join(summaries, ";")
	}
	compare("selectors", selectors, want.Selectors)

	compare("parse", oracleCSSParseGo(input.Parse), want.Parse)
	compare("substitute", oracleCSSSubstituteGo(input.Substitute), want.Substitute)
}

// ---------------------------------------------------------------------------
// Integration coverage tests for foundation edge paths
// ---------------------------------------------------------------------------

// oracleRejectBuilder is a DeclarationBuilder that rejects every named
// declaration, used to exercise the builder error paths.
type oracleRejectBuilder struct {
	styles *txcss.Styles
}

func (b oracleRejectBuilder) AddDeclaration(declaration txcss.Declaration) *txcsserrors.DeclarationError {
	if declaration.Name == "" {
		return nil
	}
	return txcsserrors.NewDeclarationError(declaration.Name, declaration.Token, "rejected "+declaration.Name)
}

func (b oracleRejectBuilder) Styles() *txcss.Styles {
	if b.styles == nil {
		return txcss.NewStyles()
	}
	return b.styles
}

func TestIntegrationParseDeclarationsBuilderError(t *testing.T) {
	cssTestSwapBuilder(t, func() txcss.DeclarationBuilder { return oracleRejectBuilder{} })

	// An error on the final declaration (added after the token loop).
	styles, err := txcss.ParseDeclarations("color: red;", txcsstypes.CSSLocation{Path: "f.tcss"})
	if err == nil {
		t.Fatal("ParseDeclarations: expected error for rejected declaration")
	}
	var declarationError *txcsserrors.DeclarationError
	if !errors.As(err, &declarationError) {
		t.Fatalf("ParseDeclarations error = %T, want *DeclarationError", err)
	}
	if declarationError.Name != "color" || err.Error() != "rejected color" {
		t.Errorf("ParseDeclarations error = %v (name %q), want rejected color", err, declarationError.Name)
	}
	if styles != nil {
		t.Errorf("ParseDeclarations styles = %v, want nil on error", styles)
	}

	// An error raised while scanning the declaration list.
	_, err = txcss.ParseDeclarations("color: red; width: 3;", txcsstypes.CSSLocation{Path: "f.tcss"})
	if err == nil || err.Error() != "rejected color" {
		t.Errorf("ParseDeclarations multi error = %v, want rejected color", err)
	}
}

func TestIntegrationTokenizerExtractTextNoMatch(t *testing.T) {
	expect := txcsstokenizer.NewExpect("markup text", txcsstokenizer.ExpectToken{Name: "open", Regex: `\[`}).
		ExtractText(true).
		ExpectSemicolon(false).
		ExpectEOF(true)
	tokenizer := txcsstokenizer.NewTokenizer("abc", txcsstypes.CSSLocation{Path: "f.tcss"})

	// No match anywhere in the line: the remaining text becomes a "text"
	// token located at the start of the line (matches Python).
	token, err := tokenizer.GetToken(expect)
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}
	if token.Name != "text" || token.Value != "abc" || token.Location != [2]int{0, 0} {
		t.Errorf("text token = %s|%s|%v, want text|abc|[0 0]", token.Name, token.Value, token.Location)
	}
	eof, err := tokenizer.GetToken(expect)
	if err != nil {
		t.Fatalf("GetToken(EOF): %v", err)
	}
	if eof.Name != "eof" || eof.Location != [2]int{1, 0} {
		t.Errorf("eof token = %s|%v, want eof|[1 0]", eof.Name, eof.Location)
	}
}

func TestIntegrationTokenizerStateNilExpect(t *testing.T) {
	// A TokenizerState whose current expectation is nil falls back to its
	// initial expectation.
	state := txcsstokenizer.NewTokenizerState(nil)
	state.CurrentExpect = nil
	tokens, err := state.Tokenize(".a", txcsstypes.CSSLocation{Path: "f.tcss"})
	if err != nil {
		t.Fatalf("TokenizerState.Tokenize: %v", err)
	}
	if len(tokens) < 2 || tokens[0].Name != "selector_start_class" || tokens[0].Value != ".a" {
		t.Errorf("tokens = %+v, want selector_start_class then eof", tokens)
	}
	if last := tokens[len(tokens)-1]; last.Name != "eof" {
		t.Errorf("last token = %+v, want eof", last)
	}
}

func TestIntegrationStreamDone(t *testing.T) {
	// Calling next after the stream reported EOF returns (zero, false, nil).
	tcssStream := txcsstokenizer.NewTCSSTokenStream(txcsstokenizer.DefaultTCSSState, "", txcsstypes.CSSLocation{})
	if _, ok, err := tcssStream.Next(); ok || err != nil {
		t.Fatalf("empty CSS token stream = ok %v, err %v; want EOF", ok, err)
	}
	if token, ok, err := tcssStream.Next(); ok || err != nil || token != (txcsstokenizer.Token{}) {
		t.Errorf("completed CSS token stream = %+v, %v, %v; want zero, false, nil", token, ok, err)
	}

	substituteStream := txcss.NewSubstituteTokenStream(txcsstokenizer.NewSliceTokenStream(nil), nil)
	if _, ok, err := substituteStream.Next(); ok || err != nil {
		t.Fatalf("empty substitute stream = ok %v, err %v; want EOF", ok, err)
	}
	if token, ok, err := substituteStream.Next(); ok || err != nil || token != (txcsstokenizer.Token{}) {
		t.Errorf("completed substitute stream = %+v, %v, %v; want zero, false, nil", token, ok, err)
	}
}

func TestIntegrationBinaryEncodeEdges(t *testing.T) {
	// Dump accepts a Dict value (not only a *Dict).
	dict := txbinaryencode.Dict{EntriesSlice: []txbinaryencode.DictEntry{
		{Key: "a", Value: 1},
		{Key: "b", Value: txbinaryencode.Tuple{"x", 2}},
	}}
	data, err := txbinaryencode.Dump(dict)
	if err != nil {
		t.Fatalf("Dump(Dict): %v", err)
	}
	want, err := txbinaryencode.Dump(txbinaryencode.NewDict(
		txbinaryencode.DictEntry{Key: "a", Value: 1},
		txbinaryencode.DictEntry{Key: "b", Value: txbinaryencode.Tuple{"x", 2}},
	))
	if err != nil {
		t.Fatalf("Dump(*Dict): %v", err)
	}
	if !bytes.Equal(data, want) {
		t.Errorf("Dump(Dict) = %q, want %q", data, want)
	}
	decoded, err := txbinaryencode.Load(data)
	if err != nil {
		t.Fatalf("Load(Dump(Dict)): %v", err)
	}
	decodedDict, ok := decoded.(*txbinaryencode.Dict)
	if !ok || !decodedDict.Equal(txbinaryencode.NewDict(
		txbinaryencode.DictEntry{Key: "a", Value: 1},
		txbinaryencode.DictEntry{Key: "b", Value: txbinaryencode.Tuple{"x", 2}},
	)) {
		t.Errorf("decoded Dict = %#v", decoded)
	}
	// Errors from dumpDict propagate for both Dict and *Dict.
	for _, bad := range []any{
		txbinaryencode.Dict{EntriesSlice: []txbinaryencode.DictEntry{{Key: "x", Value: 1.5}}},
		txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: 1.5, Value: "x"}),
	} {
		if _, err := txbinaryencode.Dump(bad); !errors.Is(err, txbinaryencode.ErrUnsupportedType) {
			t.Errorf("Dump(%#v) error = %v, want ErrUnsupportedType", bad, err)
		}
	}

	// UTF-8 strings with lead bytes in the EE-EF and F1-F3 ranges.
	for _, test := range []struct {
		raw  []byte
		want string
	}{
		{[]byte("\uE000"), "\uE000"},
		{[]byte("\uF000"), "\uF000"},
		{[]byte("\U00040000"), "\U00040000"},
		{[]byte("\U000C0000"), "\U000C0000"},
		{[]byte{0xf1, 0x80, 0x80, 0x41}, "\ufffdA"},
		{[]byte{0xf3, 0x80, 0x80, 0x41}, "\ufffdA"},
		{[]byte{0xef, 0x80}, "\ufffd"},
	} {
		encoded := append([]byte("s"+strconv.Itoa(len(test.raw))+":"), test.raw...)
		value, err := txbinaryencode.Load(encoded)
		if err != nil {
			t.Errorf("Load(% x): %v", test.raw, err)
			continue
		}
		if value != test.want {
			t.Errorf("Load(% x) = %q, want %q", test.raw, value, test.want)
		}
	}
}

func TestIntegrationXTermCharacterReplacements(t *testing.T) {
	// Single characters whose unicode-derived key name is replaced via
	// KEY_NAME_REPLACEMENTS (see _character_to_key).
	tests := []struct {
		input    string
		wantKey  string
		wantChar string
	}{
		{"-", "minus", "-"},
		{"+", "plus", "+"},
		{"@", "at", "@"},
		{"/", "slash", "/"},
		{"_", "underscore", "_"},
		{"\\", "backslash", "\\"},
		{" ", "space", " "},
		{"a", "a", "a"},
	}
	for _, test := range tests {
		parser := NewXTermParser(false)
		events, err := parser.Feed(test.input)
		if err != nil {
			t.Fatalf("Feed(%q): %v", test.input, err)
		}
		eofEvents, err := parser.Feed("")
		if err != nil {
			t.Fatalf("Feed(%q) EOF: %v", test.input, err)
		}
		events = append(events, eofEvents...)
		var keys []*Key
		for _, event := range events {
			if key, ok := event.(*Key); ok {
				keys = append(keys, key)
			}
		}
		if len(keys) != 1 {
			t.Errorf("Feed(%q) produced %d key events, want 1", test.input, len(keys))
			continue
		}
		if keys[0].Key != test.wantKey {
			t.Errorf("Feed(%q) key = %q, want %q", test.input, keys[0].Key, test.wantKey)
		}
		if keys[0].Character == nil || *keys[0].Character != test.wantChar {
			t.Errorf("Feed(%q) character = %v, want %q", test.input, keys[0].Character, test.wantChar)
		}
	}
}

// ---------------------------------------------------------------------------
// Shared formatting helpers for oracle results
// ---------------------------------------------------------------------------

func oracleFlag(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func oracleFloat(value float64) string {
	return fmt.Sprintf("%.6f", value)
}

func oracleJoin(values ...string) string {
	return strings.Join(values, "|")
}

func oraclePoint(o txgeom.Offset) string {
	return strconv.Itoa(o.X) + "," + strconv.Itoa(o.Y)
}

func oracleSize(s txgeom.Size) string {
	return strconv.Itoa(s.Width) + "," + strconv.Itoa(s.Height)
}

func oracleRegion(r txgeom.Region) string {
	return fmt.Sprintf("%d,%d,%d,%d", r.X, r.Y, r.Width, r.Height)
}

func oracleSpacing(s txgeom.Spacing) string {
	return fmt.Sprintf("%d,%d,%d,%d", s.Top, s.Right, s.Bottom, s.Left)
}

// oracleIterString joins the values of an integer iterator with commas,
// matching `",".join(str(v) for v in seq)` in Python.
func oracleIterString(seq iter.Seq[int]) string {
	parts := make([]string, 0)
	for value := range seq {
		parts = append(parts, strconv.Itoa(value))
	}
	return strings.Join(parts, ",")
}
