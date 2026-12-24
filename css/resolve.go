package css

import (
	"fmt"
	"math/big"

	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
)

// resolve.go is a faithful Go port of textual/_resolve.py.
//
// Python uses fractions.Fraction for exact arithmetic; Go uses *big.Rat. Care
// is taken to mirror Python's conversions between floats and Fractions:
// converting a float value to a Fraction is exact (new(big.Rat).SetFloat64),
// and sums of float scalars are performed in float64 before conversion, as
// Python's sum(...) + Fraction(...) does.

// ResolvedDimension is a resolved offset and length (Python's
// tuple[<OFFSET>, <LENGTH>]).
type ResolvedDimension struct {
	Offset int
	Length int
}

// ResolveConfig holds the keyword arguments of Resolve.
type ResolveConfig struct {
	Expand   bool
	Shrink   bool
	Minimums []int
}

// ResolveOption configures Resolve.
type ResolveOption func(*ResolveConfig)

// WithResolveExpand sets the expand flag (Python's expand=True).
func WithResolveExpand(expand bool) ResolveOption {
	return func(config *ResolveConfig) { config.Expand = expand }
}

// WithResolveShrink sets the shrink flag (Python's shrink=True).
func WithResolveShrink(shrink bool) ResolveOption {
	return func(config *ResolveConfig) { config.Shrink = shrink }
}

// WithResolveMinimums sets the minimum sizes used when shrinking (Python's
// minimums=[...]).
func WithResolveMinimums(minimums []int) ResolveOption {
	return func(config *ResolveConfig) {
		config.Minimums = append([]int(nil), minimums...)
	}
}

// resolveRatFromInt returns a rational equal to n.
func ResolveRatFromInt(n int) *big.Rat {
	return big.NewRat(int64(n), 1)
}

// resolveRatFromFloat returns the exact rational value of the float f (Python's
// Fraction(f)).
func ResolveRatFromFloat(f float64) *big.Rat {
	value := new(big.Rat).SetFloat64(f)
	if value == nil {
		return new(big.Rat)
	}
	return value
}

// ratClone (defined in extrema.go) copies an optional rational.

// ratFloorBigInt returns floor(r) as a big.Int (Python's Fraction.__floor__).
func RatFloorBigInt(r *big.Rat) *big.Int {
	if r == nil {
		return new(big.Int)
	}
	quotient, remainder := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if remainder.Sign() < 0 {
		quotient.Sub(quotient, big.NewInt(1))
	}
	return quotient
}

// ratFloorInt returns floor(r) as an int (Python's Fraction.__floor__).
func RatFloorInt(r *big.Rat) int {
	return txcssscalar.ScalarBigIntToInt(RatFloorBigInt(r))
}

// Resolve resolves a list of dimensions (Python's resolve).
//
// dimensions are Scalars for column / row sizes, total is the total space to
// divide, gutter is the gutter between rows / columns, size is the size of the
// container and viewport is the size of the viewport.
//
// It returns a list of offsets and lengths. Options mirror Python's keyword
// arguments expand, shrink and minimums.
func Resolve(
	dimensions []txcssscalar.Scalar,
	total int,
	gutter int,
	size txgeom.Size,
	viewport txgeom.Size,
	options ...ResolveOption,
) ([]ResolvedDimension, error) {
	config := ResolveConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	resolved, fractionSum, err := resolveScalarDimensions(dimensions, size, viewport)
	if err != nil {
		return nil, err
	}

	totalFraction := ResolveRatFromFloat(fractionSum)
	totalGutter := gutter * (len(dimensions) - 1)
	resolvedFractions := resolveFractionSizes(resolved, total, totalGutter, totalFraction)

	fractionGutter := ResolveRatFromInt(gutter)
	if config.Expand || config.Shrink {
		totalSpace := ResolveRatFromInt(total - totalGutter)
		if config.Expand {
			resolvedFractions, err = resolveExpand(resolvedFractions, totalSpace)
			if err != nil {
				return nil, err
			}
		}
		if config.Shrink {
			resolvedFractions, err = resolveShrink(resolvedFractions, totalSpace, config.Minimums)
			if err != nil {
				return nil, err
			}
		}
	}

	offsets := resolveOffsets(resolvedFractions, fractionGutter)
	results := make([]ResolvedDimension, 0, len(resolvedFractions))
	for index := 0; index < len(resolvedFractions); index++ {
		offset1 := offsets[2*index]
		offset2 := offsets[2*index+1]
		results = append(results, ResolvedDimension{Offset: offset1, Length: offset2 - offset1})
	}
	return results, nil
}

