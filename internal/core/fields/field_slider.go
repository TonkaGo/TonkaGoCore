package fields

import (
	"encoding/json"
	"math"
	"strconv"
)

// FieldSlider is a numeric value chosen within a range defined by
// the field options [min, max, step] (same option convention as
// ReferenceCMS). Missing option entries default to 0 / 100 / 1.
const FieldSlider FieldType = "slider"

func sliderBounds(field *FieldDefinition) (min, max, step float64) {
	min, max, step = 0, 100, 1
	if field == nil {
		return min, max, step
	}
	parse := func(index int, fallback float64) float64 {
		if index >= len(field.Options) {
			return fallback
		}
		v, err := strconv.ParseFloat(field.Options[index], 64)
		if err != nil {
			return fallback
		}
		return v
	}
	min = parse(0, min)
	max = parse(1, max)
	step = parse(2, step)
	if step <= 0 {
		step = 1
	}
	return min, max, step
}

func validateSliderField(field *FieldDefinition, value any) (any, string) {
	var number float64
	switch typed := value.(type) {
	case json.Number:
		v, err := typed.Float64()
		if err != nil {
			return nil, "type"
		}
		number = v
	case float64:
		number = typed
	case int64:
		number = float64(typed)
	case int:
		number = float64(typed)
	case string:
		v, err := strconv.ParseFloat(typed, 64)
		if err != nil {
			return nil, "type"
		}
		number = v
	default:
		return nil, "type"
	}
	if math.IsInf(number, 0) || math.IsNaN(number) {
		return nil, "type"
	}
	min, max, _ := sliderBounds(field)
	if number < min || number > max {
		return nil, "option"
	}
	return number, ""
}