// resolvedScalar is a scalar together with its resolved fixed size. A nil
// fraction means the scalar is a fraction (fr) unit.
type resolvedScalar struct {
	scalar   txcssscalar.Scalar
	fraction *big.Rat
}

// resolveScalarDimensions resolves every scalar and sums the fraction units.
func resolveScalarDimensions(dimensions []txcssscalar.Scalar, size, viewport txgeom.Size) ([]resolvedScalar, float64, error) {
	resolved := make([]resolvedScalar, len(dimensions))
	fractionSum := 0.0
	for index, scalar := range dimensions {
		if scalar.IsFraction() {
			resolved[index] = resolvedScalar{scalar: scalar}
			fractionSum += scalar.Value
			continue
		}
		value, err := scalar.Resolve(size, viewport)
		if err != nil {
			return nil, 0, err
		}
		resolved[index] = resolvedScalar{scalar: scalar, fraction: value}
	}
	return resolved, fractionSum, nil
}

// resolveFractionSizes computes the size of each resolved scalar, sharing the
// remaining space between fraction units.
func resolveFractionSizes(resolved []resolvedScalar, total, totalGutter int, totalFraction *big.Rat) []*big.Rat {
	resolvedFractions := make([]*big.Rat, len(resolved))
	if totalFraction.Sign() == 0 {
		for index, item := range resolved {
			if item.fraction != nil {
				resolvedFractions[index] = new(big.Rat).Set(item.fraction)
			} else {
				// Python leaves None here (and would raise); a 0fr scalar
				// contributes zero space.
				resolvedFractions[index] = new(big.Rat)
			}
		}
		return resolvedFractions
	}

	consumed := new(big.Rat)
	for _, item := range resolved {
		if item.fraction != nil {
			consumed.Add(consumed, item.fraction)
		}
	}
	remaining := ResolveRatFromInt(total - totalGutter)
	remaining.Sub(remaining, consumed)
	if remaining.Sign() < 0 {
		remaining.SetInt64(0)
	}
	fractionUnit := new(big.Rat).Quo(remaining, totalFraction)
	for index, item := range resolved {
		if item.fraction == nil {
			resolvedFractions[index] = new(big.Rat).Mul(ResolveRatFromFloat(item.scalar.Value), fractionUnit)
		} else {
			resolvedFractions[index] = new(big.Rat).Set(item.fraction)
		}
	}
	return resolvedFractions
}

// resolveRatSum returns the sum of the given rationals.
func resolveRatSum(values []*big.Rat) *big.Rat {
	total := new(big.Rat)
	for _, value := range values {
		total.Add(total, value)
	}
	return total
}

// resolveExpand expands the resolved fractions to fill the total space.
func resolveExpand(resolvedFractions []*big.Rat, totalSpace *big.Rat) ([]*big.Rat, error) {
	usedSpace := resolveRatSum(resolvedFractions)
	remainingSpace := new(big.Rat).Sub(totalSpace, usedSpace)
	if remainingSpace.Sign() <= 0 {
		return resolvedFractions, nil
	}
	if usedSpace.Sign() == 0 {
		return nil, fmt.Errorf("division by zero in resolve expand")
	}
	expanded := make([]*big.Rat, len(resolvedFractions))
	for index, width := range resolvedFractions {
		share := new(big.Rat).Quo(width, usedSpace)
		share.Mul(share, remainingSpace)
		expanded[index] = new(big.Rat).Add(width, share)
	}
	return expanded, nil
}

// resolveShrink shrinks the resolved fractions to fit the total space, honoring
// the minimums.
func resolveShrink(resolvedFractions []*big.Rat, totalSpace *big.Rat, minimums []int) ([]*big.Rat, error) {
	usedSpace := resolveRatSum(resolvedFractions)
	excessSpace := new(big.Rat).Sub(usedSpace, totalSpace)
	if minimums != nil && excessSpace.Sign() > 0 {
		var err error
		resolvedFractions, err = resolveShrinkToMinimums(resolvedFractions, totalSpace, minimums)
		if err != nil {
			return nil, err
		}
		usedSpace = resolveRatSum(resolvedFractions)
		excessSpace = new(big.Rat).Sub(usedSpace, totalSpace)
	}
	if excessSpace.Sign() <= 0 {
		return resolvedFractions, nil
	}
	if usedSpace.Sign() == 0 {
		return nil, fmt.Errorf("division by zero in resolve shrink")
	}
	shrunk := make([]*big.Rat, len(resolvedFractions))
	for index, width := range resolvedFractions {
		share := new(big.Rat).Quo(width, usedSpace)
		share.Mul(share, excessSpace)
		shrunk[index] = new(big.Rat).Sub(width, share)
	}
	return shrunk, nil
}

// resolveShrinkToMinimums raises shrunk widths up to the configured minimums
// until the excess space is no longer positive.
func resolveShrinkToMinimums(resolvedFractions []*big.Rat, totalSpace *big.Rat, minimums []int) ([]*big.Rat, error) {
	usedSpace := resolveRatSum(resolvedFractions)
	excessSpace := new(big.Rat).Sub(usedSpace, totalSpace)
	one := big.NewRat(1, 1)
	for index, minimumWidth := range minimums {
		if index >= len(resolvedFractions) || excessSpace.Sign() <= 0 {
			break
		}
		width := resolvedFractions[index]
		if usedSpace.Sign() == 0 {
			return nil, fmt.Errorf("division by zero in resolve shrink")
		}
		removeSpace := new(big.Rat).Quo(width, usedSpace)
		if removeSpace.Cmp(one) < 0 {
			removeSpace.Set(one)
		}
		removeSpace.Mul(removeSpace, excessSpace)
		updatedWidth := new(big.Rat).Sub(width, removeSpace)
		minimumRat := ResolveRatFromInt(minimumWidth)
		if updatedWidth.Cmp(minimumRat) < 0 {
			updatedWidth = new(big.Rat).Set(minimumRat)
		}
		resolvedFractions[index] = updatedWidth
		usedSpace = new(big.Rat).Add(new(big.Rat).Sub(usedSpace, width), updatedWidth)
		excessSpace = new(big.Rat).Sub(usedSpace, totalSpace)
	}
	return resolvedFractions, nil
}

// resolveOffsets computes the offset of each resolved fraction and gutter.
func resolveOffsets(resolvedFractions []*big.Rat, fractionGutter *big.Rat) []int {
	// offsets = [0] + [floor(accumulated) for fraction in resolved_fractions
	//   for value in (fraction, fraction_gutter)]
	offsets := make([]int, 0, 1+2*len(resolvedFractions))
	offsets = append(offsets, 0)
	cumulative := new(big.Rat)
	for _, fraction := range resolvedFractions {
		cumulative.Add(cumulative, fraction)
		offsets = append(offsets, RatFloorInt(cumulative))
		cumulative.Add(cumulative, fractionGutter)
		offsets = append(offsets, RatFloorInt(cumulative))
	}
	return offsets
}

// ResolveFractionUnit calculates the fraction unit (the value of 1fr)
// (Python's resolve_fraction_unit).
//
// widgetStyles are the styles for widgets with fraction units, size is the
// container size, viewportSize is the viewport size, remainingSpace is the
// remaining space for fr units and resolveDimension ("width" or "height",
// default "width") selects which dimension to resolve.
func ResolveFractionUnit(
	widgetStyles []*RenderStyles,
	size txgeom.Size,
	viewportSize txgeom.Size,
	remainingSpace *big.Rat,
	resolveDimension ...string,
) (*big.Rat, error) {
	dimension := cssWidth
	if len(resolveDimension) > 0 && resolveDimension[0] != "" {
		dimension = resolveDimension[0]
	}
	if remainingSpace == nil || remainingSpace.Sign() == 0 || len(widgetStyles) == 0 {
		return big.NewRat(1, 1), nil
	}
	initialSpace := new(big.Rat).Set(remainingSpace)
	space := new(big.Rat).Set(remainingSpace)

	resolveScalar := func(scalar *txcssscalar.Scalar) (*big.Rat, error) {
		if scalar == nil {
			return nil, nil //nolint:nilnil // an unset scalar has no resolved value
		}
		return scalar.Resolve(size, viewportSize, big.NewRat(1, 1))
	}

	type resolveItem struct {
		scalar   txcssscalar.Scalar
		minValue *big.Rat
		maxValue *big.Rat
	}
	resolveList := make([]resolveItem, 0, len(widgetStyles))
	for _, styles := range widgetStyles {
		if styles == nil || styles.Overlay() == txcsstypes.OverlayScreen {
			continue
		}
		var scalarPtr *txcssscalar.Scalar
		var minScalar, maxScalar *txcssscalar.Scalar
		if dimension == cssWidth {
			scalarPtr = styles.Width()
			minScalar = styles.MinWidth()
			maxScalar = styles.MaxWidth()
		} else {
			scalarPtr = styles.Height()
			minScalar = styles.MinHeight()
			maxScalar = styles.MaxHeight()
		}
		if scalarPtr == nil {
			continue
		}
		minValue, err := resolveScalar(minScalar)
		if err != nil {
			return nil, err
		}
		maxValue, err := resolveScalar(maxScalar)
		if err != nil {
			return nil, err
		}
		resolveList = append(resolveList, resolveItem{
			scalar:   *scalarPtr,
			minValue: minValue,
			maxValue: maxValue,
		})
	}

	resolved := make([]*big.Rat, len(resolveList))
	fractionSum := 0.0
	for _, item := range resolveList {
		fractionSum += item.scalar.Value
	}
	remainingFraction := ResolveRatFromFloat(fractionSum)

	for remainingFraction.Sign() > 0 {
		remainingSpaceChanged := false
		resolveFraction := new(big.Rat).Quo(space, remainingFraction)
		for index, item := range resolveList {
			if resolved[index] != nil {
				continue
			}
			resolvedScalar, err := item.scalar.Resolve(size, viewportSize, resolveFraction)
			if err != nil {
				return nil, err
			}
			if item.minValue != nil && resolvedScalar.Cmp(item.minValue) < 0 {
				space.Sub(space, item.minValue)
				remainingFraction.Sub(remainingFraction, ResolveRatFromFloat(item.scalar.Value))
				resolved[index] = new(big.Rat).Set(item.minValue)
				remainingSpaceChanged = true
			} else if item.maxValue != nil && resolvedScalar.Cmp(item.maxValue) > 0 {
				space.Sub(space, item.maxValue)
				remainingFraction.Sub(remainingFraction, ResolveRatFromFloat(item.scalar.Value))
				resolved[index] = new(big.Rat).Set(item.maxValue)
				remainingSpaceChanged = true
			}
		}
		if !remainingSpaceChanged {
			break
		}
	}

	if remainingFraction.Sign() > 0 {
		return new(big.Rat).Quo(space, remainingFraction), nil
	}
	return initialSpace, nil
}

// BoxModelProvider is implemented by widgets that can resolve their own box
// model (Python's Widget._get_box_model). Styles returns the widget's render
// styles.
type BoxModelProvider interface {
	Styles() *RenderStyles
	GetBoxModel(size txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error)
}

// ResolveBoxModelsConfig holds the keyword arguments of ResolveBoxModels.
type ResolveBoxModelsConfig struct {
	ResolveDimension string
	Greedy           bool
}

// DefaultResolveBoxModelsConfig returns the defaults of Python's
// resolve_box_models: resolve_dimension "width", greedy true.
func DefaultResolveBoxModelsConfig() ResolveBoxModelsConfig {
	return ResolveBoxModelsConfig{ResolveDimension: cssWidth, Greedy: true}
}

// ResolveBoxModelsOption configures ResolveBoxModels.
type ResolveBoxModelsOption func(*ResolveBoxModelsConfig)

// WithResolveDimension selects the dimension to resolve ("width" or
// "height").
func WithResolveDimension(dimension string) ResolveBoxModelsOption {
	return func(config *ResolveBoxModelsConfig) { config.ResolveDimension = dimension }
}

// WithResolveGreedy sets the greedy flag passed to GetBoxModel.
func WithResolveGreedy(greedy bool) ResolveBoxModelsOption {
	return func(config *ResolveBoxModelsConfig) { config.Greedy = greedy }
}

// ResolveBoxModels resolves box models for a list of dimensions (Python's
// resolve_box_models).
//
// dimensions are Scalars (or nil) for each dimension, widgets are the widgets
// in resolve, size is the container size, viewport is the viewport size and
// margin is the total space occupied by margin.
func ResolveBoxModels(
	dimensions []*txcssscalar.Scalar,
	widgets []BoxModelProvider,
	size txgeom.Size,
	viewport txgeom.Size,
	margin txgeom.Size,
	options ...ResolveBoxModelsOption,
) ([]txrender.BoxModel, error) {
	config := DefaultResolveBoxModelsConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	marginWidth, marginHeight := margin.Width, margin.Height
	marginSize := size.Sub(margin)

	// Python zips dimensions, widgets and margins, so the number of resolved
	// box models is the shortest of those sequences.
	count := min(len(widgets), len(dimensions))

	margins := resolveBoxModelMargins(widgets, count)

	// Fixed box models.
	boxModels, hasFraction, err := resolveFixedBoxModels(dimensions, widgets, margins, count, size, viewport, config.Greedy)
	if err != nil {
		return nil, err
	}
	if !hasFraction {
		// No fr units, so we're done.
		return collectBoxModels(boxModels), nil
	}

	widthFraction, heightFraction, err := resolveFractionAxis(
		config.ResolveDimension, widgets, boxModels, count, size, viewport, marginSize, marginWidth, marginHeight,
	)
	if err != nil {
		return nil, err
	}
	return completeBoxModels(widgets, boxModels, count, size, viewport, widthFraction, heightFraction, config.Greedy)
}

// resolveBoxModelMargins collects the total margin of each widget.
func resolveBoxModelMargins(widgets []BoxModelProvider, count int) [][2]int {
	margins := make([][2]int, count)
	for index := 0; index < count; index++ {
		if widgets[index] == nil {
			continue
		}
		styles := widgets[index].Styles()
		if styles == nil {
			continue
		}
		mw, mh := styles.Margin().Totals()
		margins[index] = [2]int{mw, mh}
	}
	return margins
}

// resolveFixedBoxModels computes the box models for the non-fraction dimensions
// and reports whether any dimension uses a fraction unit.
func resolveFixedBoxModels(
	dimensions []*txcssscalar.Scalar,
	widgets []BoxModelProvider,
	margins [][2]int,
	count int,
	size, viewport txgeom.Size,
	greedy bool,
) ([]*txrender.BoxModel, bool, error) {
	fractionWidth := ResolveRatFromInt(size.Width)
	fractionHeight := ResolveRatFromInt(size.Height)
	fractionZero := new(big.Rat)
	boxModels := make([]*txrender.BoxModel, count)
	hasFraction := false
	for index := 0; index < count; index++ {
		dimension := dimensions[index]
		if dimension != nil && dimension.IsFraction() {
			hasFraction = true
			continue
		}
		if widgets[index] == nil {
			continue
		}
		width := new(big.Rat).Sub(fractionWidth, ResolveRatFromInt(margins[index][0]))
		if width.Sign() < 0 {
			width = new(big.Rat).Set(fractionZero)
		}
		height := new(big.Rat).Sub(fractionHeight, ResolveRatFromInt(margins[index][1]))
		if height.Sign() < 0 {
			height = new(big.Rat).Set(fractionZero)
		}
		boxModel, err := widgets[index].GetBoxModel(size, viewport, width, height, greedy)
		if err != nil {
			return nil, false, err
		}
		boxModels[index] = &boxModel
	}
	return boxModels, hasFraction, nil
}

// collectBoxModels dereferences the non-nil fixed box models into a dense
// result slice.
func collectBoxModels(boxModels []*txrender.BoxModel) []txrender.BoxModel {
	result := make([]txrender.BoxModel, len(boxModels))
	for index, boxModel := range boxModels {
		if boxModel != nil {
			result[index] = *boxModel
		}
	}
	return result
}

// resolveFractionAxis computes the fraction unit for the configured axis and
// the fixed fraction for the other axis.
func resolveFractionAxis(
	dimension string,
	widgets []BoxModelProvider,
	boxModels []*txrender.BoxModel,
	count int,
	size, viewport, marginSize txgeom.Size,
	marginWidth, marginHeight int,
) (*big.Rat, *big.Rat, error) {
	isWidth := dimension == cssWidth
	totalRemaining := new(big.Rat)
	for index := 0; index < count; index++ {
		if boxModels[index] == nil {
			continue
		}
		styles := widgets[index].Styles()
		if styles == nil || styles.Overlay() == txcsstypes.OverlayScreen {
			continue
		}
		if isWidth {
			totalRemaining.Add(totalRemaining, boxModels[index].Width)
		} else {
			totalRemaining.Add(totalRemaining, boxModels[index].Height)
		}
	}
	var remaining int
	if isWidth {
		remaining = size.Width - txrender.RatTruncInt(totalRemaining) - marginWidth
	} else {
		remaining = size.Height - txrender.RatTruncInt(totalRemaining) - marginHeight
	}
	if remaining < 0 {
		remaining = 0
	}
	fractionStyles := make([]*RenderStyles, 0)
	for _, widget := range widgets {
		if widget == nil {
			continue
		}
		styles := widget.Styles()
		if styles == nil || styles.Overlay() == txcsstypes.OverlayScreen {
			continue
		}
		var scalar *txcssscalar.Scalar
		if isWidth {
			scalar = styles.Width()
		} else {
			scalar = styles.Height()
		}
		if scalar != nil && scalar.IsFraction() {
			fractionStyles = append(fractionStyles, styles)
		}
	}
	fractionUnit, err := ResolveFractionUnit(
		fractionStyles, size, viewport, ResolveRatFromInt(remaining), dimension,
	)
	if err != nil {
		return nil, nil, err
	}
	if isWidth {
		return fractionUnit, ResolveRatFromInt(marginSize.Height), nil
	}
	return ResolveRatFromInt(marginSize.Width), fractionUnit, nil
}

// completeBoxModels resolves the remaining fraction-based box models.
func completeBoxModels(
	widgets []BoxModelProvider,
	boxModels []*txrender.BoxModel,
	count int,
	size, viewport txgeom.Size,
	widthFraction, heightFraction *big.Rat,
	greedy bool,
) ([]txrender.BoxModel, error) {
	result := make([]txrender.BoxModel, count)
	for index := 0; index < count; index++ {
		if boxModels[index] != nil {
			result[index] = *boxModels[index]
			continue
		}
		if widgets[index] == nil {
			continue
		}
		boxModel, err := widgets[index].GetBoxModel(size, viewport, widthFraction, heightFraction, greedy)
		if err != nil {
			return nil, err
		}
		result[index] = boxModel
	}
	return result, nil
}
